// Package backtest scores Foresight's predictions against what really
// happened on mainnet. The chain's own result is the judge: a prediction is
// right when it says the same thing the chain said (success or failure) and,
// for failures, gives the same kind of error.
//
// A corpus of failed transactions alone cannot measure a "will fail" claim:
// saying "fail" every time scores 100%. A run is only meaningful with a
// control corpus of successful transactions, and it must separate failures the
// fork reproduces for a real reason from failures it produces by construction
// (a deadline already past at head, a realm the slim fork never replayed, a
// GovDAO member store swapped for local keys). Artifact() names those, the
// confusion matrix keeps them out of the skill numbers, and Markdown reports
// both.
package backtest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
)

// Result is one transaction's outcome, real or predicted.
type Result struct {
	Hash    string `json:"hash"`
	Height  int64  `json:"height"`
	Success bool   `json:"success"`
	Error   string `json:"error"`
	GasUsed int64  `json:"gas_used"`
}

// UnmarshalJSON also accepts a data/corpus/govdao.jsonl line, which records the
// hash as tx_hash and the outcome under result{success,error} instead of at the
// top level, so both corpora can be scored by the same command.
func (r *Result) UnmarshalJSON(b []byte) error {
	type plain Result
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	var aux struct {
		TxHash string `json:"tx_hash"`
		Result *struct {
			Success bool   `json:"success"`
			Error   string `json:"error"`
		} `json:"result"`
	}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	if p.Hash == "" {
		p.Hash = aux.TxHash
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return err
	}
	if _, ok := top["success"]; !ok && aux.Result != nil {
		p.Success, p.Error = aux.Result.Success, aux.Result.Error
	}
	*r = Result(p)
	return nil
}

// Class reduces an error message to a stable kind, so "out of gas in
// location: CPUCycles" and "out of gas in location: ReadFlat" compare equal.
func Class(err string) string {
	e := strings.ToLower(err)
	switch {
	case e == "":
		return ""
	case strings.Contains(e, "out of gas"):
		return "out-of-gas"
	case strings.Contains(e, "vesting locked"):
		return "vesting-locked"
	case strings.Contains(e, "storage deposit"):
		return "storage-deposit"
	case strings.Contains(e, "insufficient coins"), strings.Contains(e, "insufficient funds"):
		return "insufficient-coins"
	case strings.Contains(e, "unauthorized"), strings.Contains(e, "signature verification"):
		return "unauthorized"
	case strings.Contains(e, "invalid sequence"):
		return "bad-sequence"
	}
	// VM panics: keep the message itself, minus numbers and addresses.
	return "panic:" + normalize(firstLine(err))
}

// ArtifactKind says why a predicted failure says more about the fork than
// about the transaction. A failure for one of these reasons is right by
// construction on a fork whose head is far from the transaction's height, so
// it must never be counted as skill.
type ArtifactKind string

const (
	ArtifactNone       ArtifactKind = ""
	ArtifactDeadline   ArtifactKind = "deadline-passed-at-head"
	ArtifactState      ArtifactKind = "realm-state-not-replayed"
	ArtifactDrift      ArtifactKind = "drifted-or-already-applied"
	ArtifactMemberSwap ArtifactKind = "govdao-member-swap"
)

var artifactLabels = map[ArtifactKind]string{
	ArtifactDeadline:   "deadline or expiry passed at head",
	ArtifactState:      "realm state the slim fork never replayed",
	ArtifactDrift:      "state drift or the effect is already applied at head",
	ArtifactMemberSwap: "GovDAO member store swapped for local keys",
}

// Label is the human description used in the report.
func (k ArtifactKind) Label() string {
	if l, ok := artifactLabels[k]; ok {
		return l
	}
	return string(k)
}

// Artifact classifies a predicted error. The list names failure modes the fork
// creates by construction, is written down before scoring a run, and is
// deliberately narrow (docs/backtest.md, "Measuring honestly"):
//
//   - deadline-passed-at-head: the fork's clock is the run time, so a swap
//     deadline that was in the future at the transaction's height is in the
//     past at head.
//   - realm-state-not-replayed: the slim replay keeps governance and drops
//     calls into other realms, so pool, position, token and pad state are
//     genesis-era (or absent) and the realm answers with its own "not found"
//     error instead of the historical one.
//   - govdao-member-swap: every mainnet T1 member was withdrawn and replaced
//     with the local test keys, so an old vote by a real member fails with
//     "member not found" by construction (see S5 in docs/review-opus.md).
//
// Anything not on this list is treated as a real judgement, even when it is
// wrong.
func Artifact(err string) ArtifactKind {
	return ArtifactOn(err, false)
}

// ArtifactOn is Artifact with the base named. On a full-replay base (base-exact)
// no realm is unreplayed: the same "missing pool / already applied" errors come
// from state drift or from a call whose effect the base already contains, so
// labelling them "realm state not replayed" would be false (S11).
func ArtifactOn(err string, exactBase bool) ArtifactKind {
	e := strings.ToLower(err)
	switch {
	case e == "":
		return ArtifactNone
	case strings.Contains(e, "transaction expired"), strings.Contains(e, "deadline"):
		return ArtifactDeadline
	case strings.Contains(e, "member not found"):
		return ArtifactMemberSwap
	case strings.Contains(e, "no such"),
		strings.Contains(e, "does not exist"),
		strings.Contains(e, "call init first"),
		strings.Contains(e, "expected poolpath"),
		strings.Contains(e, "requested data not found"),
		strings.Contains(e, "unknown import path"),
		strings.Contains(e, "unknown package"),
		strings.Contains(e, "unknown realm"):
		if exactBase {
			return ArtifactDrift
		}
		return ArtifactState
	}
	return ArtifactNone
}

// noise is stripped from panic messages before they become a class. Digits are
// removed even when glued to a word, so "send at least 661438ugnot" and
// "GNOSWAP-ROUTER-002" are one class rather than one class per number.
var noise = regexp.MustCompile(`g1[0-9a-z]{38}|[0-9]+`)

func normalize(s string) string {
	s = noise.ReplaceAllString(strings.TrimSpace(s), "#")
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// ClassRow is one truth class in the per-class table. Right and Total count
// judged predictions only; Artifact counts right-outcome predictions that were
// produced by Artifact(), so a class cannot look skilful because the fork made
// the same error for its own reasons.
type ClassRow struct {
	Right    int
	Total    int
	Artifact int
}

// Score is the confusion matrix plus the detail the report needs.
//
// The binary question is "will this transaction fail?":
//
//	TruePos  = mainnet failed, Foresight said fail
//	FalsePos = mainnet passed, Foresight said fail   (false alarm)
//	FalseNeg = mainnet failed, Foresight said pass   (miss)
//	TrueNeg  = mainnet passed, Foresight said pass
//
// TruePos includes artifact hits. SkillTP excludes them: a prediction whose
// error is a fork artifact is treated as an abstention in the skill numbers.
type Score struct {
	Total, Missing                       int
	TruePos, FalsePos, FalseNeg, TrueNeg int
	ArtifactFail, ArtifactFP             int // true/false positives with an artifact error
	SkillTP                              int // TruePos minus ArtifactFail
	Exact, ExactFail                     int // same class, artifacts excluded; Exact includes true negatives
	SameErrorClass, OtherErrorClass      int // all true positives, artifacts excluded
	TruePass, TrueFail                   int // raw outcome counts (compat)
	FalsePass, FalseFail                 int // said pass but failed; said fail but passed (compat names)
	Artifacts                            map[ArtifactKind]int
	PerClass                             map[string]*ClassRow
	Mismatches                           []Mismatch
	// MainnetFailRate, when set (0 < p < 1), adds the precision the same recall
	// and false-alarm rate would have at mainnet's real failure rate. It is an
	// option, not a corpus property: the judge run measured 778/351,124.
	MainnetFailRate float64
}

// Mismatch is one wrong prediction, kept for the report. Artifact hits are
// listed in the artifact table instead, so they are not repeated here.
type Mismatch struct {
	Hash, Want, Got string
	Height          int64
}

// Options names facts about the run that the confusion matrix itself cannot
// tell: which base produced the predictions, and mainnet's real failure rate.
type Options struct {
	// ExactBase labels "missing state" errors as drift/already-applied
	// instead of "realm state not replayed".
	ExactBase bool
	// MainnetFailRate adds the at-mainnet-base-rate precision to the report.
	MainnetFailRate float64
}

// Compare scores preds against truth with the default options (slim base, no
// mainnet-rate line).
func Compare(truth, preds []Result) Score {
	return CompareWith(truth, preds, Options{})
}

// CompareWith is Compare with the run's Options.
func CompareWith(truth, preds []Result, o Options) Score {
	byHash := map[string]Result{}
	for _, p := range preds {
		byHash[p.Hash] = p
	}
	s := Score{PerClass: map[string]*ClassRow{}, Artifacts: map[ArtifactKind]int{},
		MainnetFailRate: o.MainnetFailRate}
	for _, t := range truth {
		s.Total++
		p, ok := byHash[t.Hash]
		if !ok {
			s.Missing++
			continue
		}
		tc := Class(t.Error)
		pc := c(p)
		k := tc
		if t.Success {
			k = "success"
		}
		row := s.PerClass[k]
		if row == nil {
			row = &ClassRow{}
			s.PerClass[k] = row
		}
		row.Total++
		switch {
		case t.Success && p.Success:
			s.TruePass++
			s.TrueNeg++
			s.Exact++
			row.Right++
		case !t.Success && !p.Success:
			s.TrueFail++
			s.TruePos++
			art := ArtifactOn(p.Error, o.ExactBase)
			if art != ArtifactNone {
				s.ArtifactFail++
				s.Artifacts[art]++
				row.Artifact++
				continue
			}
			s.SkillTP++
			if tc == pc {
				s.SameErrorClass++
				s.Exact++
				s.ExactFail++
				row.Right++
			} else {
				s.OtherErrorClass++
				s.Mismatches = append(s.Mismatches, Mismatch{t.Hash, tc, pc, t.Height})
			}
		case !t.Success && p.Success:
			s.FalsePass++
			s.FalseNeg++
			s.Mismatches = append(s.Mismatches, Mismatch{t.Hash, tc, "success", t.Height})
		default: // mainnet passed, Foresight said fail
			s.FalseFail++
			s.FalsePos++
			if ArtifactOn(p.Error, o.ExactBase) != ArtifactNone {
				s.ArtifactFP++
			}
			s.Mismatches = append(s.Mismatches, Mismatch{t.Hash, "success", pc, t.Height})
		}
	}
	return s
}

func c(r Result) string {
	if r.Success {
		return "success"
	}
	return Class(r.Error)
}

// Judged is the number of transactions that have a prediction.
func (s Score) Judged() int { return s.Total - s.Missing }

// FailPrecision is TP / (TP + FP): of the transactions Foresight said would
// fail, how many really did. Artifact hits still count here; SkillPrecision
// removes them.
func (s Score) FailPrecision() float64 { return ratio(s.TruePos, s.TruePos+s.FalsePos) }

// AlwaysFailPrecision is the precision of a predictor that says "fail" for
// every judged transaction: (TP+FN)/Judged. A corpus with a high failure share
// rewards that constant, so every precision must be read next to it.
func (s Score) AlwaysFailPrecision() float64 { return ratio(s.TruePos+s.FalseNeg, s.Judged()) }

// MainnetPrecision applies this run's recall and false-alarm rate to a failure
// rate p: p*R / (p*R + (1-p)*FPR). It answers "what would this precision be on
// mainnet, where only 0.22% of txs failed?".
func (s Score) MainnetPrecision() (float64, bool) {
	p := s.MainnetFailRate
	if p <= 0 || p >= 1 {
		return 0, false
	}
	num := p * s.FailRecall()
	den := num + (1-p)*s.FalseAlarmRate()
	if den == 0 {
		return 0, false
	}
	return num / den, true
}

// FailRecall is TP / (TP + FN): of the failures, how many Foresight caught.
func (s Score) FailRecall() float64 { return ratio(s.TruePos, s.TruePos+s.FalseNeg) }

// FalseAlarmRate is FP / (FP + TN) over transactions that succeeded on
// mainnet.
func (s Score) FalseAlarmRate() float64 { return ratio(s.FalsePos, s.FalsePos+s.TrueNeg) }

// SkillPrecision treats an artifact prediction as an abstention: the call is
// removed from the numerator but a false alarm still counts in the
// denominator, so the number can only get worse when artifacts are excluded.
func (s Score) SkillPrecision() float64 { return ratio(s.SkillTP, s.SkillTP+s.FalsePos) }

// SkillRecall keeps every mainnet failure in the denominator (artifacts are
// failures Foresight did not judge), and removes artifact hits from the
// numerator.
func (s Score) SkillRecall() float64 { return ratio(s.SkillTP, s.TruePos+s.FalseNeg) }

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

// rate renders "a / b (x%)", or "a / b (n/a)" when there is no denominator.
// A control-only corpus must not print "0.0%" for an undefined precision.
func rate(a, b int) string {
	if b == 0 {
		return fmt.Sprintf("%d / %d (n/a)", a, b)
	}
	return fmt.Sprintf("%d / %d (%.1f%%)", a, b, 100*float64(a)/float64(b))
}

// ratePrecise renders a precision with two decimals, truncated, never rounded
// up: 566/925 is 61.19%, not 61.2%.
func ratePrecise(a, b int) string {
	if b == 0 {
		return fmt.Sprintf("%d / %d (n/a)", a, b)
	}
	p := math.Floor(10000*float64(a)/float64(b)) / 100
	return fmt.Sprintf("%d / %d (%.2f%%)", a, b, p)
}

// Markdown renders the score as the table Foresight publishes.
func (s Score) Markdown() string {
	var b strings.Builder
	judged := s.Judged()
	fmt.Fprintf(&b, "## Backtest against mainnet\n\n")
	fmt.Fprintf(&b, "- Transactions: %d (%d not predicted)\n", s.Total, s.Missing)
	fmt.Fprintf(&b, "- Judged: %d\n", judged)
	if judged > 0 {
		fmt.Fprintf(&b, "- **Exactly right (outcome and error kind): %s**\n", rate(s.Exact, judged))
		fmt.Fprintf(&b, "- Right about pass/fail: %s\n", rate(s.TruePos+s.TrueNeg, judged))
	}
	b.WriteString("\n### Will-fail confusion matrix\n\n")
	b.WriteString("| | mainnet failed | mainnet passed |\n|---|---:|---:|\n")
	fmt.Fprintf(&b, "| **Foresight said fail** | %d | %d |\n", s.TruePos, s.FalsePos)
	fmt.Fprintf(&b, "| **Foresight said pass** | %d | %d |\n", s.FalseNeg, s.TrueNeg)
	fmt.Fprintf(&b, "\n- Precision (fail calls that really failed): %s\n", ratePrecise(s.TruePos, s.TruePos+s.FalsePos))
	fmt.Fprintf(&b, "- Always-say-fail baseline on this corpus: %s — compare the precision above with it\n",
		ratePrecise(s.TruePos+s.FalseNeg, judged))
	if p, ok := s.MainnetPrecision(); ok && s.TruePos+s.FalseNeg > 0 && s.TrueNeg+s.FalsePos > 0 {
		fmt.Fprintf(&b, "- Precision at mainnet's %.2f%% failure rate, same recall and false-alarm rate: %.2f%%\n",
			100*s.MainnetFailRate, math.Floor(10000*p)/100)
	}
	fmt.Fprintf(&b, "- Recall (failures caught): %s\n", rate(s.TruePos, s.TruePos+s.FalseNeg))
	fmt.Fprintf(&b, "- False-alarm rate (successes called failures): %s\n", rate(s.FalsePos, s.FalsePos+s.TrueNeg))
	if s.TrueNeg+s.FalsePos == 0 {
		b.WriteString("\n> No successful transaction was judged. Precision and the false-alarm rate describe the failed corpus only and are not evidence for a \"will fail\" claim; add a success-control corpus.\n")
	}

	if len(s.Artifacts) > 0 {
		b.WriteString("\n### Fork artifacts (right outcome, not skill)\n\n")
		b.WriteString("These predictions failed for a reason the fork creates by construction. They are in the matrix but removed below.\n\n")
		b.WriteString("| Artifact | Hits | Meaning |\n|---|---:|---|\n")
		for _, k := range sortedArtifacts(s.Artifacts) {
			fmt.Fprintf(&b, "| %s | %d | %s |\n", k, s.Artifacts[k], k.Label())
		}
		if s.ArtifactFP > 0 {
			fmt.Fprintf(&b, "\nOf %d false alarms, %d were artifact errors.\n", s.FalsePos, s.ArtifactFP)
		}
		fmt.Fprintf(&b, "\n**Skill-only precision (artifact false alarms still in the denominator): %s; skill-only recall: %s.**\n",
			ratePrecise(s.SkillTP, s.SkillTP+s.FalsePos), rate(s.SkillTP, s.TruePos+s.FalseNeg))
		fmt.Fprintf(&b, "Exact error class, judged failures only: %s.\n", rate(s.ExactFail, s.SkillTP))
	}

	keys := make([]string, 0, len(s.PerClass))
	for k := range s.PerClass {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := s.PerClass[keys[i]], s.PerClass[keys[j]]
		if a.Total != b.Total {
			return a.Total > b.Total
		}
		// Tie-break by name: without it, equal totals came out in map order
		// and the recorded table was not byte-for-byte reproducible (N13).
		return keys[i] < keys[j]
	})
	b.WriteString("\n### Per class\n\n")
	b.WriteString("`Right` = same outcome and class among judged predictions. `Artifact` = right outcome but a fork artifact, excluded from `Right`.\n\n")
	b.WriteString("| What mainnet said | Right | Artifact | Total |\n|---|---:|---:|---:|\n")
	for _, k := range keys {
		r := s.PerClass[k]
		fmt.Fprintf(&b, "| %s | %d | %d | %d |\n", k, r.Right, r.Artifact, r.Total)
	}
	if len(s.Mismatches) > 0 {
		b.WriteString("\n### First mismatches\n\n| Height | Tx | Mainnet | Foresight |\n|---|---|---|---|\n")
		for i, m := range s.Mismatches {
			if i == 20 {
				break
			}
			fmt.Fprintf(&b, "| %d | `%s` | %s | %s |\n", m.Height, short(m.Hash), m.Want, m.Got)
		}
	}
	return b.String()
}

func sortedArtifacts(m map[ArtifactKind]int) []ArtifactKind {
	out := make([]ArtifactKind, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if m[out[i]] != m[out[j]] {
			return m[out[i]] > m[out[j]]
		}
		return out[i] < out[j]
	})
	return out
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

// ReadJSONL reads Results from a JSONL file. Lines in the corpus format
// (with extra fields) work too.
func ReadJSONL(path string) ([]Result, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Decode(f)
}

// Decode reads Results from JSONL.
func Decode(r io.Reader) ([]Result, error) {
	var out []Result
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var res Result
		if err := json.Unmarshal([]byte(line), &res); err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		out = append(out, res)
	}
	return out, sc.Err()
}
