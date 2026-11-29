package report

import (
	"strings"
	"testing"
)

func TestDiffLines(t *testing.T) {
	d := DiffLines("a\nb\nc\n", "a\nB\nc\nd\n")
	add, rem := Counts(d)
	if add != 2 || rem != 1 {
		t.Fatalf("added %d removed %d, want 2/1: %v", add, rem, d)
	}
	if DiffLines("same", "same") != nil {
		t.Fatal("equal inputs must give nil diff")
	}
}

func TestDiffHugeFallsBack(t *testing.T) {
	a := strings.Repeat("x\n", 3000)
	b := strings.Repeat("y\n", 3000)
	add, rem := Counts(DiffLines(a, b))
	if add != 3000 || rem != 3000 {
		t.Fatalf("got +%d -%d", add, rem)
	}
}

func TestBuildValidatorProposal(t *testing.T) {
	before := Snapshot{Height: 100,
		Pages:    map[string]string{"gno.land/r/sys/validators/v2:": "# Validators\n- g1abc power 1\n"},
		Balances: map[string]map[string]int64{"g1treasury": {"ugnot": 50_000_000_000}}}
	after := Snapshot{Height: 100,
		Pages:    map[string]string{"gno.land/r/sys/validators/v2:": "# Validators\n- g1abc power 60\n"},
		Balances: map[string]map[string]int64{"g1treasury": {"ugnot": 10_000_000_000}, "g1x": {"ugnot": 40_000_000_000}}}
	n := Build("Set Mithrandir to 60", before, after, Outcome{Success: true, GasUsed: 1234}, DefaultRules(1_000_000_000))
	if len(n.Pages) != 1 || len(n.Balances) != 2 {
		t.Fatalf("pages %d balances %d", len(n.Pages), len(n.Balances))
	}
	rules := map[string]bool{}
	for _, f := range n.Flags {
		rules[f.Rule] = true
	}
	if !rules["sensitive-realm"] || !rules["large-outflow"] {
		t.Fatalf("missing flags: %+v", n.Flags)
	}
	if n.Flags[0].Severity != High {
		t.Fatal("high flags must come first")
	}
	md := n.Markdown()
	if !strings.Contains(md, "power 60") || !strings.Contains(md, "succeeds") {
		t.Fatal(md)
	}
}

func TestDisguisedMemberAdd(t *testing.T) {
	before := Snapshot{Pages: map[string]string{"gno.land/r/gov/dao:members": "## Members\n- g1aaa (T1)\n"}}
	after := Snapshot{Pages: map[string]string{"gno.land/r/gov/dao:members": "## Members\n- g1aaa (T1)\n- g1evil member (T1)\n"}}
	n := Build("Update docs link", before, after, Outcome{Success: true}, DefaultRules(1))
	found := false
	for _, f := range n.Flags {
		if f.Rule == "new-authority" {
			found = true
		}
	}
	if !found {
		t.Fatalf("disguised member add not flagged: %+v", n.Flags)
	}
}

func TestFailed(t *testing.T) {
	n := Build("bad vote", Snapshot{}, Snapshot{}, Outcome{Error: "cannot allocate gno.land/r/gov/dao.VoteRequest in realm\nstack..."}, DefaultRules(1))
	if len(n.Flags) == 0 || n.Flags[0].Rule != "fails" {
		t.Fatalf("%+v", n.Flags)
	}
	if !strings.Contains(n.Markdown(), "FAILS") {
		t.Fatal("markdown must say FAILS")
	}
}
