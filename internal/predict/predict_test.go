package predict

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nice-bills/foresight/internal/backtest"
)

func TestLoadCorpus(t *testing.T) {
	entries, err := Load("testdata/mini/failed.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 {
		t.Fatalf("got %d entries", len(entries))
	}
	if entries[0].ID() != "aaaa" || entries[0].Height != 2 || entries[0].Index != 0 {
		t.Fatalf("entry 0 = %+v", entries[0])
	}
	if got := entries[2].Types(); len(got) != 1 || got[0] != "MsgRun" {
		t.Fatalf("types = %v", got)
	}

	gov, err := Load("testdata/mini/govdao.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if len(gov) != 1 || gov[0].ID() != "eeee" || gov[0].File == "" {
		t.Fatalf("govdao = %+v", gov)
	}
}

func TestLocatorHeightIndex(t *testing.T) {
	loc, err := NewLocator("testdata/mini/export", "testdata/mini/heights.jsonl", map[int64]bool{2: true, 3: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		height int64
		index  int
		tag    string
	}{
		{2, 0, "aaaa"},
		{2, 1, "bbbb"},
		{3, 0, "cccc"},
		{3, 1, "dddd"},
	} {
		line, err := loc.Tx(Entry{Height: tc.height, Index: tc.index})
		if err != nil {
			t.Fatalf("height %d index %d: %v", tc.height, tc.index, err)
		}
		body, types, err := TxBody(line)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Tag string `json:"tag"`
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		if got.Tag != tc.tag {
			t.Errorf("height %d index %d got %q, want %q", tc.height, tc.index, got.Tag, tc.tag)
		}
		if len(types) != 1 {
			t.Errorf("types = %v", types)
		}
	}
	if _, err := loc.Tx(Entry{Height: 2, Index: 9}); err == nil {
		t.Fatal("expected an error for a missing index")
	}
}

func TestLocatorFileLine(t *testing.T) {
	loc, err := NewLocator("testdata/mini/export", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	line, err := loc.Tx(Entry{File: "mainnet.gno.land/backup_0000001-0100000.jsonl", Line: 2})
	if err != nil {
		t.Fatal(err)
	}
	body, _, err := TxBody(line)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"tag":"aaaa"`) {
		t.Fatalf("wrong body: %s", body)
	}
}

func TestLocatorDetectsOutOfSyncHeights(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "mainnet.gno.land"), 0o755)
	os.WriteFile(filepath.Join(dir, "mainnet.gno.land", "backup_0000001-0100000.jsonl"),
		[]byte("{\"tx\":{\"msg\":[{\"@type\":\"/bank.MsgSend\"}]}}\n"), 0o644)
	heights := filepath.Join(dir, "heights.jsonl")
	os.WriteFile(heights, []byte("[100001, 1, 1, 1]\n"), 0o644)
	_, err := NewLocator(dir, heights, map[int64]bool{100001: true})
	if err == nil || !strings.Contains(err.Error(), "out of sync") {
		t.Fatalf("err = %v", err)
	}
}

// fakeSim answers from a map keyed by the tx body's "tag" field.
type fakeSim struct {
	mu       sync.Mutex
	calls    []string
	verdicts map[string]Verdict
	block    bool
	err      error
}

func (f *fakeSim) Simulate(ctx context.Context, body []byte) (Verdict, error) {
	var doc struct {
		Tag string `json:"tag"`
	}
	_ = json.Unmarshal(body, &doc)
	f.mu.Lock()
	f.calls = append(f.calls, doc.Tag)
	f.mu.Unlock()
	if f.err != nil {
		return Verdict{}, f.err
	}
	if f.block {
		<-ctx.Done()
		return Verdict{Detail: "blocked"}, nil
	}
	return f.verdicts[doc.Tag], nil
}

func (f *fakeSim) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func openTestSink(t *testing.T, out string, restart bool) *Sink {
	t.Helper()
	s, err := OpenSink(out, out+".skipped.jsonl", restart)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestRunPredictsSkipsAndResumes(t *testing.T) {
	entries, err := Load("testdata/mini/failed.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	loc, err := NewLocator("testdata/mini/export", "testdata/mini/heights.jsonl", map[int64]bool{2: true, 3: true})
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "preds.jsonl")
	sink := openTestSink(t, out, true)
	sim := &fakeSim{verdicts: map[string]Verdict{
		"aaaa": {OK: true, GasUsed: 90, GasWanted: 200},
		"bbbb": {OK: false, Error: "out of gas error", GasUsed: 120, GasWanted: 200},
	}}
	r := &Runner{Loc: loc, Sim: sim, Sink: sink, Timeout: time.Second, ForkHeight: 99}
	sum, err := r.Run(context.Background(), entries)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Predicted != 2 || sum.Skipped != 2 || sum.Total != 4 {
		t.Fatalf("summary = %+v", sum)
	}
	if sum.ByReason[ReasonCode] != 1 || sum.ByReason[ReasonSession] != 1 {
		t.Fatalf("reasons = %v", sum.ByReason)
	}
	if got := sim.called(); len(got) != 2 {
		t.Fatalf("simulator called for %v; code-bearing and session txs must not be simulated", got)
	}

	preds, err := backtest.ReadJSONL(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(preds) != 2 {
		t.Fatalf("got %d predictions", len(preds))
	}
	byHash := map[string]backtest.Result{}
	for _, p := range preds {
		byHash[p.Hash] = p
	}
	if !byHash["aaaa"].Success {
		t.Errorf("aaaa should pass: %+v", byHash["aaaa"])
	}
	if byHash["bbbb"].Success || backtest.Class(byHash["bbbb"].Error) != "out-of-gas" {
		t.Errorf("bbbb should fail with out-of-gas: %+v", byHash["bbbb"])
	}

	skips, err := LoadSkips(out + ".skipped.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if len(skips) != 2 {
		t.Fatalf("got %d skips", len(skips))
	}

	// Resume: everything is decided, so the second run must not simulate.
	sink2 := openTestSink(t, out, false)
	sim2 := &fakeSim{}
	r2 := &Runner{Loc: loc, Sim: sim2, Sink: sink2, Timeout: time.Second}
	sum2, err := r2.Run(context.Background(), entries)
	if err != nil {
		t.Fatal(err)
	}
	if len(sim2.called()) != 0 {
		t.Fatalf("resume simulated %v", sim2.called())
	}
	if sum2.Predicted != 0 || sum2.Skipped != 0 {
		t.Fatalf("resume summary = %+v", sum2)
	}
}

func TestRunSkipsPreExecutionAndSignature(t *testing.T) {
	entries, err := Load("testdata/mini/failed.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	entries = entries[:2]
	loc, err := NewLocator("testdata/mini/export", "testdata/mini/heights.jsonl", map[int64]bool{2: true})
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "preds.jsonl")
	sink := openTestSink(t, out, true)
	sim := &fakeSim{verdicts: map[string]Verdict{
		"aaaa": {OK: false, Error: "insufficient coins error", GasUsed: 0, GasWanted: 0},
		"bbbb": {Skip: ReasonSignature, Error: "unauthorized error"},
	}}
	r := &Runner{Loc: loc, Sim: sim, Sink: sink, Timeout: time.Second}
	sum, err := r.Run(context.Background(), entries)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Predicted != 0 {
		t.Fatalf("a 0-gas rejection and a signature rejection must not be predictions: %+v", sum)
	}
	if sum.ByReason[ReasonPreExec] != 1 || sum.ByReason[ReasonSignature] != 1 {
		t.Fatalf("reasons = %v", sum.ByReason)
	}
}

func TestRunTimeout(t *testing.T) {
	entries, err := Load("testdata/mini/failed.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	entries = entries[:1]
	loc, err := NewLocator("testdata/mini/export", "testdata/mini/heights.jsonl", map[int64]bool{2: true})
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "preds.jsonl")
	sink := openTestSink(t, out, true)
	r := &Runner{Loc: loc, Sim: &fakeSim{block: true}, Sink: sink, Timeout: 10 * time.Millisecond}
	sum, err := r.Run(context.Background(), entries)
	if err != nil {
		t.Fatal(err)
	}
	if sum.ByReason[ReasonTimeout] != 1 {
		t.Fatalf("reasons = %v", sum.ByReason)
	}
}

func TestPreflight(t *testing.T) {
	for _, tc := range []struct {
		types []string
		want  string
	}{
		{[]string{"MsgCall"}, ""},
		{[]string{"BankMsgSend"}, ""},
		{[]string{"/vm.m_call"}, ""},
		{[]string{"MsgRun"}, ReasonCode},
		{[]string{"/vm.m_run"}, ReasonCode},
		{[]string{"MsgAddPackage"}, ReasonCode},
		{[]string{"/vm.m_addpkg"}, ReasonCode},
		{[]string{"/vm.m_enable_pkg"}, ReasonCode},
		{[]string{"MsgCreateSession"}, ReasonSession},
		{[]string{"/auth.m_create_session"}, ReasonSession},
	} {
		if got := preflightSkip(tc.types); got != tc.want {
			t.Errorf("preflightSkip(%v) = %q, want %q", tc.types, got, tc.want)
		}
	}
}

func TestSinkTruncatesPartialLine(t *testing.T) {
	out := filepath.Join(t.TempDir(), "preds.jsonl")
	if err := os.WriteFile(out, []byte("{\"hash\":\"a\",\"success\":true}\n{\"hash\":\"b\",\"suc"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := OpenSink(out, "", false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.WriteResult(Result{Hash: "b", Success: false}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	preds, err := backtest.Decode(strings.NewReader(string(data)))
	if err != nil {
		t.Fatalf("output is not valid JSONL: %v\n%s", err, data)
	}
	if len(preds) != 2 || preds[0].Hash != "a" || preds[1].Hash != "b" {
		t.Fatalf("preds = %+v", preds)
	}
}

func TestSkipsByClass(t *testing.T) {
	truth := []backtest.Result{
		{Hash: "a", Success: false, Error: "vesting locked coins error"},
		{Hash: "b", Success: false, Error: "out of gas error"},
		{Hash: "c", Success: true},
	}
	skips := []Skip{
		{Hash: "a", Reason: ReasonCode},
		{Hash: "b", Reason: ReasonPreExec},
		{Hash: "zzz", Reason: ReasonNotFound},
	}
	rows := SkipsByClass(truth, skips)
	if len(rows) != 3 {
		t.Fatalf("rows = %+v", rows)
	}
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.Reason+"|"+r.Class] = true
	}
	for _, want := range []string{
		ReasonCode + "|vesting-locked",
		ReasonPreExec + "|out-of-gas",
		ReasonNotFound + "|unknown",
	} {
		if !seen[want] {
			t.Errorf("missing row %q in %+v", want, rows)
		}
	}

	md := SkipMarkdown(truth, []backtest.Result{{Hash: "c", Success: true}}, skips)
	for _, want := range []string{"Not predicted", "Predicted 1 of 3", "code-bearing", "vesting-locked"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
}

func TestRunStopsOnHarnessError(t *testing.T) {
	entries, err := Load("testdata/mini/failed.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	loc, err := NewLocator("testdata/mini/export", "testdata/mini/heights.jsonl", map[int64]bool{2: true})
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "preds.jsonl")
	sink := openTestSink(t, out, true)
	r := &Runner{
		Loc:     loc,
		Sim:     &fakeSim{err: os.ErrPermission},
		Sink:    sink,
		Timeout: time.Second,
	}
	if _, err := r.Run(context.Background(), entries); err == nil {
		t.Fatal("expected the harness error to stop the run")
	}
}

// An unreachable node is a harness failure: it must abort without recording a
// skip, otherwise a resume would silently treat a down node as "not judged".
func TestRunUnreachableIsNotASkip(t *testing.T) {
	entries, err := Load("testdata/mini/failed.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	entries = entries[:1]
	loc, err := NewLocator("testdata/mini/export", "testdata/mini/heights.jsonl", map[int64]bool{2: true})
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "preds.jsonl")
	sink := openTestSink(t, out, true)
	r := &Runner{
		Loc:     loc,
		Sim:     &fakeSim{verdicts: map[string]Verdict{"aaaa": {Skip: ReasonUnreachable, Detail: "connection refused"}}},
		Sink:    sink,
		Timeout: time.Second,
	}
	if _, err := r.Run(context.Background(), entries); err == nil {
		t.Fatal("expected an error")
	}
	skips, err := LoadSkips(out + ".skipped.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if len(skips) != 0 {
		t.Fatalf("unreachable must not be written as a skip: %+v", skips)
	}
}

func TestOpenSinkCreatesParentDir(t *testing.T) {
	out := filepath.Join(t.TempDir(), "a", "b", "preds.jsonl")
	s, err := OpenSink(out, "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.WriteResult(Result{Hash: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}
}
