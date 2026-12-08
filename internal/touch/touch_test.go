package touch

import (
	"strings"
	"testing"

	"github.com/nice-bills/foresight/internal/report"
)

const run = `package main

import (
	"gno.land/r/gov/dao"
	valset "gno.land/r/sys/validators/v0"
	// "gno.land/r/commented/out"
)

func main(cur realm) {}
`

func TestImports(t *testing.T) {
	got := Imports(run)
	if len(got) != 2 || got[0] != "gno.land/r/gov/dao" || got[1] != "gno.land/r/sys/validators/v0" {
		t.Fatalf("%v", got)
	}
}

func TestPlan(t *testing.T) {
	p := For([]Msg{{Type: "run", Caller: "g1manfred47kzduec920z88wfr64ylksmdcedlf5", Files: []string{run}}})
	joined := strings.Join(p.Pages, " ")
	for _, want := range []string{"gno.land/r/sys/validators/v0:", "gno.land/r/gov/dao:", "gno.land/r/sys/validators/v2:"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing page %s in %v", want, p.Pages)
		}
	}
	if len(p.Realms) != 2 {
		t.Fatalf("realms %v", p.Realms)
	}
}

func TestRealmAddressShape(t *testing.T) {
	a := RealmAddress("gno.land/r/gov/dao")
	if !strings.HasPrefix(a, "g1") || len(a) != 40 {
		t.Fatal(a)
	}
}

// Every preview must watch the treasury page: a coin move below the
// large-outflow threshold still changes where GovDAO money went.
func TestTreasuryPageAlwaysWatched(t *testing.T) {
	p := For([]Msg{{Type: "call", Caller: "g1manfred47kzduec920z88wfr64ylksmdcedlf5",
		PkgPath: "gno.land/r/demo/x", To: "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"}})
	found := false
	for _, page := range p.Pages {
		if page == "gno.land/r/gov/dao/treasury/v0:" {
			found = true
		}
	}
	if !found {
		t.Fatalf("treasury page missing from %v", p.Pages)
	}
}

// A send to a brand-new address must be watched: that is exactly the balance
// a voter wants to see appear.
func TestSendWatchesRecipient(t *testing.T) {
	p := For([]Msg{{Type: "send", Caller: "g1manfred47kzduec920z88wfr64ylksmdcedlf5",
		To: "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"}})
	joined := strings.Join(p.Addrs, " ")
	for _, want := range []string{"g1manfred47kzduec920z88wfr64ylksmdcedlf5", "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("address %s missing from %v", want, p.Addrs)
		}
	}
}

// S10: a sensitive prefix the plan never snapshots can only fire on a body
// that imports the realm, so the flag would be accidental. Every prefix has a
// page or pseudo-page in Always.
func TestEverySensitivePrefixIsSnapshotted(t *testing.T) {
	for _, prefix := range report.SensitivePrefixes() {
		found := false
		for _, page := range Always {
			if strings.HasPrefix(page, prefix) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("sensitive prefix %q has no page in Always", prefix)
		}
	}
}

// The pseudo-pages hold the state no realm renders; a preview that stopped
// watching one would silently lose a whole class of findings.
func TestPseudoPagesAlwaysSnapshotted(t *testing.T) {
	joined := strings.Join(Always, " ")
	for _, key := range []string{ValidatorsKey, ParamsKey, GovDAOAllowedKey, GovDAOImplKey} {
		if !strings.Contains(joined, key) {
			t.Errorf("pseudo-page %s missing from Always", key)
		}
	}
}

// Every watched chain parameter is a full "<module>:<submodule>:<name>" key:
// a two-part key errors the whole params query, and a typo would fail every
// preview.
func TestParamKeysShape(t *testing.T) {
	for _, key := range ParamKeys {
		parts := strings.Split(key, ":")
		if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
			t.Errorf("param key %q is not <module>:<submodule>:<name>", key)
		}
	}
	if len(ParamKeys) == 0 {
		t.Fatal("no chain parameters watched")
	}
}

// A deploy must be recorded as a package so "New packages" can stop being zero
// on every note.
func TestPlanRecordsDeployTarget(t *testing.T) {
	p := For([]Msg{{Type: "addpkg", PkgPath: "gno.land/r/x/y"}})
	if len(p.Pkgs) != 1 || p.Pkgs[0] != "gno.land/r/x/y" {
		t.Fatalf("Pkgs %v", p.Pkgs)
	}
}

// S6: a treasury payment names its recipient only as a g1 literal in the body
// or in a call argument. Without it the note shows the treasury losing coins
// and no row for whoever received them.
func TestCoinRecipientsAreSnapshotted(t *testing.T) {
	const (
		recipient = "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"
		payer     = "g1manfred47kzduec920z88wfr64ylksmdcedlf5"
	)
	// In a MsgRun body.
	body := `package main

import "gno.land/r/gov/dao/treasury/v0"

func main(cur realm) {
	treasury.Send(cross(cur), "` + recipient + `", "1000ugnot")
}
`
	p := For([]Msg{{Type: "run", Caller: payer, Files: []string{body}}})
	if !strings.Contains(strings.Join(p.Addrs, " "), recipient) {
		t.Fatalf("body recipient missing from %v", p.Addrs)
	}

	// In a MsgCall argument.
	p = For([]Msg{{Type: "call", Caller: payer, PkgPath: "gno.land/r/gov/dao/treasury/v0",
		Func: "Send", Args: []string{recipient, "1000ugnot"}}})
	if !strings.Contains(strings.Join(p.Addrs, " "), recipient) {
		t.Fatalf("arg recipient missing from %v", p.Addrs)
	}

	// Not a coin amount: a malformed or too-short g1 token is not an address.
	if got := Addresses("g1short and g1" + strings.Repeat("A", 38)); len(got) != 0 {
		t.Fatalf("false address %v", got)
	}
	if got := Addresses("pay " + recipient + " now"); len(got) != 1 || got[0] != recipient {
		t.Fatalf("%v", got)
	}
}
