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
	before := Snapshot{Height: 1910642, Pages: map[string]string{
		"gno.land/r/sys/validators/v0:": "## Valset at height 1910642\n\n- #0: g1abc (20)\n",
	}}
	after := Snapshot{Height: 1910645, Pages: map[string]string{
		"gno.land/r/sys/validators/v0:": "## Valset at height 1910645\n\n- #0: g1abc (20)\n",
	}}
	n := Build("no-op", before, after, Outcome{Success: true}, DefaultRules(1))
	if len(n.Pages) != 0 {
		t.Fatalf("height-only change reported as a page: %+v", n.Pages)
	}
}

// The same normalization must not hide a real change on the same page.
func TestHeightNormalizedRealChangeStillShows(t *testing.T) {
	before := Snapshot{Height: 1910642, Pages: map[string]string{
		"gno.land/r/sys/validators/v0:": "## Valset at height 1910642\n\n- #5: g1abc (60)\n",
	}}
	after := Snapshot{Height: 1910645, Pages: map[string]string{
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

// A proposal that removes a member must name the removed address, not only say
// "membership changed".
func TestMemberRemovalIsNamed(t *testing.T) {
	addr := "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"
	before := Snapshot{Pages: map[string]string{
		"gno.land/r/gov/dao/memberstore/v0:members": "## Members\n\n| Tier | Address |\n|---|---|\n| T1 | " + addr + " |\n| T1 | g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul |\n",
	}}
	after := Snapshot{Pages: map[string]string{
		"gno.land/r/gov/dao/memberstore/v0:members": "## Members\n\n| Tier | Address |\n|---|---|\n| T1 | g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul |\n",
	}}
	n := Build("Revoke a member", before, after, Outcome{Success: true}, DefaultRules(1))
	var removed, added bool
	for _, f := range n.Flags {
		switch f.Rule {
		case "member-removed":
			removed = true
			if !strings.Contains(f.Message, addr) {
				t.Fatalf("removal does not name the address: %+v", f)
			}
		case "new-member":
			added = true
		}
	}
	if !removed || added {
		t.Fatalf("flags: %+v", n.Flags)
	}
}

// Moving a member to another tier removes and re-adds the same address: that
// is not a new member.
func TestMemberRowMoveIsNotANewMember(t *testing.T) {
	addr := "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"
	before := Snapshot{Pages: map[string]string{
		"gno.land/r/gov/dao/memberstore/v0:members": "## Members\n\n| T1 | " + addr + " |\n",
	}}
	after := Snapshot{Pages: map[string]string{
		"gno.land/r/gov/dao/memberstore/v0:members": "## Members\n\n| T2 | " + addr + " |\n",
	}}
	n := Build("Promote a member", before, after, Outcome{Success: true}, DefaultRules(1))
	for _, f := range n.Flags {
		if f.Rule == "new-member" || f.Rule == "member-removed" {
			t.Fatalf("a tier change was reported as a membership add/remove: %+v", f)
		}
	}
}

// Editing a line that keeps the same address is not a new authority, even if
// the line contains "member" and an address.
func TestRewordedMemberLineIsNotNewAuthority(t *testing.T) {
	addr := "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"
	before := Snapshot{Pages: map[string]string{
		"gno.land/r/demo/docs:": "Member " + addr + " joined in 2024.\n",
	}}
	after := Snapshot{Pages: map[string]string{
		"gno.land/r/demo/docs:": "Member " + addr + " joined in the summer of 2024.\n",
	}}
	n := Build("Fix docs typo", before, after, Outcome{Success: true}, DefaultRules(1))
	for _, f := range n.Flags {
		if f.Rule == "new-authority" {
			t.Fatalf("reworded line flagged as new authority: %+v", f)
		}
	}
}

// The treasury page is part of every snapshot; a coin move must raise the
// sensitive-realm flag even when it is below the large-outflow threshold.
func TestTreasuryPageChangeIsSensitive(t *testing.T) {
	before := Snapshot{Pages: map[string]string{
		"gno.land/r/gov/dao/treasury/v0:": "### main Banker\n\n| Denom | Amount |\n|---|---|\n| ugnot | 5000 |\n",
	}}
	after := Snapshot{Pages: map[string]string{
		"gno.land/r/gov/dao/treasury/v0:": "### main Banker\n\n| Denom | Amount |\n|---|---|\n| ugnot | 4000 |\n",
	}}
	n := Build("Pay someone", before, after, Outcome{Success: true}, DefaultRules(1_000_000_000))
	var sensitive bool
	for _, f := range n.Flags {
		if f.Rule == "sensitive-realm" && strings.Contains(f.Message, "treasury") {
			sensitive = true
		}
	}
	if !sensitive {
		t.Fatalf("treasury change not flagged: %+v", n.Flags)
	}
}

// A non-positive threshold disables the outflow rule instead of flagging every
// gas payment.
func TestLargeOutflowDisabledAtZero(t *testing.T) {
	before := Snapshot{Balances: map[string]map[string]int64{"g1payer": {"ugnot": 100}}}
	after := Snapshot{Balances: map[string]map[string]int64{"g1payer": {"ugnot": 93}}}
	for _, limit := range []int64{0, -1} {
		n := Build("gas", before, after, Outcome{Success: true}, DefaultRules(limit))
		if len(n.Flags) != 0 {
			t.Fatalf("limit %d: %+v", limit, n.Flags)
		}
	}
}

func TestGnotFormatting(t *testing.T) {
	cases := map[int64]string{1_500_000: "1.500000", 7: "0.000007", -2_000_000: "-2.000000"}
	for in, want := range cases {
		if got := gnot(in); got != want {
			t.Fatalf("gnot(%d) = %q, want %q", in, got, want)
		}
	}
}

// A page cannot close the note's diff fence: the on-chain note is markdown and
// a realm controls its own page text.
func TestDiffFenceIsEscaped(t *testing.T) {
	before := Snapshot{Pages: map[string]string{"gno.land/r/evil:": "before\n"}}
	after := Snapshot{Pages: map[string]string{
		"gno.land/r/evil:": "```\n# injected heading\n```\n",
	}}
	n := Build("x", before, after, Outcome{Success: true}, DefaultRules(1))
	md := n.Markdown()
	if strings.Contains(md, "```\n# injected") {
		t.Fatalf("page text closed the diff fence:\n%s", md)
	}
	if !strings.Contains(md, "` ` `") {
		t.Fatalf("fence not escaped:\n%s", md)
	}
}

// One minified page line cannot make the note megabytes long.
func TestDiffLongLineClipped(t *testing.T) {
	long := strings.Repeat("a", 50_000)
	before := Snapshot{Pages: map[string]string{"gno.land/r/x:": "old\n"}}
	after := Snapshot{Pages: map[string]string{"gno.land/r/x:": long + "\n"}}
	n := Build("x", before, after, Outcome{Success: true}, DefaultRules(1))
	if len(n.Pages) != 1 {
		t.Fatal("page missing")
	}
	if len(n.Pages[0].Unified) > maxLineLen+100 {
		t.Fatalf("unified diff is %d bytes", len(n.Pages[0].Unified))
	}
	if !strings.Contains(n.Pages[0].Unified, "…") {
		t.Fatal("clipped line is not marked")
	}
}

// A page that differs only in CRLF line endings is not a change.
func TestCRLFOnlyIsNotAPage(t *testing.T) {
	before := Snapshot{Pages: map[string]string{"gno.land/r/x:": "a\r\nb\r\n"}}
	after := Snapshot{Pages: map[string]string{"gno.land/r/x:": "a\nb\n"}}
	if n := Build("x", before, after, Outcome{Success: true}, DefaultRules(1)); len(n.Pages) != 0 {
		t.Fatalf("CRLF-only change reported: %+v", n.Pages)
	}
	if d := DiffLines("a\r\nb\r\n", "a\nb"); d != nil {
		t.Fatalf("diff = %+v", d)
	}
}

// A preview that ran as a stand-in key labels that address in the note, so the
// reader knows whose balance moved, and says plainly that the address is an
// ordinary test account, not theirs (B5).
func TestStandInLabel(t *testing.T) {
	const you = "g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul"
	before := Snapshot{Balances: map[string]map[string]int64{you: {"ugnot": 1000}}}
	after := Snapshot{Balances: map[string]map[string]int64{you: {"ugnot": 458}}}
	n := Build("tip", before, after, Outcome{Success: true}, DefaultRules(1))
	n.Labels = map[string]string{you: "stand-in key fsuser"}
	n.StandIn = true
	n.StandInBalance = 1000
	md := n.Markdown()
	for _, want := range []string{"stand-in key fsuser", you, "Signed on the fork as a stand-in",
		"-542", "funded with 0.001 GNOT", "not the transaction's sender",
		"what the sender's account would see only if"} {
		if !strings.Contains(md, want) {
			t.Fatalf("missing %q:\n%s", want, md)
		}
	}
	// The old wording promised the reader their own account was previewed. It
	// must never come back.
	if strings.Contains(md, "what your account would see") {
		t.Fatalf("note still claims to preview the reader's account:\n%s", md)
	}

	// A proposal note labels its own voter keys without claiming they are the
	// reader's account, so it gets no stand-in paragraph.
	n.StandIn = false
	n.Labels = map[string]string{you: "preview key fs1 (voter, executes)"}
	md = n.Markdown()
	if strings.Contains(md, "stand-in") || strings.Contains(md, "your account") {
		t.Fatalf("proposal labels read as a stand-in:\n%s", md)
	}
	if !strings.Contains(md, "preview key fs1 (voter, executes)") {
		t.Fatalf("proposal label missing:\n%s", md)
	}

	// Without a label the note renders exactly as before.
	n.Labels = nil
	if strings.Contains(n.Markdown(), "stand-in") {
		t.Fatal("labelled a note with no labels")
	}
}

// A height that is state (an unlock, halt or vesting height) is not the height
// the page happened to render at, so a change to it must stay in the note.
func TestRealHeightChangeSurvives(t *testing.T) {
	before := Snapshot{Height: 1000, Pages: map[string]string{
		"gno.land/r/demo/lock:": "Unlock at height 2000000\n",
	}}
	after := Snapshot{Height: 1003, Pages: map[string]string{
		"gno.land/r/demo/lock:": "Unlock at height 9000000\n",
	}}
	n := Build("move the unlock", before, after, Outcome{Success: true}, DefaultRules(1))
	if len(n.Pages) != 1 {
		t.Fatalf("real height change dropped: %+v", n.Pages)
	}
	for _, want := range []string{"2000000", "9000000"} {
		if !strings.Contains(n.Pages[0].Unified, want) {
			t.Fatalf("diff lost %s:\n%s", want, n.Pages[0].Unified)
		}
	}
}

// Only a number at most a few blocks from the snapshot's own height is the
// render height. A snapshot with no height strips nothing, so a bug that
// forgets to set it cannot silently hide data.
func TestNormalizePageKeepsRealHeights(t *testing.T) {
	in := "Valset at height 1001\nUnlock at height 2000000\n"
	want := "Valset at height <height>\nUnlock at height 2000000\n"
	if got := normalizePage(in, 1000); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := normalizePage("Unlock at height 2000000\n", 0); got != "Unlock at height 2000000\n" {
		t.Fatalf("height 0 snapshot stripped data: %q", got)
	}
	// The valset line is render-height noise by construction: strip it even
	// when the snapshot ran many blocks past the height the page printed.
	if got := normalizePage("## Valset at height 1001\n", 1200); got != "## Valset at height <height>\n" {
		t.Fatalf("drifting render height leaked: %q", got)
	}
}

// B1: a change to the chain parameters page is a HIGH finding even when no
// realm page changed. This is the "halt the chain at block N" case.
func TestChainParamsChangeIsHigh(t *testing.T) {
	before := Snapshot{Height: 100, Pages: map[string]string{
		"chain:params": "node:p:halt_height = (unset)\n",
	}}
	after := Snapshot{Height: 103, Pages: map[string]string{
		"chain:params": "node:p:halt_height = \"2000000\"\n",
	}}
	n := Build("halt", before, after, Outcome{Success: true}, DefaultRules(1))
	f := flagFor(t, n, "sensitive-realm")
	if f.Severity != High || !strings.Contains(f.Message, "chain parameters") {
		t.Fatalf("flag %+v", f)
	}
}

// B1: GovDAO's AllowedDAOs list is not rendered by any realm. Granting a realm
// that authority is a HIGH finding, not a clean note.
func TestGovDAOAllowedDAOsChangeIsHigh(t *testing.T) {
	before := Snapshot{Height: 100, Pages: map[string]string{
		"govdao:allowed": "(slice[(\"gno.land/r/gov/dao/impl/v0\" string)] []string)\n",
	}}
	after := Snapshot{Height: 103, Pages: map[string]string{
		"govdao:allowed": "(slice[(\"gno.land/r/gov/dao/impl/v0\" string) (\"gno.land/r/evil/realm\" string)] []string)\n",
	}}
	n := Build("grant authority", before, after, Outcome{Success: true}, DefaultRules(1))
	f := flagFor(t, n, "sensitive-realm")
	if f.Severity != High || !strings.Contains(f.Message, "GovDAO") {
		t.Fatalf("flag %+v", f)
	}
}

// B1: the argument attributes are what make a halt event readable. The event
// rule must flag the height, and a cancel (height 0) must say so.
func TestAuthorityEventsFlagWithoutPageChange(t *testing.T) {
	cases := []struct {
		name string
		ev   Event
		rule string
		want string
	}{
		{"halt", Event{Type: "set_halt", Attrs: map[string]string{"height": "2000000", "min_version": "v1.9.0"}},
			"halt", "2000000"},
		{"halt needs version", Event{Type: "set_halt", Attrs: map[string]string{"height": "2000000", "min_version": "v1.9.0"}},
			"halt", "v1.9.0"},
		{"cancel halt", Event{Type: "set_halt", Attrs: map[string]string{"height": "0"}},
			"halt", "cancels"},
		{"param set", Event{Type: "set", PkgPath: "gno.land/r/sys/params", Attrs: map[string]string{"key": "vm:p:pkg_approvers"}},
			"param-set", "vm:p:pkg_approvers"},
		{"run submitters", Event{Type: "SetRunSubmitters"},
			"param-set", "run_submitters"},
		{"delegation", Event{Type: "ParamDelegateSet", Attrs: map[string]string{"key": "node:p:halt_height", "to": "gno.land/r/x"}},
			"param-delegated", "node:p:halt_height"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := Outcome{Success: true, Events: []Event{c.ev}}
			n := Build("opaque proposal", Snapshot{Height: 100}, Snapshot{Height: 103}, out, DefaultRules(1))
			f := flagFor(t, n, c.rule)
			if f.Severity != High || !strings.Contains(f.Message, c.want) {
				t.Fatalf("flag %+v, want %q in %q", f, c.want, f.Message)
			}
		})
	}
}

// S3: "frontier", "remember" and "co-owner" contain "tier", "member" and
// "owner", but they are not authority words. An ordinary token mint that names
// an owner is at most Medium, never HIGH.
func TestMemberWordSubstringsAreNotAuthority(t *testing.T) {
	const addr = "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"
	for _, word := range []string{"frontier", "remember", "co-owner"} {
		before := Snapshot{Height: 100, Pages: map[string]string{"gno.land/r/demo/nft:": "token 1\n"}}
		after := Snapshot{Height: 100, Pages: map[string]string{
			"gno.land/r/demo/nft:": "token 1\nthe " + word + " now names " + addr + "\n",
		}}
		n := Build("mint", before, after, Outcome{Success: true}, DefaultRules(1))
		for _, f := range n.Flags {
			if f.Rule == "new-authority" {
				t.Fatalf("%q matched as an authority word: %+v", word, f)
			}
		}
	}
}

func TestTokenOwnerLineIsInfoOnAnOrdinaryRealm(t *testing.T) {
	before := Snapshot{Height: 100, Pages: map[string]string{
		"gno.land/r/demo/nft:": "token 1 owner g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul\n",
	}}
	after := Snapshot{Height: 100, Pages: map[string]string{
		"gno.land/r/demo/nft:": "token 1 owner g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul\ntoken 2 owner g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp\n",
	}}
	n := Build("mint", before, after, Outcome{Success: true}, DefaultRules(1))
	f := flagFor(t, n, "new-authority")
	if f.Severity != Info {
		t.Fatalf("ordinary realm authority word is %s, want info: %+v", f.Severity, f)
	}
}

// N4: an event named "set" from any other realm is not a chain parameter.
func TestSetEventNeedsTheParamsRealm(t *testing.T) {
	foreign := Build("game", Snapshot{}, Snapshot{}, Outcome{Success: true, Events: []Event{
		{Type: "set", PkgPath: "gno.land/r/demo/game", Attrs: map[string]string{"key": "score"}},
	}}, DefaultRules(1))
	if hasRule(foreign, "param-set") {
		t.Fatalf("a foreign set event flagged as a chain parameter: %+v", foreign.Flags)
	}
	params := Build("halt", Snapshot{}, Snapshot{}, Outcome{Success: true, Events: []Event{
		{Type: "set", PkgPath: "gno.land/r/sys/params", Attrs: map[string]string{"key": "vm:p:storage_price"}},
	}}, DefaultRules(1))
	f := flagFor(t, params, "param-set")
	if f.Severity != High {
		t.Fatalf("params set not HIGH: %+v", f)
	}
}

func hasRule(n *Note, rule string) bool {
	for _, f := range n.Flags {
		if f.Rule == rule {
			return true
		}
	}
	return false
}

func TestAuthorityWordOnASensitivePageIsHigh(t *testing.T) {
	before := Snapshot{Height: 100, Pages: map[string]string{
		"gno.land/r/gov/dao/memberstore/v0:members": "| T1 | g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul |\n",
	}}
	after := Snapshot{Height: 100, Pages: map[string]string{
		"gno.land/r/gov/dao/memberstore/v0:members": "| T1 | g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul |\n| T1 admin | g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp |\n",
	}}
	n := Build("add admin", before, after, Outcome{Success: true}, DefaultRules(1))
	f := flagFor(t, n, "new-authority")
	if f.Severity != High {
		t.Fatalf("sensitive page authority word is %s, want high: %+v", f.Severity, f)
	}
}

// S4: two honest publishers differ in title, simulated height, gas, labels,
// touched realms and unrelated events. None of that is a claim about the
// transaction, so the digest must agree.
func TestDigestIgnoresRunLocalNoise(t *testing.T) {
	mk := func(height int64, title string, gas int64, events []Event) *Note {
		before := Snapshot{Height: height, Pages: map[string]string{
			"gno.land/r/sys/validators/v0:": "## Valset at height " + itoa(height) + "\n- #0: g1abc (20)\n",
		}}
		after := Snapshot{Height: height + 3, Pages: map[string]string{
			"gno.land/r/sys/validators/v0:": "## Valset at height " + itoa(height+3) + "\n- #0: g1abc (60)\n",
		}}
		return Build(title, before, after, Outcome{
			Success: true, GasUsed: gas, Events: events, Touched: []string{"gno.land/r/sys/validators/v0"},
		}, DefaultRules(1))
	}
	a := mk(100, "Set power (GovDAO #7 on fork)", 1234, []Event{{Type: "storage"}})
	b := mk(900, "power", 987654, []Event{{Type: "coin_spent", Attrs: map[string]string{"x": "y"}}})
	b.Labels = map[string]string{"g1standin": "you (fs1)"}
	if a.Digest() != b.Digest() {
		t.Fatalf("digest depends on run-local noise:\n%s\n%s", a.Digest(), b.Digest())
	}
}

// S2: the same proposal from two keybases must hash the same. Own-key
// addresses (in the balance rows, the flags, the params diff context and the
// error) become their role labels, and the fork-local proposal id in a page
// key is normalised.
func TestDigestIgnoresLocalKeyAddresses(t *testing.T) {
	mk := func(addr, proposalKey string) *Note {
		n := &Note{
			Title:   "Set run submitters (GovDAO #31 on fork)",
			Height:  1_910_655,
			Outcome: Outcome{Success: true},
			Labels:  map[string]string{addr: "preview key fs1 (voter, executes)"},
			Balances: []BalanceChange{
				{Address: addr, Denom: "ugnot", Before: 5_000_000, After: 3_999_900, Delta: -1_000},
			},
			Pages: []PageChange{{
				Key: proposalKey, Kind: "changed", Added: 1, Removed: 1,
				Unified: " vm:p:run_submitters = [\"" + addr + "\"]\n",
			}},
			Flags: []Flag{{High, "large-outflow", addr + " loses 1 GNOT"}},
			Fees:  map[string]int64{addr: 1_000_000},
		}
		return n
	}
	a := mk("g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul", "gno.land/r/gov/dao:31")
	b := mk("g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp", "gno.land/r/gov/dao:7")
	if a.Digest() != b.Digest() {
		t.Fatalf("digest depends on the local keybase:\n%s\n%s", a.Digest(), b.Digest())
	}
	// Normalising must not hide a real difference.
	b.Balances[0].Delta--
	if a.Digest() == b.Digest() {
		t.Fatal("a balance change kept the digest")
	}
	// An address without a label is chain state and stays in the hash.
	c := mk("g1mpkp5lm8lwpm0pym4388836d009zfe4maxlqsq", "gno.land/r/gov/dao:31")
	c.Labels = nil
	if a.Digest() == c.Digest() {
		t.Fatal("an unlabelled address was normalised away")
	}
}

// S4: every claim the note makes is covered, so a different result cannot keep
// the same digest.
func TestDigestCoversClaims(t *testing.T) {
	base := func() *Note {
		before := Snapshot{Height: 100,
			Pages:    map[string]string{"gno.land/r/gov/dao/treasury/v0:": "5000\n"},
			Balances: map[string]map[string]int64{"g1x": {"ugnot": 1000}}}
		after := Snapshot{Height: 103,
			Pages:    map[string]string{"gno.land/r/gov/dao/treasury/v0:": "4000\n"},
			Balances: map[string]map[string]int64{"g1x": {"ugnot": 900}}}
		return Build("pay", before, after, Outcome{Success: true}, DefaultRules(1))
	}
	d0 := base().Digest()
	mutations := map[string]func(*Note){
		"page text":  func(n *Note) { n.Pages[0].Unified += "\n+one more line\n" },
		"page count": func(n *Note) { n.Pages[0].Added++ },
		"flags":      func(n *Note) { n.Flags = append(n.Flags, Flag{High, "x", "y"}) },
		"balances":   func(n *Note) { n.Balances[0].After++ },
		"outcome":    func(n *Note) { n.Outcome.Success = false },
	}
	for name, mutate := range mutations {
		n := base()
		mutate(n)
		if got := n.Digest(); got == d0 {
			t.Fatalf("%s change kept the digest %s", name, got)
		}
	}
}

// S4: the error's stack trace is not a claim; its first line is.
func TestDigestUsesOnlyTheFirstErrorLine(t *testing.T) {
	mk := func(trace string) *Note {
		return Build("run", Snapshot{Height: 100}, Snapshot{Height: 103},
			Outcome{Error: "boom\n" + trace}, DefaultRules(1))
	}
	if mk("at frame one").Digest() != mk("at frame two").Digest() {
		t.Fatal("digest includes the stack trace")
	}
}

// Every note says its percentages and powers are the copy's values, so a
// local validator at power 1,000,000 is not read as mainnet fact.
func TestNoteSaysItIsAForkCopy(t *testing.T) {
	n := Build("x", Snapshot{Height: 100}, Snapshot{Height: 103}, Outcome{Success: true}, DefaultRules(1))
	if !strings.Contains(n.Markdown(), "Fork copy") {
		t.Fatalf("note does not say it ran on a copy:\n%s", n.Markdown())
	}
}

// A package that appeared between the snapshots is an Info flag naming it
// (the old nit: Packages was never filled, so this rule was dead).
func TestNewPackageFlag(t *testing.T) {
	n := Build("deploy", Snapshot{Height: 100},
		Snapshot{Height: 103, Packages: []string{"gno.land/r/x/y"}},
		Outcome{Success: true}, DefaultRules(1))
	f := flagFor(t, n, "new-package")
	if f.Severity != Info || !strings.Contains(f.Message, "gno.land/r/x/y") {
		t.Fatalf("flag %+v", f)
	}
}

func flagFor(t *testing.T, n *Note, rule string) Flag {
	t.Helper()
	for _, f := range n.Flags {
		if f.Rule == rule {
			return f
		}
	}
	t.Fatalf("no %q flag in %+v", rule, n.Flags)
	return Flag{}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// S6: the fee the fork charges the preview itself is replay cost, not the
// proposal's effect. A fee-only row disappears; a row that also moved coins
// keeps the real effect and names the excluded fee.
func TestExcludeFeeKeepsTheRealEffect(t *testing.T) {
	const (
		voter  = "g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul"
		member = "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"
	)
	before := Snapshot{Balances: map[string]map[string]int64{voter: {"ugnot": 5_000_000}, member: {"ugnot": 0}}}
	after := Snapshot{Balances: map[string]map[string]int64{
		voter:  {"ugnot": 3_999_900}, // paid 100, charged 1 GNOT fee
		member: {"ugnot": 100},
	}}
	n := Build("pay", before, after, Outcome{Success: true}, nil)
	n.ExcludeFee(voter, 1_000_000)
	for _, c := range n.Balances {
		if c.Address == voter && c.Delta != -100 {
			t.Fatalf("voter delta = %d, want -100 after the fee is removed", c.Delta)
		}
	}
	if got := n.Fees[voter]; got != 1_000_000 {
		t.Fatalf("fee = %d", got)
	}
	if md := n.Markdown(); !strings.Contains(md, "excludes the 1000000 ugnot fee") {
		t.Fatalf("fee line missing:\n%s", md)
	}

	// S8: a token row for the same address must not receive the ugnot fee.
	withToken := Build("pay", Snapshot{Balances: map[string]map[string]int64{
		voter: {"ugnot": 5_000_000, "gno.land/r/x:gold": 10},
	}}, Snapshot{Balances: map[string]map[string]int64{
		voter: {"ugnot": 4_000_000, "gno.land/r/x:gold": 20},
	}}, Outcome{Success: true}, nil)
	withToken.ExcludeFee(voter, 1_000_000)
	for _, c := range withToken.Balances {
		if c.Denom == "gno.land/r/x:gold" && (c.Delta != 10 || c.Before != 10 || c.After != 20) {
			t.Fatalf("token row got the ugnot fee: %+v", c)
		}
	}
	if len(withToken.Balances) != 1 || withToken.Balances[0].Denom != "gno.land/r/x:gold" {
		t.Fatalf("ugnot fee-only row kept: %+v", withToken.Balances)
	}

	// The column label has to say the fee was removed, because Before/After
	// are still the real balances.
	if md := n.Markdown(); !strings.Contains(md, "Change (fee excluded)") {
		t.Fatalf("change column not labelled:\n%s", md)
	}
	if md := n.Markdown(); !strings.Contains(md, "storage-deposit charge") {
		t.Fatalf("residual not named:\n%s", md)
	}

	// A fee and nothing else: the row goes, so the note does not report the
	// preview's own cost as a balance change.
	n = Build("noop", before, Snapshot{Balances: map[string]map[string]int64{
		voter: {"ugnot": 4_000_000}, member: {"ugnot": 0},
	}}, Outcome{Success: true}, nil)
	n.ExcludeFee(voter, 1_000_000)
	if len(n.Balances) != 0 {
		t.Fatalf("fee-only row kept: %+v", n.Balances)
	}
}

// S9: an implementation swap is HIGH by itself: no page text or allowlist
// change is needed for every pending proposal to be orphaned.
func TestRuleImplReplaced(t *testing.T) {
	n := &Note{Outcome: Outcome{Success: true, Events: []Event{{Type: ImplReplacedEvent}}}}
	fs := ruleImplReplaced(n)
	if len(fs) != 1 || fs[0].Severity != High || fs[0].Rule != "dao-impl-replaced" {
		t.Fatalf("%+v", fs)
	}
	if got := ruleImplReplaced(&Note{Outcome: Outcome{Success: true}}); got != nil {
		t.Fatalf("no event, got %+v", got)
	}
}

// A caveat is a known difference between the fork and mainnet. It must be
// printed before the red flags, so a fork value is not read as chain fact.
func TestCaveatRendering(t *testing.T) {
	n := &Note{Title: "x", Outcome: Outcome{Success: true}, Caveats: []string{"members are local keys"}}
	md := n.Markdown()
	if !strings.Contains(md, "## Fork artifacts") || !strings.Contains(md, "- members are local keys") {
		t.Fatalf("caveat missing:\n%s", md)
	}
	if strings.Index(md, "Fork artifacts") > strings.Index(md, "Fiscal note") {
		t.Fatalf("caveat printed after the note body:\n%s", md)
	}
}
