package preview

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/touch"
)

// A page whose realm does not exist yet is absent from the snapshot, so a
// later deploy shows up as "appeared" and not as a render error.
func TestSnapshotMissingPages(t *testing.T) {
	chain := newFakeChain(t)
	chain.setPage("gno.land/r/live:", "hello\n")
	c := chain.rpc()
	chain.renderErr["gno.land/r/broken:"] = "boom while rendering"
	chain.renderErr["gno.land/r/new:"] = "package not found: gno.land/r/new"
	chain.renderErr["gno.land/r/gone:"] = "unknown package gno.land/r/gone"
	chain.renderErr["gno.land/r/x:"] = "no such package"
	s, err := Snapshot(c, []string{"gno.land/r/live:", "gno.land/r/new:", "gno.land/r/gone:", "gno.land/r/x:", "gno.land/r/broken:"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Pages["gno.land/r/new:"]; ok {
		t.Fatal("missing realm recorded as a page")
	}
	if _, ok := s.Pages["gno.land/r/gone:"]; ok {
		t.Fatal("unknown package recorded as a page")
	}
	if _, ok := s.Pages["gno.land/r/x:"]; ok {
		t.Fatal("no such package recorded as a page")
	}
	if got := s.Pages["gno.land/r/broken:"]; !strings.Contains(got, "render error") {
		t.Fatalf("real render error must be shown, got %q", got)
	}
	if s.Pages["gno.land/r/live:"] != "hello\n" {
		t.Fatalf("%q", s.Pages["gno.land/r/live:"])
	}
}

// A page that appears between snapshots is "appeared".
func TestSnapshotAppearedPageDiff(t *testing.T) {
	chain := newFakeChain(t)
	c := chain.rpc()
	before, err := Snapshot(c, []string{"gno.land/r/new:"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	chain.setPage("gno.land/r/new:", "# New realm\n")
	after, err := Snapshot(c, []string{"gno.land/r/new:"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := report.Build("deploy", before, after, report.Outcome{Success: true}, report.DefaultRules(1))
	if len(n.Pages) != 1 || n.Pages[0].Kind != "appeared" {
		t.Fatalf("%+v", n.Pages)
	}
}

// A validators query failure is a harness error, not an empty validator set:
// diffing an error string against a real set would invent a HIGH change.
func TestSnapshotValidatorsError(t *testing.T) {
	chain := newFakeChain(t)
	chain.validatorsE = true
	_, err := Snapshot(chain.rpc(), []string{ValidatorsKey}, nil)
	if err == nil || !strings.Contains(err.Error(), "validators unavailable") {
		t.Fatalf("%v", err)
	}
}

func TestSnapshotBalanceError(t *testing.T) {
	chain := newFakeChain(t)
	chain.balanceErr["g1bad"] = "invalid query address g1bad"
	_, err := Snapshot(chain.rpc(), nil, []string{"g1bad"})
	if err == nil || !strings.Contains(err.Error(), "balance g1bad") {
		t.Fatalf("%v", err)
	}
}

func TestSnapshotHeightError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"error":{"message":"node down"}}`)
	}))
	defer srv.Close()
	if _, err := Snapshot(rpc.New(srv.URL), nil, nil); err == nil {
		t.Fatal("height failure must fail the snapshot")
	}
}

func TestMissingPagePredicate(t *testing.T) {
	for _, msg := range []string{
		"package not found: gno.land/r/x",
		"account g1x does not exist",
		"unknown package gno.land/r/x",
		"unknown import path gno.land/r/x",
		"no such package",
	} {
		if !missingPage(errors.New(msg)) {
			t.Fatalf("%q must be missing", msg)
		}
	}
	for _, msg := range []string{"boom while rendering", "out of gas", "response size too large"} {
		if missingPage(errors.New(msg)) {
			t.Fatalf("%q must be a real error", msg)
		}
	}
}

type errExec struct{}

func (errExec) Execute([]touch.Msg) (report.Outcome, error) {
	return report.Outcome{}, errors.New("boom")
}

// The generic preview wraps execute and snapshot errors with the phase.
func TestPreviewRunWrapsErrors(t *testing.T) {
	chain := newFakeChain(t)
	p := &Preview{Node: chain.rpc(), Exec: errExec{}}
	if _, err := p.Run("x", []touch.Msg{{Type: "call", PkgPath: "gno.land/r/x"}}); err == nil || !strings.Contains(err.Error(), "execute: boom") {
		t.Fatalf("%v", err)
	}
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	dead.Close()
	p = &Preview{Node: rpc.New(dead.URL), Exec: errExec{}}
	if _, err := p.Run("x", []touch.Msg{}); err == nil || !strings.Contains(err.Error(), "before:") {
		t.Fatalf("%v", err)
	}
}

func TestSnapshotBalancesRecorded(t *testing.T) {
	chain := newFakeChain(t)
	chain.balances["g1x"] = "12ugnot"
	s, err := Snapshot(chain.rpc(), nil, []string{"g1x"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Balances["g1x"]["ugnot"] != 12 {
		t.Fatalf("%+v", s.Balances)
	}
}
