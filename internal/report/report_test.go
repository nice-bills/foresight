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
