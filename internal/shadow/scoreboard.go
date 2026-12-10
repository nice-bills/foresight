package shadow

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// nowRFC3339 is a variable so tests can freeze the clock if they ever need to;
// nothing depends on the exact value today.
var nowRFC3339 = func() string { return time.Now().UTC().Format(time.RFC3339) }

// Append adds one record to the scoreboard file, creating the directory. The
// file is JSON lines so a crashed run leaves whole records, never a half
// document, and two runs can append without rewriting each other's lines.
func Append(path string, r *Record) error {
	if path == "" {
		return errors.New("shadow: no scoreboard path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// Read parses every record in the scoreboard. A missing file is an empty
// scoreboard; a corrupt line is an error naming it, because silently dropping
// a record would change the published numbers.
func Read(path string) ([]*Record, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []*Record
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r Record
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("shadow: %s line %d: %w", path, n, err)
		}
		out = append(out, &r)
	}
	return out, sc.Err()
}

// Has reports whether the scoreboard already holds this proposal's note
// digest. A re-preview with a new digest is a new record on purpose: it is a
// different claim, and dropping it would hide the change.
func Has(path string, proposal int, digest string) (bool, error) {
	rs, err := Read(path)
	if err != nil {
		return false, err
	}
	for _, r := range rs {
		if r.Proposal == proposal && r.NoteDigest == digest {
			return true, nil
		}
	}
	return false, nil
}

// Summary is the aggregate the docs and the CLI print.
type Summary struct {
	Records      int                 `json:"records"`
	Proposals    int                 `json:"proposals"`
	Confirmed    int                 `json:"confirmed"`
	Wrong        int                 `json:"wrong"`
	Unverifiable int                 `json:"unverifiable"`
	Missed       int                 `json:"missed"`
	ByKind       map[string]*KindSum `json:"by_kind"`
	Rows         []*Record           `json:"rows"`
}

// KindSum counts one claim kind across the scoreboard.
type KindSum struct {
	Confirmed    int `json:"confirmed"`
	Wrong        int `json:"wrong"`
	Unverifiable int `json:"unverifiable"`
}

// Precision is confirmed / (confirmed + wrong), the share of judged claims
// mainnet confirmed. Unverifiable claims are excluded from the denominator
// rather than counted as misses: they are the limits of the node's history,
// not of the note.
func (s Summary) Precision() float64 {
	return ratio(s.Confirmed, s.Confirmed+s.Wrong)
}

// relationRank orders records for the published totals: a note made before the
// execution is the experiment the claim is about, so it beats a later re-run on
// a base that already contains the effect. Unknown relation sits between them.
func relationRank(r *Record) int {
	switch r.PreviewBaseRelation {
	case "before-execution":
		return 0
	case "":
		return 1
	default:
		return 2
	}
}

// preferRecord reports whether a beats b for the proposal's published row.
func preferRecord(a, b *Record) bool {
	if ra, rb := relationRank(a), relationRank(b); ra != rb {
		return ra < rb
	}
	return a.ScoredAt >= b.ScoredAt
}

// latestByProposal picks one record per proposal with preferRecord. The JSONL
// keeps every line for the audit trail; only the totals and the rendered table
// use the winner.
func latestByProposal(rs []*Record) map[int]*Record {
	out := map[int]*Record{}
	for _, r := range rs {
		if prev, ok := out[r.Proposal]; !ok || preferRecord(r, prev) {
			out[r.Proposal] = r
		}
	}
	return out
}

// Sum aggregates records. A before-execution record beats a later
// after-execution re-preview, then the latest score wins among equals, so the
// totals describe the experiment the note was for while the JSONL keeps every
// line.
func Sum(rs []*Record) Summary {
	s := Summary{ByKind: map[string]*KindSum{}}
	latest := latestByProposal(rs)
	for _, r := range latest {
		s.Rows = append(s.Rows, r)
	}
	sort.Slice(s.Rows, func(i, j int) bool { return s.Rows[i].Proposal < s.Rows[j].Proposal })
	for _, r := range s.Rows {
		s.Proposals++
		s.Confirmed += r.Confirmed
		s.Wrong += r.Wrong
		s.Unverifiable += r.Unverifiable
		s.Missed += r.Missed
		for _, c := range r.Claims {
			k := s.ByKind[c.Kind]
			if k == nil {
				k = &KindSum{}
				s.ByKind[c.Kind] = k
			}
			switch c.Verdict {
			case Confirmed:
				k.Confirmed++
			case Wrong:
				k.Wrong++
			default:
				k.Unverifiable++
			}
		}
	}
	s.Records = len(rs)
	return s
}

// Markdown renders the scoreboard as the table docs/shadow.md carries. It is
// generated, not hand-written, so the document cannot drift from the JSONL.
func (s Summary) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Scoreboard\n\n")
	fmt.Fprintf(&b, "Claims scored against mainnet: **%d confirmed**, **%d wrong**, **%d unverifiable**; "+
		"precision **%.1f%%** (confirmed of judged); %d missed changes.\n\n",
		s.Confirmed, s.Wrong, s.Unverifiable, 100*s.Precision(), s.Missed)
	b.WriteString("| Proposal | Status | Base | Confirmed | Wrong | Unverifiable | Missed |\n")
	b.WriteString("|---:|---|---|---:|---:|---:|---:|\n")
	for _, r := range s.Rows {
		fmt.Fprintf(&b, "| #%d %s | %s | %s | %d | %d | %d | %d |\n",
			r.Proposal, escapeCell(r.Title), orDash(r.Status), orDash(r.PreviewBaseRelation),
			r.Confirmed, r.Wrong, r.Unverifiable, r.Missed)
	}
	if len(s.ByKind) > 0 {
		kinds := make([]string, 0, len(s.ByKind))
		for k := range s.ByKind {
			kinds = append(kinds, k)
		}
		sort.Strings(kinds)
		b.WriteString("\n| Claim kind | Confirmed | Wrong | Unverifiable |\n")
		b.WriteString("|---|---:|---:|---:|\n")
		for _, k := range kinds {
			c := s.ByKind[k]
			fmt.Fprintf(&b, "| %s | %d | %d | %d |\n", k, c.Confirmed, c.Wrong, c.Unverifiable)
		}
	}
	return b.String()
}

// WrongClaims lists every judged-wrong claim, for the "misses explained"
// section: a scoreboard without the misses is a press release.
func WrongClaims(rs []*Record) []string {
	latest := latestByProposal(rs)
	var out []string
	for _, r := range latest {
		for _, c := range r.Claims {
			if c.Verdict == Wrong {
				out = append(out, fmt.Sprintf("#%d %s: %s — %s", r.Proposal, c.Kind, c.Text, c.Detail))
			}
		}
		for _, m := range r.Misses {
			out = append(out, fmt.Sprintf("#%d missed %s %s — %s", r.Proposal, m.Kind, m.Subject, m.Detail))
		}
	}
	sort.Strings(out)
	return out
}

func escapeCell(s string) string {
	return strings.ReplaceAll(s, "|", `\|`)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}
