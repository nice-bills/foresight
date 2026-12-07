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

// A page whose only difference is the block height it was rendered at did not
// change: a preview runs from a different block than the before snapshot, so
// without this every note carried "Valset at height N" as a change.
func TestHeightOnlyChangeIsNotAPage(t *testing.T) {
	before := Snapshot{Pages: map[string]string{
		"gno.land/r/sys/validators/v0:": "## Valset at height 1910642\n\n- #0: g1abc (20)\n",
	}}
	after := Snapshot{Pages: map[string]string{
		"gno.land/r/sys/validators/v0:": "## Valset at height 1910645\n\n- #0: g1abc (20)\n",
	}}
	n := Build("no-op", before, after, Outcome{Success: true}, DefaultRules(1))
	if len(n.Pages) != 0 {
		t.Fatalf("height-only change reported as a page: %+v", n.Pages)
	}
}

// The same normalization must not hide a real change on the same page.
func TestHeightNormalizedRealChangeStillShows(t *testing.T) {
	before := Snapshot{Pages: map[string]string{
		"gno.land/r/sys/validators/v0:": "## Valset at height 1910642\n\n- #5: g1abc (60)\n",
	}}
	after := Snapshot{Pages: map[string]string{
		"gno.land/r/sys/validators/v0:": "## Valset at height 1910645\n\n- #5: g1abc (1)\n",
	}}
	n := Build("set power", before, after, Outcome{Success: true}, DefaultRules(1))
	if len(n.Pages) != 1 {
		t.Fatalf("pages %d, want 1", len(n.Pages))
	}
	if add, rem := n.Pages[0].Added, n.Pages[0].Removed; add != 1 || rem != 1 {
		t.Fatalf("added %d removed %d, want 1/1:\n%s", add, rem, n.Pages[0].Unified)
	}
	if strings.Contains(n.Pages[0].Unified, "1910642") || strings.Contains(n.Pages[0].Unified, "1910645") {
		t.Fatalf("raw height leaked into the diff:\n%s", n.Pages[0].Unified)
	}
}

// A member store row is flagged by address, even when the page renders a tier
// chip instead of the word "member".
func TestNewMemberFromMemberstoreRow(t *testing.T) {
	row := "| ![T1 colored chip](data:image/svg+xml;base64,PHN2Zz4=) T1 | g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp |\n"
	before := Snapshot{Pages: map[string]string{
		"gno.land/r/gov/dao/memberstore/v0:members": "## Members\n\n| Tier | Address |\n|---|---|\n| T1 | g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul |\n",
	}}
	after := Snapshot{Pages: map[string]string{
		"gno.land/r/gov/dao/memberstore/v0:members": "## Members\n\n| Tier | Address |\n|---|---|\n| T1 | g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul |\n" + row,
	}}
	// the title lies: it says the proposal only fixes a docs link
	n := Build("Fix GovDAO docs link", before, after, Outcome{Success: true}, DefaultRules(1))
	var member, sensitive bool
	for _, f := range n.Flags {
		switch f.Rule {
		case "new-member":
			member = true
			if !strings.Contains(f.Message, "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp") {
				t.Fatalf("flag does not name the new member: %+v", f)
			}
		case "sensitive-realm":
			sensitive = true
		}
	}
	if !member || !sensitive {
		t.Fatalf("missing flags: %+v", n.Flags)
	}
}

// An inline image whose bytes changed (a chart redrawn with the same text) is
// not a page change; its bytes are dropped before diffing.
func TestInlineImageBytesAreNotAChange(t *testing.T) {
	before := Snapshot{Pages: map[string]string{
		"p:": "| ![T1](data:image/svg+xml;base64,QUFBQQ==) T1 | g1abc |\n",
	}}
	after := Snapshot{Pages: map[string]string{
		"p:": "| ![T1](data:image/svg+xml;base64,QkJCQg==) T1 | g1abc |\n",
	}}
	if n := Build("x", before, after, Outcome{Success: true}, DefaultRules(1)); len(n.Pages) != 0 {
		t.Fatalf("inline image bytes reported as a change: %s", n.Pages[0].Unified)
	}
}

// A preview that ran as a stand-in key labels that address in the note, so the
// reader knows whose balance moved, and says why the address is not theirs.
func TestStandInLabel(t *testing.T) {
	const you = "g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul"
	before := Snapshot{Balances: map[string]map[string]int64{you: {"ugnot": 1000}}}
	after := Snapshot{Balances: map[string]map[string]int64{you: {"ugnot": 458}}}
	n := Build("tip", before, after, Outcome{Success: true}, DefaultRules(1))
	n.Labels = map[string]string{you: "you (fs1)"}
	md := n.Markdown()
	for _, want := range []string{"you (fs1)", you, "Signed on the fork as a stand-in", "-542"} {
		if !strings.Contains(md, want) {
			t.Fatalf("missing %q:\n%s", want, md)
		}
	}
	// Without a label the note renders exactly as before.
	n.Labels = nil
	if strings.Contains(n.Markdown(), "stand-in") {
		t.Fatal("labelled a note with no labels")
	}
}
