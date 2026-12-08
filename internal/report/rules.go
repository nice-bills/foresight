package report

import (
	"fmt"
	"regexp"
	"strings"
)

// Sensitive realm prefixes: a change in any of their pages is worth a flag.
// Every prefix here must have a page (or pseudo-page) in touch.Always, or the
// flag can only fire on a body that imports the realm; a test enforces the
// pairing.
var sensitive = []struct {
	prefix, what string
	sev          Severity
}{
	{"chain:validators", "the consensus validator set", High},
	{"chain:params", "the chain parameters", High},
	{"govdao:", "GovDAO's authority list or implementation", High},
	{"gno.land/r/gov/dao/memberstore", "GovDAO membership", High},
	{"gno.land/r/gov/dao/treasury", "the GovDAO treasury", High},
	{"gno.land/r/gov/dao/impl", "GovDAO's implementation", High},
	{"gno.land/r/sys/validators", "the validator set", High},
	{"gno.land/r/sys/params", "chain parameters", High},
	{"gno.land/r/sys/users", "the user registry", Medium},
	{"gno.land/r/sys/names", "namespace ownership", Medium},
}

// SensitivePrefixes lists the page-key prefixes whose change always raises a
// flag. touch.Always must snapshot a page for each one; a test enforces it.
func SensitivePrefixes() []string {
	out := make([]string, 0, len(sensitive))
	for _, s := range sensitive {
		out = append(out, s.prefix)
	}
	return out
}

// sensitiveFor returns the description and severity of the sensitive entry key
// falls under, if any.
func sensitiveFor(key string) (what string, sev Severity, ok bool) {
	for _, s := range sensitive {
		if strings.HasPrefix(key, s.prefix) {
			return s.what, s.sev, true
		}
	}
	return "", "", false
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
		ruleImplReplaced,
		ruleAuthorityEvents,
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
		what, sev, ok := sensitiveFor(p.Key)
		if !ok || seen[what] {
			continue
		}
		seen[what] = true
		out = append(out, Flag{sev, "sensitive-realm", "Changes " + what + " (" + p.Key + ")"})
	}
	return out
}

// ImplReplacedEvent is the synthetic event a preview adds when the executed
// proposal's page is rendered by a new GovDAO implementation. UpdateImpl emits
// nothing and ignores an empty allowlist, so with the allowlist text already
// unchanged the only evidence is the page; the event carries it to the rule.
const ImplReplacedEvent = "GovDAOImplReplaced"

// ruleImplReplaced flags a proposal that swapped the GovDAO implementation: the
// DAO instance, and with it every pending proposal, is replaced even when no
// visible page or allowlist changed (S9 in docs/review-opus-2.md).
func ruleImplReplaced(n *Note) []Flag {
	for _, e := range n.Outcome.Events {
		if e.Type == ImplReplacedEvent {
			return []Flag{{High, "dao-impl-replaced",
				"Replaces the GovDAO implementation (the proposal page is rendered by a new DAO instance; pending proposals are orphaned)"}}
		}
	}
	return nil
}

// ruleAuthorityEvents reads the events the transaction emitted. A parameter or
// halt proposal changes state no realm renders, so its event is the only
// evidence in the note that authority moved; the event rules flag it even when
// every watched page is unchanged.
func ruleAuthorityEvents(n *Note) []Flag {
	var out []Flag
	seen := map[string]bool{}
	add := func(rule, msg string) {
		if seen[rule+"|"+msg] {
			return
		}
		seen[rule+"|"+msg] = true
		out = append(out, Flag{High, rule, msg})
	}
	for _, e := range n.Outcome.Events {
		switch e.Type {
		case "set_halt":
			msg := "Sets a chain halt"
			if h := e.Attrs["height"]; h != "" && h != "0" {
				msg += " at height " + h
			} else {
				msg += " (height 0: cancels the scheduled halt)"
			}
			if v := e.Attrs["min_version"]; v != "" {
				msg += ", and requires binary " + v + " or later to resume"
			}
			add("halt", msg)
		case "set":
			// Only the params realm sets a chain parameter. Any realm can emit
			// an event named "set"; requiring the emitter's path stops a game
			// from being reported as a chain-parameter change (N4).
			if e.PkgPath != "gno.land/r/sys/params" {
				continue
			}
			msg := "Sets a chain parameter"
			if k := e.Attrs["key"]; k != "" {
				msg += " (" + k + ")"
			}
			add("param-set", msg)
		case "ParamDelegateSet":
			add("param-delegated", "Delegates a chain parameter to another realm ("+
				e.Attrs["key"]+" → "+e.Attrs["to"]+")")
		case "ParamDelegateCleared":
			add("param-delegated", "Withdraws a chain parameter delegation ("+e.Attrs["key"]+")")
		case "ParamDelegateWrite":
			add("param-delegated", "A delegated realm writes a chain parameter ("+e.Attrs["key"]+")")
		case "SetRunSubmitters":
			add("param-set", "Sets the MsgRun submitter list (vm:p:run_submitters)")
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
//
// The words are matched whole: "frontier", "remember" and "co-owner" are not
// "tier", "member" and "owner", and an ordinary token mint that mentions an
// owner must not read as an authority change. On a sensitive page the word is
// High; elsewhere it is Info, because "token 2 owner g1..." is ordinary realm
// text, not a sign that authority moved.
func ruleMemberWords(n *Note) []Flag {
	words := []string{"member", "tier", "admin", "owner", "operator"}
	var out []Flag
	for _, p := range n.Pages {
		_, sev, ok := sensitiveFor(p.Key)
		if !ok {
			sev = Info
		}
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
				if !containsWord(low, w) {
					continue
				}
				for _, a := range addrLikeRe.FindAllString(l.Text, -1) {
					if before[a] || seen[a] {
						continue
					}
					seen[a] = true
					out = append(out, Flag{sev, "new-authority",
						fmt.Sprintf("New %s entry on %s: %q", w, p.Key, strings.TrimSpace(l.Text))})
				}
				break
			}
		}
	}
	return out
}

// containsWord reports whether low contains w as a whole word: the bytes on
// either side must not be part of a word. The words searched for are ordinary
// English words inside page prose, so a letter, digit, underscore or hyphen
// next to the hit means it is part of a longer word.
func containsWord(low, w string) bool {
	for i := 0; i < len(low); {
		j := strings.Index(low[i:], w)
		if j < 0 {
			return false
		}
		start := i + j
		end := start + len(w)
		before := start == 0 || !wordByte(low[start-1])
		after := end == len(low) || !wordByte(low[end])
		if before && after {
			return true
		}
		i = start + 1
	}
	return false
}

// wordByte reports whether b can be part of a word in page text. Bytes of
// multibyte UTF-8 characters count, so a word glued to a non-ASCII letter is
// not a match either.
func wordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' ||
		b >= '0' && b <= '9' || b == '_' || b == '-' || b >= 0x80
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
