package report

import (
	"fmt"
	"regexp"
	"strings"
)

// Sensitive realm prefixes: a change in any of their pages is worth a flag.
var sensitive = []struct {
	prefix, what string
	sev          Severity
}{
	{"chain:validators", "the consensus validator set", High},
	{"gno.land/r/gov/dao/memberstore", "GovDAO membership", High},
	{"gno.land/r/gov/dao/treasury", "the GovDAO treasury", High},
	{"gno.land/r/gov/dao/impl", "GovDAO's implementation", High},
	{"gno.land/r/sys/validators", "the validator set", High},
	{"gno.land/r/sys/params", "chain parameters", High},
	{"gno.land/r/sys/users", "the user registry", Medium},
	{"gno.land/r/sys/names", "namespace ownership", Medium},
}

// addrRe is a bech32 g1 address as it appears in rendered pages.
var addrRe = regexp.MustCompile(`\bg1[a-z0-9]{38}\b`)

// addrLikeRe is looser: page text sometimes truncates or shortens an address
// ("g1evil" in prose), and the word-based rule must still see it. The strict
// rule (new-member) uses addrRe, because a false member flag is worse.
var addrLikeRe = regexp.MustCompile(`\bg1[a-z0-9]{2,}\b`)

// DefaultRules returns the built-in red-flag rules.
// largeTransfer is in ugnot; a value <= 0 disables the outflow rule (there is
// no useful meaning for "large" at zero: every gas payment would match).
func DefaultRules(largeTransfer int64) []Rule {
	return []Rule{
		ruleFailed,
		ruleSensitivePages,
		ruleNewMember,
		ruleRemovedMember,
		ruleLargeOutflow(largeTransfer),
		ruleNewPackages,
		ruleMemberWords,
	}
}

func ruleFailed(n *Note) []Flag {
	if n.Outcome.Success {
		return nil
	}
	return []Flag{{High, "fails", "The transaction fails: " + firstLine(n.Outcome.Error)}}
}

func ruleSensitivePages(n *Note) []Flag {
	var out []Flag
	seen := map[string]bool{}
	for _, p := range n.Pages {
		for _, s := range sensitive {
			if strings.HasPrefix(p.Key, s.prefix) && !seen[s.prefix] {
				seen[s.prefix] = true
				out = append(out, Flag{s.sev, "sensitive-realm", "Changes " + s.what + " (" + p.Key + ")"})
			}
		}
	}
	return out
}

func ruleLargeOutflow(limit int64) Rule {
	return func(n *Note) []Flag {
		if limit <= 0 {
			// A zero or negative threshold would flag any inflow (or anything
			// at all); the rule is off instead of meaningless.
			return nil
		}
		var out []Flag
		for _, c := range n.Balances {
			if c.Denom == "ugnot" && -c.Delta >= limit {
				out = append(out, Flag{High, "large-outflow",
					fmt.Sprintf("%s loses %s GNOT", c.Address, gnot(-c.Delta))})
			}
		}
		return out
	}
}

// addrsOnOps returns every address matching re on a diff line whose op is one
// of ops.
func addrsOnOps(d []LineDiff, re *regexp.Regexp, ops string) map[string]bool {
	out := map[string]bool{}
	for _, l := range d {
		if !strings.ContainsRune(ops, rune(l.Op)) {
			continue
		}
		for _, a := range re.FindAllString(l.Text, -1) {
			out[a] = true
		}
	}
	return out
}

// ruleNewMember reads the member store page literally: an added address that
// the page did not show before is a new membership entry, whatever the
// proposal's prose calls it. An address that also appears on a context or
// removed line is a moved row or a reworded line, not a new member. The
// sensitive-realm rule already says membership changed; this one names who.
func ruleNewMember(n *Note) []Flag {
	var out []Flag
	for _, p := range n.Pages {
		if !strings.HasPrefix(p.Key, "gno.land/r/gov/dao/memberstore") {
			continue
		}
		before := addrsOnOps(p.Diff, addrRe, " -")
		seen := map[string]bool{}
		for _, l := range p.Diff {
			if l.Op != '+' {
				continue
			}
			for _, a := range addrRe.FindAllString(l.Text, -1) {
				if before[a] || seen[a] {
					continue
				}
				seen[a] = true
				out = append(out, Flag{High, "new-member",
					"Adds " + a + " to the GovDAO member store (" + p.Key + ")"})
			}
		}
	}
	return out
}

// ruleRemovedMember is the mirror of ruleNewMember: an address that was on the
// page and is gone. A tier change or row move keeps the address on an added
// line, so it is not a removal. Only a still-existing page is considered; a
// realm that disappeared wholesale is already a sensitive change.
func ruleRemovedMember(n *Note) []Flag {
	var out []Flag
	for _, p := range n.Pages {
		if p.Kind != "changed" || !strings.HasPrefix(p.Key, "gno.land/r/gov/dao/memberstore") {
			continue
		}
		after := addrsOnOps(p.Diff, addrRe, " +")
		seen := map[string]bool{}
		for _, l := range p.Diff {
			if l.Op != '-' {
				continue
			}
			for _, a := range addrRe.FindAllString(l.Text, -1) {
				if after[a] || seen[a] {
					continue
				}
				seen[a] = true
				out = append(out, Flag{High, "member-removed",
					"Removes " + a + " from the GovDAO member store (" + p.Key + ")"})
			}
		}
	}
	return out
}

func ruleNewPackages(n *Note) []Flag {
	if len(n.NewPkgs) == 0 {
		return nil
	}
	return []Flag{{Info, "new-package", "Deploys " + strings.Join(n.NewPkgs, ", ")}}
}

// ruleMemberWords catches membership changes whose page diff mentions an
// address being added next to words like member/tier/admin/owner. Only an
// address the page did not already show counts: a reworded docs line that
// keeps the same address is not a new authority.
func ruleMemberWords(n *Note) []Flag {
	words := []string{"member", "tier", "admin", "owner", "operator"}
	var out []Flag
	for _, p := range n.Pages {
		before := addrsOnOps(p.Diff, addrLikeRe, " -")
		seen := map[string]bool{}
		for _, l := range p.Diff {
			if l.Op != '+' {
				continue
			}
			low := strings.ToLower(l.Text)
			if !strings.Contains(low, "g1") {
				continue
			}
			for _, w := range words {
				if !strings.Contains(low, w) {
					continue
				}
				for _, a := range addrLikeRe.FindAllString(l.Text, -1) {
					if before[a] || seen[a] {
						continue
					}
					seen[a] = true
					out = append(out, Flag{High, "new-authority",
						fmt.Sprintf("New %s entry on %s: %q", w, p.Key, strings.TrimSpace(l.Text))})
				}
				break
			}
		}
	}
	return out
}

func gnot(ugnot int64) string {
	sign := ""
	if ugnot < 0 {
		sign, ugnot = "-", -ugnot
	}
	return fmt.Sprintf("%s%d.%06d", sign, ugnot/1_000_000, ugnot%1_000_000)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
