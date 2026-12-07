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

// DefaultRules returns the built-in red-flag rules.
// largeTransfer is in ugnot.
func DefaultRules(largeTransfer int64) []Rule {
	return []Rule{
		ruleFailed,
		ruleSensitivePages,
		ruleNewMember,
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

// ruleNewMember reads the member store page literally: an added line carrying
// an address is a new membership entry, whatever the proposal's prose calls
// it. The sensitive-realm rule already says membership changed; this one names
// who.
func ruleNewMember(n *Note) []Flag {
	var out []Flag
	for _, p := range n.Pages {
		if !strings.HasPrefix(p.Key, "gno.land/r/gov/dao/memberstore") {
			continue
		}
		for _, l := range p.Diff {
			if l.Op != '+' {
				continue
			}
			for _, a := range addrRe.FindAllString(l.Text, -1) {
				out = append(out, Flag{High, "new-member",
					"Adds " + a + " to the GovDAO member store (" + p.Key + ")"})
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
// address being added next to words like member/tier/admin/owner.
func ruleMemberWords(n *Note) []Flag {
	words := []string{"member", "tier", "admin", "owner", "operator"}
	var out []Flag
	for _, p := range n.Pages {
		for _, l := range p.Diff {
			if l.Op != '+' {
				continue
			}
			low := strings.ToLower(l.Text)
			if !strings.Contains(low, "g1") {
				continue
			}
			for _, w := range words {
				if strings.Contains(low, w) {
					out = append(out, Flag{High, "new-authority",
						fmt.Sprintf("New %s entry on %s: %q", w, p.Key, strings.TrimSpace(l.Text))})
					break
				}
			}
		}
	}
	return out
}

func gnot(ugnot int64) string {
	return fmt.Sprintf("%d.%06d", ugnot/1_000_000, ugnot%1_000_000)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
