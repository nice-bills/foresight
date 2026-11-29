package touch

import (
	"strings"
	"testing"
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
