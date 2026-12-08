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
	chain.renderErr["gno.land/r/new:"] = "package not found: gno.land/r/new"
	chain.renderErr["gno.land/r/gone:"] = "unknown package gno.land/r/gone"
	chain.renderErr["gno.land/r/x:"] = "no such package"
	chain.renderErr["gno.land/r/y:"] = "render function not declared"
	s, err := Snapshot(c, []string{"gno.land/r/live:", "gno.land/r/new:", "gno.land/r/gone:", "gno.land/r/x:", "gno.land/r/y:"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"gno.land/r/new:", "gno.land/r/gone:", "gno.land/r/x:", "gno.land/r/y:"} {
		if _, ok := s.Pages[key]; ok {
			t.Fatalf("missing realm %s recorded as a page", key)
		}
	}
	if s.Pages["gno.land/r/live:"] != "hello\n" {
		t.Fatalf("%q", s.Pages["gno.land/r/live:"])
	}
}

// S1: a real render failure is a harness error, never page text. Diffing
// "(render error: …)" against a real page would invent findings (the old bug
// reported a member-store timeout as "removes every member").
func TestSnapshotRenderErrorIsAnError(t *testing.T) {
	chain := newFakeChain(t)
	chain.setPage("gno.land/r/live:", "hello\n")
	chain.renderErr["gno.land/r/broken:"] = "boom while rendering"
	s, err := Snapshot(chain.rpc(), []string{"gno.land/r/live:", "gno.land/r/broken:"}, nil)
	if err == nil || !strings.Contains(err.Error(), "gno.land/r/broken") || !strings.Contains(err.Error(), "boom while rendering") {
		t.Fatalf("%v", err)
	}
	if _, ok := s.Pages["gno.land/r/broken:"]; ok {
		t.Fatal("an error string was recorded as page text")
	}
	if s.Pages["gno.land/r/live:"] != "hello\n" {
		t.Fatalf("pages read before the failure were lost: %+v", s.Pages)
	}
}

// S1: one retry absorbs a transient failure; the page read on the second
// attempt is the real text, not an error string.
func TestSnapshotRetriesTransientRenderError(t *testing.T) {
	chain := newFakeChain(t)
	chain.setPage("gno.land/r/flaky:", "fine\n")
	chain.renderErrOnce["gno.land/r/flaky:"] = "temporarily unavailable"
	s, err := Snapshot(chain.rpc(), []string{"gno.land/r/flaky:"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Pages["gno.land/r/flaky:"] != "fine\n" {
		t.Fatalf("%q", s.Pages["gno.land/r/flaky:"])
	}
	if chain.queries("gno.land/r/flaky:") != 2 {
		t.Fatalf("queried %d times, want 2", chain.queries("gno.land/r/flaky:"))
	}
}

// B1: the state no realm renders is read through the pseudo-pages: the chain
// params (the halt height), GovDAO's AllowedDAOs and the DAO implementation
// type.
func TestSnapshotPseudoPages(t *testing.T) {
	chain := newFakeChain(t)
	chain.params["node:p:halt_height"] = `"1651500"`
	chain.qeval["gno.land/r/gov/dao.AllowedDAOs()"] = `(slice[("gno.land/r/gov/dao/impl/v0" string)] []string)`
	chain.qeval["gno.land/r/gov/dao.dao"] = "(&(struct{} gno.land/r/gov/dao/impl/v0.GovDAO) *gno.land/r/gov/dao/impl/v0.GovDAO)"
	s, err := Snapshot(chain.rpc(), []string{touch.ParamsKey, touch.GovDAOAllowedKey, touch.GovDAOImplKey}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Pages[touch.ParamsKey]; !strings.Contains(got, `node:p:halt_height = "1651500"`) {
		t.Fatalf("params page %q", got)
	}
	if got := s.Pages[touch.GovDAOAllowedKey]; !strings.Contains(got, "gno.land/r/gov/dao/impl/v0") {
		t.Fatalf("allowed page %q", got)
	}
	if got := s.Pages[touch.GovDAOImplKey]; got != "gno.land/r/gov/dao/impl/v0.GovDAO\n" {
		t.Fatalf("impl page %q", got)
	}
}

// A pseudo-page failure fails the snapshot: an empty or error line would be
// diffed as a fake change.
func TestSnapshotPseudoPageErrorFails(t *testing.T) {
	chain := newFakeChain(t)
	chain.paramErr[touch.ParamKeys[0]] = "params key not found"
	_, err := Snapshot(chain.rpc(), []string{touch.ParamsKey}, nil)
	if err == nil || !strings.Contains(err.Error(), touch.ParamsKey) || !strings.Contains(err.Error(), "params key not found") {
		t.Fatalf("%v", err)
	}
	chain = newFakeChain(t)
	chain.qevalErr["gno.land/r/gov/dao.AllowedDAOs()"] = "allowed DAOs unavailable"
	if _, err := Snapshot(chain.rpc(), []string{touch.GovDAOAllowedKey}, nil); err == nil {
		t.Fatal("qeval failure must fail the snapshot")
	}
}

// A deploy is recorded from the packages that exist on the chain, so the note
// can say a package appeared.
func TestRecordPackages(t *testing.T) {
	chain := newFakeChain(t)
	chain.live["gno.land/r/x"] = true
	var s report.Snapshot
	RecordPackages(&s, chain.rpc(), []string{"gno.land/r/x", "gno.land/r/y"})
	if len(s.Packages) != 1 || s.Packages[0] != "gno.land/r/x" {
		t.Fatalf("%v", s.Packages)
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
		"render function not declared",
		// what the node's JSON-RPC actually returns for a package with no Render
		"gno.land/r/gnops/valopers/proposal:: vm.NoRenderDeclError{abciError:vm.abciError{}}",
	} {
		if !missingPage(errors.New(msg)) {
			t.Fatalf("%q must be missing", msg)
		}
	}
	for _, msg := range []string{"boom while rendering", "out of gas", "response size too large",
		// N3: a render that panics with "member not found" is a failure to
		// render, not the page disappearing.
		"member not found: T1"} {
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
