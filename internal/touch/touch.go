// Package touch works out which pages and balances a transaction can
// change, so Foresight knows what to snapshot before and after.
//
// It is generous on purpose: snapshotting a page that does not change costs
// one query, while missing one hides a change from the voter.
package touch

import (
	"regexp"
	"sort"
	"strings"
)

// Msg is the part of a gno.land message Foresight needs.
type Msg struct {
	Type    string   // "call", "run", "addpkg", "send"
	Caller  string   // signer / creator / from
	PkgPath string   // call target, or addpkg path
	To      string   // bank send recipient
	Files   []string // MsgRun / MsgAddPkg source bodies
}

// Always is snapshotted for every preview: the realms whose change is
// always worth knowing about. The treasury page is here so that moving coins
// out is visible even below the large-outflow threshold; the member store and
// sys/params pages are where authority and chain-wide parameters change.
var Always = []string{
	"gno.land/r/gov/dao:",
	"gno.land/r/gov/dao/memberstore/v0:",
	"gno.land/r/gov/dao/treasury/v0:",
	"gno.land/r/sys/validators/v2:",
	"gno.land/r/sys/params:",
}

// AlwaysAddrs are the GovDAO-held treasuries.
var AlwaysAddrs = []string{
	RealmAddress("gno.land/r/gov/dao"),
	RealmAddress("gno.land/r/gov/dao/treasury/v0"),
}

var importRe = regexp.MustCompile(`"(gno\.land/r/[A-Za-z0-9_./-]+)"`)

// Imports returns realm paths imported (or quoted) by Gno source.
func Imports(src string) []string {
	var out []string
	for _, m := range importRe.FindAllStringSubmatch(stripComments(src), -1) {
		out = append(out, m[1])
	}
	return out
}

var lineComment = regexp.MustCompile(`(?m)//.*$`)
var blockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

func stripComments(s string) string {
	return lineComment.ReplaceAllString(blockComment.ReplaceAllString(s, ""), "")
}

// Plan is what to snapshot.
type Plan struct {
	Pages  []string // "pkgpath:renderpath"
	Addrs  []string
	Realms []string // realms the tx calls or imports
}

// For returns the snapshot plan for a set of messages.
func For(msgs []Msg) Plan {
	pages := map[string]bool{}
	addrs := map[string]bool{}
	realms := map[string]bool{}
	for _, p := range Always {
		pages[p] = true
	}
	for _, a := range AlwaysAddrs {
		addrs[a] = true
	}
	addRealm := func(p string) {
		if !strings.HasPrefix(p, "gno.land/r/") {
			return
		}
		realms[p] = true
		pages[p+":"] = true
		addrs[RealmAddress(p)] = true
	}
	for _, m := range msgs {
		if m.Caller != "" {
			addrs[m.Caller] = true
		}
		if m.To != "" {
			addrs[m.To] = true
		}
		addRealm(m.PkgPath)
		for _, f := range m.Files {
			for _, r := range Imports(f) {
				addRealm(r)
			}
		}
	}
	return Plan{Pages: keys(pages), Addrs: keys(addrs), Realms: keys(realms)}
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
