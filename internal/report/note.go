package report

import (
	"fmt"
	"sort"
	"strconv"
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
	Before  string     `json:"before,omitempty"`
	After   string     `json:"after,omitempty"`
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
	// the fork as a stand-in key sets the key's address to "stand-in key
	// fsuser", so the reader can see whose balance changed without decoding
	// bech32 — and does not mistake it for their own account. A proposal preview
	// labels its own voter keys ("preview key fs1") the same way.
	Labels map[string]string `json:"labels,omitempty"`
	// StandIn marks a run that signed as a local key because the real sender's
	// key is not available. Markdown then says, in words, what the stand-in
	// account is and is not.
	StandIn bool `json:"stand_in,omitempty"`
	// StandInBalance is the stand-in's ugnot balance before the run.
	StandInBalance int64 `json:"stand_in_balance,omitempty"`
	// Fees is, per address, the transaction fee the fork charged the preview
	// itself to replay the transaction. ExcludeFee takes it out of the Delta
	// column, so a fee is never reported as the proposal's effect.
	Fees map[string]int64 `json:"fees,omitempty"`
	// Caveats are known differences between the fork this note ran on and
	// mainnet, printed before the flags so a fork value is never read as a
	// fact about the chain. The previewer fills them in; an empty list means
	// none.
	Caveats []string `json:"caveats,omitempty"`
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
		pc := PageChange{Key: k, Kind: "changed", Before: a, After: b}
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

// ExcludeFee removes the replay cost from the balance rows: the fork charged
// the preview key fee ugnot for the transaction that ran the effect. A row
// that changed only by that fee disappears; a row that also moved coins keeps
// the real effect, and the fee is reported in a line below the table.
//
// Only the ugnot row can carry the fee. Matching every denom of the address
// added a ugnot fee to an unrelated token row (S8). Before and After stay the
// real balances, so the table's Change column is labelled "fee excluded"
// whenever this is used.
func (n *Note) ExcludeFee(addr string, fee int64) {
	if fee <= 0 {
		return
	}
	kept := n.Balances[:0]
	adjusted := false
	for _, c := range n.Balances {
		if c.Address == addr && c.Denom == "ugnot" {
			adjusted = true
			c.Delta += fee
			if c.Delta == 0 {
				continue // fee-only noise: the transaction itself moved nothing
			}
		}
		kept = append(kept, c)
	}
	n.Balances = kept
	if adjusted {
		if n.Fees == nil {
			n.Fees = map[string]int64{}
		}
		n.Fees[addr] += fee
	}
}

// Markdown renders the note for humans (and for gnoweb).
func (n *Note) Markdown() string {
	return n.markdown(true)
}

// SummaryMarkdown renders the note without the off-chain page diff blocks.
// notes/v1 stores the summary as Body and computes page diffs on chain from
// each page's before/after Render text.
func (n *Note) SummaryMarkdown() string {
	return n.markdown(false)
}

func (n *Note) markdown(includePages bool) string {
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
	if len(n.Caveats) > 0 {
		b.WriteString("## Fork artifacts\n\n")
		for _, c := range n.Caveats {
			fmt.Fprintf(&b, "- %s\n", c)
		}
		b.WriteString("\n")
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
		changeHead := "Change"
		if len(n.Fees) > 0 {
			// The fee is removed from Change but Before/After are the real
			// balances, so say what the column is (S8).
			changeHead = "Change (fee excluded)"
		}
		fmt.Fprintf(&b, "| Address | Denom | Before | After | %s |\n|---|---|---|---|---|\n", changeHead)
		for _, c := range n.Balances {
			fmt.Fprintf(&b, "| %s | %s | %d | %d | %+d |\n", n.displayAddr(c.Address), c.Denom, c.Before, c.After, c.Delta)
		}
		b.WriteString("\n")
	}
	for _, a := range sortedFeeAddrs(n.Fees) {
		fmt.Fprintf(&b, "_The Change column for %s excludes the %d ugnot fee the fork charged it to replay the transaction._\n\n",
			n.displayAddr(a), n.Fees[a])
	}
	if len(n.Fees) > 0 {
		b.WriteString("_Where Before−After still differs from Change, the rest is the chain's storage-deposit charge for the rows the transaction added " +
			"(refunded if they are removed later); it is not a coin the proposal paid out._\n\n")
	}
	if includePages {
		for _, p := range n.Pages {
			fmt.Fprintf(&b, "### %s (%s, +%d −%d)\n\n```diff\n%s```\n\n", p.Key, p.Kind, p.Added, p.Removed, p.Unified)
		}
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
// It is deliberately blunt about the stand-in's balance and the slim fork: a
// note must not suggest the reader's own account was previewed.
func (n *Note) standInLine() string {
	if !n.StandIn || len(n.Labels) == 0 {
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
	balance := "which is not funded on this fork"
	if n.StandInBalance > 0 {
		balance = "funded with " + gnotText(n.StandInBalance) + " on this fork"
	}
	return "**Signed on the fork as a stand-in.** " + strings.Join(parts, ", ") +
		" is an ordinary local test account, not the transaction's sender: it has no GovDAO membership and no run-submitter right, and it is " +
		balance + ". The fork is slim (only governance history is replayed), so membership-, permission- and balance-gated steps can behave differently from mainnet. " +
		"Its balance change below is what the sender's account would see only if it started from that balance with the same permissions."
}

// gnotText renders ugnot as GNOT for prose.
func gnotText(ugnot int64) string {
	return strconv.FormatFloat(float64(ugnot)/1e6, 'f', -1, 64) + " GNOT"
}

// sortedFeeAddrs returns the fee map's addresses in a stable order.
func sortedFeeAddrs(m map[string]int64) []string {
	out := make([]string, 0, len(m))
	for a := range m {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}
