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
	Func    string   // MsgCall function name
	To      string   // bank send recipient
	Args    []string // MsgCall arguments (may name a coin recipient)
	Files   []string // MsgRun / MsgAddPkg source bodies
}

// Pseudo-page keys. They are not realms: the snapshot resolves them with a node
// query (validators, params, vm/qeval) because the state they hold is rendered
// nowhere, or changes without the page saying so.
const (
	// ValidatorsKey holds the consensus validator set as "address power" lines.
	ValidatorsKey = "chain:validators"
	// ParamsKey holds the chain parameter keys in ParamKeys.
	ParamsKey = "chain:params"
	// GovDAOAllowedKey holds GovDAO's AllowedDAOs list: the realms allowed to
	// replace the DAO implementation, read the member store and spend treasury.
	GovDAOAllowedKey = "govdao:allowed"
	// GovDAOImplKey holds the concrete type GovDAO runs: an implementation
	// upgrade changes it (and is allowed only for a realm already in
	// AllowedDAOs).
	GovDAOImplKey = "govdao:impl"
)

// ParamKeys are the chain parameters every preview watches. They are the keys
// the chain can change by vote and that no realm page renders: a halt schedule,
// the MsgRun submitter list, the package approver list, storage price, the
// fee collector, the bank transfer restrictions and the validator-operator
// fees. node:valset:* is deliberately absent: the validator set is watched as
// ValidatorsKey, and the raw valset key is a large, encoded blob.
var ParamKeys = []string{
	"node:p:halt_height",
	"node:p:halt_min_version",
	"vm:p:pkg_approvers",
	"vm:p:run_submitters",
	"vm:p:storage_price",
	"auth:p:fee_collector",
	"auth:p:unrestricted_addrs",
	"bank:p:restricted_denoms",
	"node:valoper:register_fee",
	"node:valoper:rotation_fee",
	"node:valoper:rotation_period_blocks",
}

// Always is snapshotted for every preview: the realms and pseudo-pages whose
// change is always worth knowing about. The treasury page is here so that
// moving coins out is visible even below the large-outflow threshold; the
// member store, the params list and the GovDAO allowlist are where authority
// and chain-wide parameters change. Every realm whose change report's
// sensitive-realm rule flags is here too, and a test enforces that pairing.
var Always = []string{
	ValidatorsKey,
	ParamsKey,
	GovDAOAllowedKey,
	GovDAOImplKey,
	"gno.land/r/gov/dao:",
	"gno.land/r/gov/dao/memberstore/v0:",
	"gno.land/r/gov/dao/treasury/v0:",
	"gno.land/r/gov/dao/impl/v0:",
	"gno.land/r/sys/validators/v0:",
	"gno.land/r/sys/validators/v2:",
	"gno.land/r/sys/params:",
	"gno.land/r/sys/users:",
	"gno.land/r/sys/names:",
}

// AlwaysAddrs are the GovDAO-held treasuries.
var AlwaysAddrs = []string{
	RealmAddress("gno.land/r/gov/dao"),
	RealmAddress("gno.land/r/gov/dao/treasury/v0"),
}

var importRe = regexp.MustCompile(`"(gno\.land/r/[A-Za-z0-9_./-]+)"`)

// addrRe matches a bech32 account address in a proposal body or a call
// argument. A treasury payment names its recipient only as such a literal, so
// without this the recipient's balance row was missing from the note.
var addrRe = regexp.MustCompile(`\bg1[a-z0-9]{38}\b`)

// Addresses returns the account addresses named in Gno source or in call
// arguments.
func Addresses(s string) []string {
	return addrRe.FindAllString(s, -1)
}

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
	// Pkgs are the package paths the messages deploy (MsgAddPkg targets). The
	// snapshot records which of them exist, so a deploy shows up as "new
	// package" instead of the count being zero on every note.
	Pkgs []string
}

// For returns the snapshot plan for a set of messages.
func For(msgs []Msg) Plan {
	pages := map[string]bool{}
	addrs := map[string]bool{}
	realms := map[string]bool{}
	pkgs := map[string]bool{}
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
		for _, a := range m.Args {
			for _, x := range Addresses(a) {
				addrs[x] = true
			}
		}
		addRealm(m.PkgPath)
		if m.Type == "addpkg" && m.PkgPath != "" {
			pkgs[m.PkgPath] = true
		}
		for _, f := range m.Files {
			for _, r := range Imports(f) {
				addRealm(r)
			}
			// A coin recipient named in the body (e.g. a treasury payment to
			// a member) is part of the effect, so snapshot its balances.
			for _, x := range Addresses(f) {
				addrs[x] = true
			}
		}
	}
	return Plan{Pages: keys(pages), Addrs: keys(addrs), Realms: keys(realms), Pkgs: keys(pkgs)}
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
