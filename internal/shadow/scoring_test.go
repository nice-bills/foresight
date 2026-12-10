package shadow

import (
	"errors"
	"strings"
	"testing"

	"github.com/nice-bills/foresight/internal/report"
)

// fakeChain is mainnet as the scorer sees it: state keyed by height.
type fakeChain struct {
	pages    map[string]map[int64]pageResult
	balances map[string]map[int64]map[string]int64
	known    map[int64]bool
	probeErr error
}

type pageResult struct {
	text    string
	missing bool
	err     error
}

func (f *fakeChain) PageAt(key string, h int64) (string, bool, error) {
	byH, ok := f.pages[key]
	if !ok {
		return "", true, nil
	}
	r, ok := byH[h]
	if !ok {
		return "", true, nil
	}
	return r.text, r.missing, r.err
}

func (f *fakeChain) BalancesAt(addr string, h int64) (map[string]int64, error) {
	byH, ok := f.balances[addr]
	if !ok {
		return map[string]int64{}, nil
	}
	if m, ok := byH[h]; ok {
		return m, nil
	}
	return map[string]int64{}, nil
}

func (f *fakeChain) HasHistory(h int64) (bool, error) {
	if f.probeErr != nil {
		return false, f.probeErr
	}
	return f.known[h], nil
}

func history() map[int64]bool { return map[int64]bool{10: true, 11: true} }

func executed() *Execution {
	return &Execution{ID: 16, Height: 11, Hash: "TX", Success: true, Executed: true, Status: "ACCEPTED"}
}

func byHeight(before, after string) map[int64]pageResult {
	return map[int64]pageResult{10: {text: before}, 11: {text: after}}
}

func note(pages []report.PageChange, bal []report.BalanceChange, flags []report.Flag, ok bool, errText string) *report.Note {
	return &report.Note{
		Outcome: report.Outcome{Success: ok, Error: errText},
		Pages:   pages, Balances: bal, Flags: flags,
	}
}

func find(r *Record, kind, subject string) *Claim {
	for i := range r.Claims {
		if r.Claims[i].Kind == kind && strings.HasPrefix(r.Claims[i].Subject, subject) {
			return &r.Claims[i]
		}
	}
	return nil
}

// A note whose claims all match mainnet scores confirmed on every count,
// including the flags derived from those claims.
func TestScoreAllConfirmed(t *testing.T) {
	addr := "g1treasury0000000000000000000000000000"
	c := &fakeChain{
		pages: map[string]map[int64]pageResult{
			"chain:validators": {10: {text: "g1a power 1\n"}, 21: {text: "g1a power 2\n"}},
		},
		balances: map[string]map[int64]map[string]int64{
			addr: {10: {"ugnot": 1000}, 11: {"ugnot": 900}},
		},
		known: history(),
	}
	n := note(
		[]report.PageChange{{Key: "chain:validators", Kind: "changed"}},
		[]report.BalanceChange{{Address: addr, Denom: "ugnot", Before: 1000, After: 900, Delta: -100}},
		[]report.Flag{
			{Severity: report.High, Rule: "sensitive-realm", Message: "Changes the consensus validator set (chain:validators)"},
			{Severity: report.High, Rule: "large-outflow", Message: addr + " loses 0.0001 GNOT"},
		},
		true, "",
	)
	r := Score(n, Meta{Proposal: 16}, executed(), c)
	if r.Confirmed != 5 || r.Wrong != 0 || r.Unverifiable != 0 {
		t.Fatalf("claims: confirmed=%d wrong=%d unverifiable=%d\n%+v", r.Confirmed, r.Wrong, r.Unverifiable, r.Claims)
	}
	if r.Missed != 0 {
		t.Fatalf("misses: %+v", r.Misses)
	}
	if r.BeforeSource != "mainnet-history" || r.PreviewBaseRelation != "" {
		t.Fatalf("record: %+v", r)
	}
}

// A page the fork changed and mainnet did not is a wrong claim, and the flag
// built on it becomes a false alarm with the reason attached.
func TestScoreWrongPageAndFlag(t *testing.T) {
	c := &fakeChain{
		pages: map[string]map[int64]pageResult{
			"chain:params": byHeight("halt = 1\n", "halt = 1\n"),
		},
		known: history(),
	}
	n := note(
		[]report.PageChange{{Key: "chain:params", Kind: "changed"}},
		nil,
		[]report.Flag{{Severity: report.High, Rule: "param-set", Message: "Sets a chain parameter"}},
		true, "",
	)
	r := Score(n, Meta{Proposal: 16}, executed(), c)
	if c := find(r, "page", "chain:params"); c == nil || c.Verdict != Wrong {
		t.Fatalf("page claim: %+v", r.Claims)
	}
	if f := find(r, "flag", "param-set"); f == nil || f.Verdict != Wrong {
		t.Fatalf("flag: %+v", r.Claims)
	}
}

// A page mainnet really changed but the note never mentioned is a miss: the
// recall half of the scoreboard.
func TestScoreMissedPage(t *testing.T) {
	c := &fakeChain{
		pages: map[string]map[int64]pageResult{
			"chain:params": byHeight("halt = 1\n", "halt = 2\n"),
		},
		known: history(),
	}
	r := Score(note(nil, nil, nil, true, ""), Meta{Proposal: 16}, executed(), c)
	if r.Missed != 1 || r.Misses[0].Subject != "chain:params" {
		t.Fatalf("misses: %+v", r.Misses)
	}
}

// Without historical state the note is not called wrong: only the outcome can
// be judged, and the record says where the before picture would have come from.
func TestScoreNoHistory(t *testing.T) {
	c := &fakeChain{known: map[int64]bool{}}
	n := note(
		[]report.PageChange{{Key: "chain:validators", Kind: "changed"}},
		[]report.BalanceChange{{Address: "g1x", Denom: "ugnot", Delta: -5}},
		nil, true, "",
	)
	r := Score(n, Meta{Proposal: 16}, executed(), c)
	if r.Confirmed != 1 || r.Wrong != 0 || r.Unverifiable != 2 {
		t.Fatalf("%+v", r.Claims)
	}
	if r.BeforeSource != "none" {
		t.Fatalf("before source %q", r.BeforeSource)
	}
	if !strings.Contains(r.Claims[1].Detail, "no longer serves state at block 10") {
		t.Fatalf("detail: %q", r.Claims[1].Detail)
	}
	if r.Missed != 0 {
		t.Fatalf("no history must not invent misses: %+v", r.Misses)
	}
}

// Realm pages are not versioned on mainnet: the proposal page claim is
// unverifiable, but the fork id is still mapped to mainnet's id so the record
// names the right page.
func TestScoreRealmPageUnverifiable(t *testing.T) {
	c := &fakeChain{
		pages: map[string]map[int64]pageResult{
			"gno.land/r/gov/dao:16": byHeight("OPEN\n", "ACCEPTED\n"),
		},
		known: history(),
	}
	n := note([]report.PageChange{{Key: "gno.land/r/gov/dao:27", Kind: "changed"}}, nil, nil, true, "")
	r := Score(n, Meta{Proposal: 16}, executed(), c)
	cl := r.Claims[1]
	if cl.Subject != "gno.land/r/gov/dao:16" || cl.Verdict != Unverifiable ||
		!strings.Contains(cl.Detail, "vm/qrender") {
		t.Fatalf("claim: %+v", cl)
	}
}

// A balance row for a fork-local preview key says nothing about mainnet.
func TestScoreLabeledBalanceUnverifiable(t *testing.T) {
	c := &fakeChain{known: history()}
	n := note(nil, []report.BalanceChange{{Address: "g1local", Denom: "ugnot", Delta: -5}}, nil, true, "")
	n.Labels = map[string]string{"g1local": "preview key fs1"}
	r := Score(n, Meta{Proposal: 16}, executed(), c)
	if r.Claims[1].Verdict != Unverifiable || !strings.Contains(r.Claims[1].Detail, "fork-local") {
		t.Fatalf("claim: %+v", r.Claims[1])
	}
}

// A note that says the proposal cannot be created is wrong when mainnet has a
// page for it.
func TestScoreCreationFailure(t *testing.T) {
	c := &fakeChain{known: history()}
	n := note(nil, nil, nil, false, "creating the proposal fails: member not found")
	r := Score(n, Meta{Proposal: 16, Status: "ACCEPTED"}, nil, c)
	if r.Claims[0].Verdict != Wrong || r.Claims[0].Subject != "creation" {
		t.Fatalf("claim: %+v", r.Claims[0])
	}
}

// A predicted failure is confirmed when mainnet's execute transaction failed
// too, and wrong when mainnet executed the proposal.
func TestScoreOutcomeFailure(t *testing.T) {
	c := &fakeChain{known: history()}
	n := note(nil, nil, nil, false, "the proposal fails: boom")
	ok := Score(n, Meta{Proposal: 16}, executed(), c)
	if ok.Claims[0].Verdict != Wrong {
		t.Fatalf("executed: %+v", ok.Claims[0])
	}
	ex := executed()
	ex.Success, ex.Executed, ex.Failure = false, false, "out of gas"
	bad := Score(n, Meta{Proposal: 16}, ex, c)
	if bad.Claims[0].Verdict != Confirmed {
		t.Fatalf("failed: %+v", bad.Claims[0])
	}
}

// Package history is VM state too: unverifiable, with the reason.
func TestScorePackageUnverifiable(t *testing.T) {
	c := &fakeChain{known: history()}
	n := note(nil, nil, nil, true, "")
	n.NewPkgs = []string{"gno.land/r/x"}
	r := Score(n, Meta{Proposal: 16}, executed(), c)
	if r.Claims[1].Kind != "package" || r.Claims[1].Verdict != Unverifiable ||
		!strings.Contains(r.Claims[1].Detail, "qfile") {
		t.Fatalf("claim: %+v", r.Claims[1])
	}
}

// A history probe that errors makes claims unverifiable with the error, not
// silently wrong.
func TestScoreProbeError(t *testing.T) {
	c := &fakeChain{probeErr: errors.New("rpc down")}
	n := note([]report.PageChange{{Key: "chain:params", Kind: "changed"}}, nil, nil, true, "")
	r := Score(n, Meta{Proposal: 16}, executed(), c)
	if !strings.Contains(r.Claims[1].Detail, "rpc down") || r.Claims[1].Verdict != Unverifiable {
		t.Fatalf("claim: %+v", r.Claims[1])
	}
}

// The base relation is how the docs stay honest: a note made after the effect
// already happened is not the same experiment as one made before.
func TestBaseRelation(t *testing.T) {
	if got := baseRelation(100, 200); got != "before-execution" {
		t.Fatalf("%q", got)
	}
	if got := baseRelation(300, 200); got != "after-execution" {
		t.Fatalf("%q", got)
	}
	if got := baseRelation(0, 200); got != "" {
		t.Fatalf("%q", got)
	}
}

// A balance claim is judged from the execute transaction's own transfers, not
// from two block-level balances: another tx in the block (including the
// executor's fee) must not turn a correct claim wrong (S8).
func TestScoreBalanceFromExecuteTransfers(t *testing.T) {
	addr := "g1treasury0000000000000000000000000000"
	c := &fakeChain{
		// Deliberately noisy block-level deltas, as if another tx touched the
		// address in the same block.
		balances: map[string]map[int64]map[string]int64{
			addr: {10: {"ugnot": 1000}, 11: {"ugnot": 500}},
		},
		known: history(),
	}
	ex := executed()
	ex.Transfers = []Transfer{{From: addr, To: "g1other", Denom: "ugnot", Amount: 100}}
	ex.TransfersKnown = true
	n := note(nil, []report.BalanceChange{{Address: addr, Denom: "ugnot", Delta: -100}}, nil, true, "")
	r := Score(n, Meta{Proposal: 16}, ex, c)
	if got := find(r, "balance", addr); got == nil || got.Verdict != Confirmed {
		t.Fatalf("balance from transfers: %+v", r.Claims)
	}
	// The same claim against a different real movement is wrong, and the
	// detail names the transfer amount, not the block-level one.
	ex.Transfers = []Transfer{{From: "g1other", To: addr, Denom: "ugnot", Amount: 40}}
	r = Score(n, Meta{Proposal: 16}, ex, c)
	if got := find(r, "balance", addr); got == nil || got.Verdict != Wrong ||
		!strings.Contains(got.Detail, "40 ugnot") {
		t.Fatalf("wrong transfer: %+v", r.Claims)
	}
}

// The "fails" flag restates the outcome. Counting it as a second claim turned
// one wrong outcome into two wrong claims (S9).
func TestScoreDoesNotDoubleCountFailsFlag(t *testing.T) {
	c := &fakeChain{known: history()}
	n := note(nil, nil, []report.Flag{
		{Severity: report.High, Rule: "fails", Message: "The transaction fails: boom"},
	}, false, "the proposal fails: boom")
	r := Score(n, Meta{Proposal: 16}, executed(), c)
	if len(r.Claims) != 1 || r.Claims[0].Kind != "outcome" {
		t.Fatalf("claims: %+v", r.Claims)
	}
	if r.Wrong != 1 || r.Confirmed != 0 {
		t.Fatalf("counts: %+v", r)
	}
}
