package report

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const testFork = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"

func sampleNote() *Note {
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
		}},
	}
}

func TestMsgCallArgs(t *testing.T) {
	n := sampleNote()
	args, err := n.MsgCallArgs(OnchainPost{Proposal: 10, Network: "gnoland-1", ForkDigest: testFork})
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 9 {
		t.Fatalf("got %d args, want 9: %q", len(args), args)
	}
	want := []string{
		"10",
		"Set validator Mithrandir to power 60", // trimmed, as the realm does
		"gnoland-1",
		"1910638",
		testFork,
		"succeeds",
		"high: Changes the validator set\ninfo: No balance moved",
		n.Markdown(),
		n.Digest(),
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("arg %d:\n got %q\nwant %q", i, args[i], want[i])
		}
	}
	if !strings.Contains(args[7], "power 60") {
		t.Fatal("body must carry the page diff")
	}

	call, err := n.PostMsgCall(OnchainPost{Proposal: 10, Network: "gnoland-1", ForkDigest: testFork})
	if err != nil {
		t.Fatal(err)
	}
	if call.PkgPath != NotesPkgPath || call.Func != NotesPublishFn || len(call.Args) != 9 {
		t.Fatalf("%+v", call)
	}
}

func TestMsgCallArgsFailingNote(t *testing.T) {
	n := sampleNote()
	n.Outcome = Outcome{Error: "cannot allocate gno.land/r/gov/dao.VoteRequest in realm", Touched: []string{"gno.land/r/gov/dao"}}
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
		{"body too big", func(n *Note, p *OnchainPost) {
			n.Pages = []PageChange{{Key: "gno.land/r/x:", Unified: strings.Repeat("a line\n", MaxNoteBody/3)}}
		}, "markdown"},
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
	want := []string{"int64", "string", "string", "int64", "string", "string", "string", "string", "string"}
	if len(types) != len(want) {
		t.Fatalf("Publish has %d args after cur, helper wants %d", len(types), len(want))
	}
	for i := range want {
		if types[i] != want[i] {
			t.Fatalf("arg %d is %s, helper wants %s", i, types[i], want[i])
		}
	}
}

// The Go constants, the realm module path and the realm's self link must move
// together, or a deployed note would render links to a package that is not
// this realm. Update all three when deploying under an address namespace.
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
}

func TestRealmLimitsMatchHelper(t *testing.T) {
	src, err := os.ReadFile("../../gno/r/notes/notes.gno")
	if err != nil {
		t.Fatal(err)
	}
	limits := map[string]int{
		"MaxTitle":    MaxNoteTitle,
		"MaxNetwork":  MaxNoteNetwork,
		"MaxBody":     MaxNoteBody,
		"MaxFlags":    MaxNoteFlags,
		"MaxFlagLen":  MaxNoteFlagLen,
		"MaxVersions": MaxNoteVersions,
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
