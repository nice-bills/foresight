package report

import (
	"fmt"
	"sort"
	"strings"
)

// Severity of a red flag.
type Severity string

const (
	High   Severity = "high"
	Medium Severity = "medium"
	Info   Severity = "info"
)

// Flag is one red flag shown at the top of a note.
type Flag struct {
	Severity Severity `json:"severity"`
	Rule     string   `json:"rule"`
	Message  string   `json:"message"`
}

// PageChange is the diff of one page.
type PageChange struct {
	Key     string     `json:"key"`
	Kind    string     `json:"kind"` // changed, appeared, disappeared
	Added   int        `json:"added"`
	Removed int        `json:"removed"`
	Diff    []LineDiff `json:"-"`
	Unified string     `json:"unified"`
}

// BalanceChange is the change of one address in one denom.
type BalanceChange struct {
	Address string `json:"address"`
	Denom   string `json:"denom"`
	Before  int64  `json:"before"`
	After   int64  `json:"after"`
	Delta   int64  `json:"delta"`
}

// Note is the fiscal note for one transaction.
type Note struct {
	Title    string          `json:"title"`
	Height   int64           `json:"height"`
	Outcome  Outcome         `json:"outcome"`
	Flags    []Flag          `json:"flags"`
	Pages    []PageChange    `json:"pages"`
	Balances []BalanceChange `json:"balances"`
	NewPkgs  []string        `json:"new_packages,omitempty"`
	// Labels renames addresses in the rendered note. A preview that runs on
	// the fork as a stand-in key sets the key's address to "you (fs1)", so
	// the reader can see whose balance changed without decoding bech32.
	Labels map[string]string `json:"labels,omitempty"`
}

// Rule inspects a finished note and returns any flags.
type Rule func(n *Note) []Flag

// Build compares two snapshots and applies the rules.
func Build(title string, before, after Snapshot, out Outcome, rules []Rule) *Note {
	n := &Note{Title: title, Height: before.Height, Outcome: out}

	keys := map[string]bool{}
	for k := range before.Pages {
		keys[k] = true
	}
	for k := range after.Pages {
		keys[k] = true
	}
	for _, k := range sortedKeys(keys) {
		a, aok := before.Pages[k]
		b, bok := after.Pages[k]
		if aok && bok {
			// a page that only moved its "at height N" line (N being this
			// snapshot's own height), or re-encoded an inline image, did not
			// change
			a, b = normalizePage(a, before.Height), normalizePage(b, after.Height)
			if a == b {
				continue
			}
		}
		pc := PageChange{Key: k, Kind: "changed"}
		switch {
		case !aok:
			pc.Kind = "appeared"
		case !bok:
			pc.Kind = "disappeared"
		}
		pc.Diff = DiffLines(a, b)
		if pc.Kind == "changed" && len(pc.Diff) == 0 {
			// differs only in line endings (normalizePage covered heights and
			// inline images) — not a change
			continue
		}
		pc.Added, pc.Removed = Counts(pc.Diff)
		pc.Unified = Unified(pc.Diff, 2)
		n.Pages = append(n.Pages, pc)
	}

	addrs := map[string]bool{}
	for a := range before.Balances {
		addrs[a] = true
	}
	for a := range after.Balances {
		addrs[a] = true
	}
	for _, a := range sortedKeys(addrs) {
		denoms := map[string]bool{}
		for d := range before.Balances[a] {
			denoms[d] = true
		}
		for d := range after.Balances[a] {
			denoms[d] = true
		}
		for _, d := range sortedKeys(denoms) {
			x, y := before.Balances[a][d], after.Balances[a][d]
			if x != y {
				n.Balances = append(n.Balances, BalanceChange{a, d, x, y, y - x})
			}
		}
	}

	had := map[string]bool{}
	for _, p := range before.Packages {
		had[p] = true
	}
	for _, p := range after.Packages {
		if !had[p] {
			n.NewPkgs = append(n.NewPkgs, p)
		}
	}
	sort.Strings(n.NewPkgs)

	for _, r := range rules {
		n.Flags = append(n.Flags, r(n)...)
	}
	sort.SliceStable(n.Flags, func(i, j int) bool { return rank(n.Flags[i].Severity) < rank(n.Flags[j].Severity) })
	return n
}

func rank(s Severity) int {
	switch s {
	case High:
		return 0
	case Medium:
		return 1
	}
	return 2
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// forkLine is printed in every note. A preview always runs on a copy of chain
// state, so member tiers, YES percentages and validator powers on the pages are
// the copy's values; without the line a reader could take a local validator at
// power 1,000,000 as mainnet's.
const forkLine = "**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's."

// Markdown renders the note for humans (and for gnoweb).
func (n *Note) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Foresight: %s\n\n", n.Title)
	if n.Outcome.Success {
		fmt.Fprintf(&b, "**Result: succeeds** (gas %d, simulated at height %d)\n\n", n.Outcome.GasUsed, n.Height)
	} else {
		fmt.Fprintf(&b, "**Result: FAILS** at height %d\n\n```\n%s\n```\n\n", n.Height, n.Outcome.Error)
	}
	if line := n.standInLine(); line != "" {
		b.WriteString(line + "\n\n")
	}
	b.WriteString(forkLine + "\n\n")
	if len(n.Flags) > 0 {
		b.WriteString("## Red flags\n\n")
		for _, f := range n.Flags {
			fmt.Fprintf(&b, "- **%s** %s _(%s)_\n", strings.ToUpper(string(f.Severity)), f.Message, f.Rule)
		}
		b.WriteString("\n")
	}
	b.WriteString("## Fiscal note\n\n")
	fmt.Fprintf(&b, "- Pages changed: %d\n- Balances changed: %d\n- New packages: %d\n- Realms touched (those that emitted events, else the ones the tx calls or imports): %s\n\n",
		len(n.Pages), len(n.Balances), len(n.NewPkgs), orNone(n.Outcome.Touched))
	if len(n.Balances) > 0 {
		b.WriteString("| Address | Denom | Before | After | Change |\n|---|---|---|---|---|\n")
		for _, c := range n.Balances {
			fmt.Fprintf(&b, "| %s | %s | %d | %d | %+d |\n", n.displayAddr(c.Address), c.Denom, c.Before, c.After, c.Delta)
		}
		b.WriteString("\n")
	}
	for _, p := range n.Pages {
		fmt.Fprintf(&b, "### %s (%s, +%d −%d)\n\n```diff\n%s```\n\n", p.Key, p.Kind, p.Added, p.Removed, p.Unified)
	}
	return b.String()
}

func orNone(s []string) string {
	if len(s) == 0 {
		return "none"
	}
	return strings.Join(s, ", ")
}

// displayAddr is addr with its label first, so a table row still carries the
// real address next to a human name.
func (n *Note) displayAddr(addr string) string {
	if l := n.Labels[addr]; l != "" {
		return l + " `" + addr + "`"
	}
	return addr
}

// standInLine says, in words, whose account the run charged when the chain
// copy signed with a local key instead of the transaction's original sender.
func (n *Note) standInLine() string {
	if len(n.Labels) == 0 {
		return ""
	}
	keys := make([]string, 0, len(n.Labels))
	for a := range n.Labels {
		keys = append(keys, a)
	}
	sort.Strings(keys)
	var parts []string
	for _, a := range keys {
		parts = append(parts, n.Labels[a]+" `"+a+"`")
	}
	return "**Signed on the fork as a stand-in.** " + strings.Join(parts, ", ") +
		" stands in for the transaction's original sender, so its balance change below is what your account would see."
}
