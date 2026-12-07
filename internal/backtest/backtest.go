// Package backtest scores Foresight's predictions against what really
// happened on mainnet. The chain's own result is the judge: a prediction is
// right when it says the same thing the chain said (success or failure) and,
// for failures, gives the same kind of error.
package backtest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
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

// Score compares predictions with truth, matched by hash.
type Score struct {
	Total, Missing                  int
	TruePass, TrueFail              int               // right outcome
	FalsePass, FalseFail            int               // predicted pass but failed, and the reverse
	SameErrorClass, OtherErrorClass int               // among true fails
	PerClass                        map[string][2]int // class -> [right, total]
	Mismatches                      []Mismatch
}

// Mismatch is one wrong prediction, kept for the report.
type Mismatch struct {
	Hash, Want, Got string
	Height          int64
}

// Compare scores preds against truth.
func Compare(truth, preds []Result) Score {
	byHash := map[string]Result{}
	for _, p := range preds {
		byHash[p.Hash] = p
	}
	s := Score{PerClass: map[string][2]int{}}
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
		row[1]++
		switch {
		case t.Success && p.Success:
			s.TruePass++
			row[0]++
		case !t.Success && !p.Success:
			s.TrueFail++
			if tc == pc {
				s.SameErrorClass++
				row[0]++
			} else {
				s.OtherErrorClass++
				s.Mismatches = append(s.Mismatches, Mismatch{t.Hash, tc, pc, t.Height})
			}
		case !t.Success && p.Success:
			s.FalsePass++
			s.Mismatches = append(s.Mismatches, Mismatch{t.Hash, tc, "success", t.Height})
		default:
			s.FalseFail++
			s.Mismatches = append(s.Mismatches, Mismatch{t.Hash, "success", pc, t.Height})
		}
		s.PerClass[k] = row
	}
	return s
}

func c(r Result) string {
	if r.Success {
		return "success"
	}
	return Class(r.Error)
}

// Markdown renders the score as the table Foresight publishes.
func (s Score) Markdown() string {
	var b strings.Builder
	scored := s.Total - s.Missing
	right := s.TruePass + s.SameErrorClass
	fmt.Fprintf(&b, "## Backtest against mainnet\n\n")
	fmt.Fprintf(&b, "- Transactions: %d (%d not predicted)\n", s.Total, s.Missing)
	if scored > 0 {
		fmt.Fprintf(&b, "- **Exactly right (outcome and error kind): %d / %d (%.1f%%)**\n", right, scored, 100*float64(right)/float64(scored))
		fmt.Fprintf(&b, "- Right outcome: %d / %d (%.1f%%)\n", s.TruePass+s.TrueFail, scored, 100*float64(s.TruePass+s.TrueFail)/float64(scored))
	}
	fmt.Fprintf(&b, "- Said it would pass, but it failed: %d\n- Said it would fail, but it passed: %d\n\n", s.FalsePass, s.FalseFail)
	keys := make([]string, 0, len(s.PerClass))
	for k := range s.PerClass {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return s.PerClass[keys[i]][1] > s.PerClass[keys[j]][1] })
	b.WriteString("| What mainnet said | Right | Total |\n|---|---|---|\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "| %s | %d | %d |\n", k, s.PerClass[k][0], s.PerClass[k][1])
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
