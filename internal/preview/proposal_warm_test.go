package preview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nice-bills/foresight/internal/fork"
	"github.com/nice-bills/foresight/internal/report"
)

// fakeWarm is a pre-started node that is never reached in this test: the
// fake gnokey below fails before any RPC call, which is enough to prove the
// node lifecycle was skipped.
type fakeWarm struct{ url, remote string }

func (f fakeWarm) URL() string    { return f.url }
func (f fakeWarm) Remote() string { return f.remote }

// With Warm set, Runner.Node may be nil: any Reset/Start would panic. The run
// must get as far as the transaction (which fails because there is no gnokey
// binary) and still produce the "cannot create the proposal" note.
func TestProposalWarmSkipsNodeLifecycle(t *testing.T) {
	dir := t.TempDir()
	body := filepath.Join(dir, "main.gno")
	if err := os.WriteFile(body, []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &Runner{
		Node:   nil, // must not be touched
		Warm:   fakeWarm{url: "http://127.0.0.1:26667", remote: "127.0.0.1:26667"},
		Keys:   fork.Keys{Bin: filepath.Join(dir, "no-such-gnokey"), Home: dir, ChainID: "gnoland-1", Remote: "127.0.0.1:26657"},
		Voters: []string{"fs1", "fs2", "fs3"},
		Rules:  report.DefaultRules(1_000_000_000),
	}
	n, tm, err := r.Proposal("warm", body)
	if err != nil {
		t.Fatal(err)
	}
	if !tm.Warm {
		t.Fatal("timings do not say warm")
	}
	if tm.Reset != 0 || tm.NodeUp != 0 {
		t.Fatalf("warm run recorded reset/start: %+v", tm)
	}
	// The proposal could not be created (no gnokey): that is the note, not an
	// error, and it proves the run reached the transaction stage.
	md := n.Markdown()
	if !strings.Contains(md, "fails") && !strings.Contains(md, "FAIL") {
		t.Fatalf("unexpected note:\n%s", md)
	}
	if !strings.Contains(tm.String(), "warm node") {
		t.Fatalf("timings string: %s", tm)
	}
}

func TestTimingsStringCold(t *testing.T) {
	tm := Timings{Reset: 0.1, NodeUp: 21.5, Setup: 3, Run: 4, Total: 29}
	s := tm.String()
	if !strings.Contains(s, "reset 0.1s") || !strings.Contains(s, "node up 21.5s") {
		t.Fatalf("%s", s)
	}
}
