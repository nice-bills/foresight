package report

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const testFork = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"

func sampleNote() *Note {
	before := "# Validators\n- g1abc power 1\n"
	after := "# Validators\n- g1abc power 60\n"
	return &Note{
		Title:   " Set validator Mithrandir to power 60 ",
		Height:  1910638,
		Outcome: Outcome{Success: true, GasUsed: 1234},
		Flags: []Flag{
			{Severity: High, Rule: "sensitive-realm", Message: "Changes the validator set"},
			{Severity: Info, Rule: "no-op", Message: "No balance moved"},
		},
		Pages: []PageChange{{
			Key: "gno.land/r/sys/validators/v2:", Kind: "changed", Added: 1, Removed: 1,
			Unified: "- g1abc power 1\n+ g1abc power 60\n",
			Before:  before,
			After:   after,
		}},
	}
}

func TestMsgCallArgsV1Default(t *testing.T) {
	n := sampleNote()
	args, err := n.MsgCallArgs(OnchainPost{Proposal: 10, Network: "gnoland-1", ForkDigest: testFork})
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 10 {
		t.Fatalf("got %d args, want 10: %q", len(args), args)
	}
	wantPages := fmt.Sprintf("gno.land/r/sys/validators/v2:\n%d %d\n%s%s",
		len(n.Pages[0].Before), len(n.Pages[0].After), n.Pages[0].Before, n.Pages[0].After)
	want := []string{
		"10",
		"Set validator Mithrandir to power 60", // trimmed, as the realm does
		"gnoland-1",
		"1910638",
		testFork,
		"succeeds",
		"high: Changes the validator set\ninfo: No balance moved",
		n.SummaryMarkdown(),
		n.Digest(),
		wantPages,
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("arg %d:\n got %q\nwant %q", i, args[i], want[i])
		}
	}
	if strings.Contains(args[7], "```diff") {
		t.Fatal("v1 summary body must not duplicate off-chain diff blocks")
	}
	if !strings.Contains(args[9], "power 60") || !strings.Contains(args[9], "power 1") {
		t.Fatalf("pages payload must carry before and after text: %q", args[9])
	}

	call, err := n.PostMsgCall(OnchainPost{Proposal: 10, Network: "gnoland-1", ForkDigest: testFork})
	if err != nil {
		t.Fatal(err)
	}
	if call.PkgPath != NotesPkgPath || call.Func != NotesPublishFn || len(call.Args) != 10 {
		t.Fatalf("%+v", call)
	}
}

func TestMsgCallArgsV0Compatibility(t *testing.T) {
	n := sampleNote()
	// v0 does not need raw before/after pages; it sends n.Markdown() in 9 args.
	n.Pages[0].Before = ""
	n.Pages[0].After = ""

	call, err := n.PostMsgCall(OnchainPost{
		Proposal: 10, Network: "gnoland-1", ForkDigest: testFork, Realm: NotesPkgPathV0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if call.PkgPath != NotesPkgPathV0 || call.Func != NotesPublishFn || len(call.Args) != 9 {
		t.Fatalf("%+v", call)
	}
	if call.Args[7] != n.Markdown() {
		t.Fatalf("v0 body must be full Markdown")
	}
	if !strings.Contains(call.Args[7], "power 60") {
		t.Fatal("v0 body must carry the off-chain page diff")
	}
}

func TestMsgCallArgsFailingNote(t *testing.T) {
	n := sampleNote()
	n.Outcome = Outcome{Error: "cannot allocate gno.land/r/gov/dao.VoteRequest in realm", Touched: []string{"gno.land/r/gov/dao"}}
	n.Pages = nil
	args, err := n.MsgCallArgs(OnchainPost{Proposal: 3, Network: "onyx-1", ForkDigest: testFork})
	if err != nil {
		t.Fatal(err)
	}
	if args[5] != "fails" {
		t.Fatalf("verdict %q", args[5])
	}
	if !strings.Contains(args[7], "FAILS") {
		t.Fatal("body must say FAILS")
	}
	if args[9] != "" {
		t.Fatalf("expected empty pages for failing note, got %q", args[9])
	}
}

func TestEncodePagesCompactsLargePage(t *testing.T) {
	var bBefore, bAfter strings.Builder
	for i := 0; i < 600; i++ {
		if i == 300 {
			fmt.Fprintf(&bBefore, "- #%d: g1moul (60)\n", i)
			fmt.Fprintf(&bAfter, "- #%d: g1moul (1)\n", i)
		} else {
			fmt.Fprintf(&bBefore, "- #%d: g1val%04d (20)\n", i, i)
			fmt.Fprintf(&bAfter, "- #%d: g1val%04d (20)\n", i, i)
		}
	}
	enc, err := EncodePages([]PageChange{{
		Key:    "gno.land/r/sys/validators/v0:",
		Kind:   "changed",
		Before: bBefore.String(),
		After:  bAfter.String(),
	}})
	if err != nil {
		t.Fatalf("large page compaction failed: %v", err)
	}
	if len(enc) > MaxNotePagesBytes {
		t.Fatalf("compacted payload too large: %d", len(enc))
	}
	if !strings.Contains(enc, "g1moul (60)") || !strings.Contains(enc, "g1moul (1)") {
		t.Fatalf("compacted payload lost the changed line: %q", enc)
	}
	if !strings.Contains(enc, "...") {
		t.Fatalf("expected elision marker in compacted payload: %q", enc)
	}
}

func TestBuildPopulatesBeforeAfter(t *testing.T) {
	before := Snapshot{Height: 100, Pages: map[string]string{
		"gno.land/r/sys/validators/v0:": "## Valset at height 100\n- #5: g1moul (60)\n",
	}}
	after := Snapshot{Height: 103, Pages: map[string]string{
		"gno.land/r/sys/validators/v0:": "## Valset at height 103\n- #5: g1moul (1)\n",
	}}
	n := Build("set power", before, after, Outcome{Success: true}, DefaultRules(1))
	if len(n.Pages) != 1 {
		t.Fatalf("pages = %d", len(n.Pages))
	}
	p := n.Pages[0]
	if !strings.Contains(p.Before, "g1moul (60)") || !strings.Contains(p.After, "g1moul (1)") {
		t.Fatalf("missing before/after: %+v", p)
	}
	if strings.Contains(p.Before, "100") || strings.Contains(p.After, "103") {
		t.Fatalf("before/after leaked raw render heights: %+v", p)
	}
}

func TestMsgCallArgsRejects(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Note, *OnchainPost)
		want   string
	}{
		{"proposal 0", func(n *Note, p *OnchainPost) { p.Proposal = 0 }, "proposal"},
		{"empty title", func(n *Note, p *OnchainPost) { n.Title = " " }, "title"},
		{"long title", func(n *Note, p *OnchainPost) { n.Title = strings.Repeat("t", MaxNoteTitle+1) }, "title"},
		{"newline title", func(n *Note, p *OnchainPost) { n.Title = "a\nb" }, "title"},
		{"empty network", func(n *Note, p *OnchainPost) { p.Network = "" }, "network"},
		{"space network", func(n *Note, p *OnchainPost) { p.Network = "gnoland 1" }, "network"},
		{"long network", func(n *Note, p *OnchainPost) { p.Network = strings.Repeat("n", MaxNoteNetwork+1) }, "network"},
		{"uppercase network", func(n *Note, p *OnchainPost) { p.Network = "GNOLAND-1" }, "network"},
		{"zero height", func(n *Note, p *OnchainPost) { n.Height = 0 }, "height"},
		{"short fork digest", func(n *Note, p *OnchainPost) { p.ForkDigest = "abc" }, "fork digest"},
		{"uppercase fork digest", func(n *Note, p *OnchainPost) { p.ForkDigest = strings.ToUpper(testFork) }, "fork digest"},
		{"too many flags", func(n *Note, p *OnchainPost) {
			n.Flags = nil
			for i := 0; i <= MaxNoteFlags; i++ {
				n.Flags = append(n.Flags, Flag{Severity: Info, Message: "flag"})
			}
		}, "flags"},
		{"long flag", func(n *Note, p *OnchainPost) {
			n.Flags = []Flag{{Severity: Info, Message: strings.Repeat("f", MaxNoteFlagLen)}}
		}, "flag"},
		{"v0 body too big", func(n *Note, p *OnchainPost) {
			p.Realm = NotesPkgPathV0
			n.Pages = []PageChange{{Key: "gno.land/r/x:", Unified: strings.Repeat("a line\n", MaxNoteBody/3)}}
		}, "markdown"},
		{"v1 missing before/after", func(n *Note, p *OnchainPost) {
			n.Pages = []PageChange{{Key: "gno.land/r/x:", Unified: "- a\n+ b\n"}}
		}, "before/after"},
		{"v1 too many pages", func(n *Note, p *OnchainPost) {
			n.Pages = nil
			for i := 0; i <= MaxNotePages; i++ {
				n.Pages = append(n.Pages, PageChange{Key: fmt.Sprintf("p/%d", i), Before: "a", After: "b"})
			}
		}, "pages"},
		{"v1 duplicate page key", func(n *Note, p *OnchainPost) {
			n.Pages = []PageChange{
				{Key: "p:", Before: "a", After: "b"},
				{Key: "p:", Before: "c", After: "d"},
			}
		}, "duplicate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := sampleNote()
			p := OnchainPost{Proposal: 10, Network: "gnoland-1", ForkDigest: testFork}
			tc.mutate(n, &p)
			_, err := n.MsgCallArgs(p)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}

	var nilNote *Note
	if _, err := nilNote.MsgCallArgs(OnchainPost{Proposal: 1, ForkDigest: testFork}); err == nil {
		t.Fatal("nil note must be rejected")
	}
}

// One flag per line, and a message with a newline cannot smuggle a second
// flag past the count check.
func TestFlagOneLine(t *testing.T) {
	n := sampleNote()
	n.Flags = []Flag{{Severity: Medium, Message: "first\nsecond"}}
	args, err := n.MsgCallArgs(OnchainPost{Proposal: 1, Network: "gnoland-1", ForkDigest: testFork})
	if err != nil {
		t.Fatal(err)
	}
	if args[6] != "medium: first second" {
		t.Fatalf("flags %q", args[6])
	}
}

func TestArgsMatchRealmSignature(t *testing.T) {
	// Publish's parameters after cur must match the helper's argument order and
	// types. A signature change on chain without this helper is exactly the bug
	// this test exists to catch.
	src, err := os.ReadFile("../../gno/r/notes/notes.gno")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`func Publish\(cur realm,\s*(.+?)\)\s*\(`)
	m := re.FindStringSubmatch(string(src))
	if m == nil {
		t.Fatal("cannot find Publish signature")
	}
	var types []string
	pending := 0
	for _, part := range strings.Split(m[1], ",") {
		f := strings.Fields(strings.TrimSpace(part))
		switch len(f) {
		case 1:
			pending++
		case 2:
			for i := 0; i <= pending; i++ {
				types = append(types, f[1])
			}
			pending = 0
		default:
			t.Fatalf("cannot parse parameter %q", part)
		}
	}
	want := []string{"int64", "string", "string", "int64", "string", "string", "string", "string", "string", "string"}
	if len(types) != len(want) {
		t.Fatalf("Publish has %d args after cur, helper wants %d", len(types), len(want))
	}
	for i := range want {
		if types[i] != want[i] {
			t.Fatalf("arg %d is %s, helper wants %s", i, types[i], want[i])
		}
	}
}

// The Go constants, the realm module path, the realm's self link and the
// pagediff import must move together, or a deployed note would render links
// to a package that is not this realm.
func TestNotesRealmPathMatchesModule(t *testing.T) {
	mod, err := os.ReadFile("../../gno/r/notes/gnomod.toml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mod), `module = "`+NotesPkgPath+`"`) {
		t.Fatalf("gnomod.toml module does not match NotesPkgPath %q:\n%s", NotesPkgPath, mod)
	}
	render, err := os.ReadFile("../../gno/r/notes/render.gno")
	if err != nil {
		t.Fatal(err)
	}
	self := `const self = "` + strings.TrimPrefix(NotesPkgPath, "gno.land") + `"`
	if !strings.Contains(string(render), self) {
		t.Fatalf("render.gno must contain %s", self)
	}
	if !strings.Contains(string(render), `"`+PagediffPkgPath+`"`) {
		t.Fatalf("render.gno must import %q", PagediffPkgPath)
	}
}

func TestRealmLimitsMatchHelper(t *testing.T) {
	src, err := os.ReadFile("../../gno/r/notes/notes.gno")
	if err != nil {
		t.Fatal(err)
	}
	limits := map[string]int{
		"MaxTitle":      MaxNoteTitle,
		"MaxNetwork":    MaxNoteNetwork,
		"MaxBody":       MaxNoteBody,
		"MaxFlags":      MaxNoteFlags,
		"MaxFlagLen":    MaxNoteFlagLen,
		"MaxVersions":   MaxNoteVersions,
		"MaxPages":      MaxNotePages,
		"MaxPageKey":    MaxNotePageKey,
		"MaxPageText":   MaxNotePageText,
		"MaxPageLines":  MaxNotePageLines,
		"MaxPagesBytes": MaxNotePagesBytes,
	}
	for name, want := range limits {
		re := regexp.MustCompile(`\b` + name + `\s*=\s*(\d+)`)
		m := re.FindStringSubmatch(string(src))
		if m == nil {
			t.Fatalf("realm does not define %s", name)
		}
		if m[1] != strconv.Itoa(want) {
			t.Fatalf("realm %s = %s, helper says %d", name, m[1], want)
		}
	}
}
