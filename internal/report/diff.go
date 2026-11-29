package report

import (
	"fmt"
	"strings"
)

// maxDiffCells caps the LCS table so one huge page cannot eat the machine.
const maxDiffCells = 4_000_000

// LineDiff is one line of a diff.
type LineDiff struct {
	Op   byte   `json:"op"` // ' ', '+', '-'
	Text string `json:"text"`
}

// DiffLines returns a line diff of a and b (longest common subsequence).
// If the inputs are too large, it falls back to "all removed, all added".
func DiffLines(a, b string) []LineDiff {
	if a == b {
		return nil
	}
	x, y := splitLines(a), splitLines(b)
	// trim common prefix and suffix first; pages usually change in one spot
	pre := 0
	for pre < len(x) && pre < len(y) && x[pre] == y[pre] {
		pre++
	}
	suf := 0
	for suf < len(x)-pre && suf < len(y)-pre && x[len(x)-1-suf] == y[len(y)-1-suf] {
		suf++
	}
	xm, ym := x[pre:len(x)-suf], y[pre:len(y)-suf]
	var out []LineDiff
	for _, l := range x[:pre] {
		out = append(out, LineDiff{' ', l})
	}
	out = append(out, lcsDiff(xm, ym)...)
	for _, l := range x[len(x)-suf:] {
		out = append(out, LineDiff{' ', l})
	}
	return out
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func lcsDiff(x, y []string) []LineDiff {
	n, m := len(x), len(y)
	if n == 0 && m == 0 {
		return nil
	}
	if (n+1)*(m+1) > maxDiffCells {
		out := make([]LineDiff, 0, n+m)
		for _, l := range x {
			out = append(out, LineDiff{'-', l})
		}
		for _, l := range y {
			out = append(out, LineDiff{'+', l})
		}
		return out
	}
	// t[i][j] = LCS length of x[i:], y[j:]
	t := make([][]int32, n+1)
	for i := range t {
		t[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if x[i] == y[j] {
				t[i][j] = t[i+1][j+1] + 1
			} else if t[i+1][j] >= t[i][j+1] {
				t[i][j] = t[i+1][j]
			} else {
				t[i][j] = t[i][j+1]
			}
		}
	}
	var out []LineDiff
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case x[i] == y[j]:
			out = append(out, LineDiff{' ', x[i]})
			i++
			j++
		case t[i+1][j] >= t[i][j+1]:
			out = append(out, LineDiff{'-', x[i]})
			i++
		default:
			out = append(out, LineDiff{'+', y[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, LineDiff{'-', x[i]})
	}
	for ; j < m; j++ {
		out = append(out, LineDiff{'+', y[j]})
	}
	return out
}

// Unified renders a diff with context lines around changes, like `diff -u`.
func Unified(d []LineDiff, context int) string {
	keep := make([]bool, len(d))
	for i, l := range d {
		if l.Op == ' ' {
			continue
		}
		for k := i - context; k <= i+context; k++ {
			if k >= 0 && k < len(d) {
				keep[k] = true
			}
		}
	}
	var b strings.Builder
	gap := false
	for i, l := range d {
		if !keep[i] {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteString("@@\n")
		}
		gap = false
		fmt.Fprintf(&b, "%c %s\n", l.Op, l.Text)
	}
	return b.String()
}

// Counts returns lines added and removed.
func Counts(d []LineDiff) (added, removed int) {
	for _, l := range d {
		switch l.Op {
		case '+':
			added++
		case '-':
			removed++
		}
	}
	return
}
