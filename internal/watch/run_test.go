package watch

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const twoProps = `# GovDAO
## Proposals
### [Prop #21 - Set the run_submitters allowlist](/r/gov/dao:21)
Status: ACTIVE

---

### [Prop #20 - Add 10 validators to the valset](/r/gov/dao:20)
Status: ACCEPTED

---
`

type fakeFinder struct {
	creation map[int]*Creation
	errs     map[int]error
	calls    int
	since    []int64
}

func (f *fakeFinder) FindFrom(ctx context.Context, id int, after int64) (*Creation, error) {
	f.calls++
	f.since = append(f.since, after)
	if err := f.errs[id]; err != nil {
		return nil, err
	}
	c, ok := f.creation[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	return c, nil
}

type fakePreviewer struct {
	calls      int
	err        error
	baseHeight int64
}

func (p *fakePreviewer) Preview(ctx context.Context, prop Proposal, bodyFile string) (Preview, error) {
	p.calls++
	if p.err != nil {
		return Preview{}, p.err
	}
	if _, err := os.Stat(bodyFile); err != nil {
		return Preview{}, err
	}
	return Preview{
		Markdown:   "## Fiscal note\n\n- Pages changed: 1\n",
		JSON:       []byte(`{"digest":"abc","outcome":{"success":true}}`),
		Digest:     "abc",
		BaseHeight: p.baseHeight,
	}, nil
}

func creations() map[int]*Creation {
	return map[int]*Creation{
		20: {Height: 1674267, TxIndex: 0, TxHash: "hash20", Caller: "g1a", File: "proposal.gno", Body: "package main\nfunc main(cur realm) {}\n"},
		21: {Height: 2101426, TxIndex: 0, TxHash: "hash21", Caller: "g1b", File: "main.gno", Body: "package main\nfunc main(cur realm) {}\n"},
	}
}

func opts(t *testing.T, dir string, f CreationFinder, p Previewer, dry bool) *Options {
	t.Helper()
	st, err := LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &Options{
		Renderer: fake{"": twoProps}, Finder: f, Previewer: p, State: st,
		StatePath: filepath.Join(dir, "state.json"), OutDir: dir, Dry: dry, MaxPages: 2,
	}
}

func TestRunOnceDryExtractsWithoutPreviewing(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations()}
	p := &fakePreviewer{}
	o := opts(t, dir, f, p, true)

	sum, err := RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Seen != 2 || sum.New != 2 || sum.Extracted != 2 || sum.Previewed != 0 || sum.Failed != 0 {
		t.Fatalf("%+v", sum)
	}
	if p.calls != 0 {
		t.Fatal("dry mode called the previewer")
	}
	for _, id := range []string{"20", "21"} {
		body, err := os.ReadFile(filepath.Join(dir, "bodies", id+".gno"))
		if err != nil || !strings.Contains(string(body), "func main") {
			t.Fatalf("%s: %v %q", id, err, body)
		}
		md, err := os.ReadFile(filepath.Join(dir, "proposal-"+id+".md"))
		if err != nil || !strings.Contains(string(md), "Dry run") || !strings.Contains(string(md), "GovDAO #"+id) {
			t.Fatalf("%s: %v %s", id, err, md)
		}
		var out Output
		js, _ := os.ReadFile(filepath.Join(dir, "proposal-"+id+".json"))
		if err := json.Unmarshal(js, &out); err != nil {
			t.Fatal(err)
		}
		if out.Dry == false || out.Creation == nil || out.Error != "" {
			t.Fatalf("%s: %+v", id, out)
		}
		if strings.Contains(string(js), `"body"`) {
			t.Fatalf("json leaks the body: %s", js)
		}
	}
	rec, ok := o.State.Get(21)
	if !ok || !rec.Done || rec.Height != 2101426 || rec.Body != "bodies/21.gno" {
		t.Fatalf("%+v %v", rec, ok)
	}

	// A second pass does nothing.
	sum, err = RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.New != 0 || sum.Skipped != 2 {
		t.Fatalf("%+v", sum)
	}
	if f.calls != 2 {
		t.Fatalf("finder called %d times", f.calls)
	}
}

func TestRunOnceWritesPreview(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations()}
	p := &fakePreviewer{}
	o := opts(t, dir, f, p, false)
	sum, err := RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Previewed != 2 || p.calls != 2 || sum.Failed != 0 {
		t.Fatalf("%+v calls=%d", sum, p.calls)
	}
	md, _ := os.ReadFile(filepath.Join(dir, "proposal-21.md"))
	if !strings.Contains(string(md), "## Fiscal note") || !strings.Contains(string(md), "Report digest: `abc`") {
		t.Fatal(string(md))
	}
	js, _ := os.ReadFile(filepath.Join(dir, "proposal-21.json"))
	if !strings.Contains(string(js), `"digest": "abc"`) || !strings.Contains(string(js), `"success": true`) {
		t.Fatal(string(js))
	}
}

func TestRunOnceRetriesFailures(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations(), errs: map[int]error{21: os.ErrDeadlineExceeded}}
	o := opts(t, dir, f, &fakePreviewer{}, true)
	o.MaxAttempts = 2

	sum, err := RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Failed != 1 || sum.Extracted != 1 {
		t.Fatalf("%+v", sum)
	}
	rec, _ := o.State.Get(21)
	if rec.Done || rec.Attempts != 1 || rec.Error == "" {
		t.Fatalf("%+v", rec)
	}
	md, _ := os.ReadFile(filepath.Join(dir, "proposal-21.md"))
	if !strings.Contains(string(md), "Not previewed") {
		t.Fatal(string(md))
	}

	// Second pass retries and succeeds.
	f.errs = nil
	sum, err = RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.New != 1 || sum.Extracted != 1 || sum.Failed != 0 {
		t.Fatalf("%+v", sum)
	}
	rec, _ = o.State.Get(21)
	if !rec.Done || rec.Attempts != 2 {
		t.Fatalf("%+v", rec)
	}

	// Third pass: done.
	sum, _ = RunOnce(context.Background(), o)
	if sum.New != 0 {
		t.Fatalf("%+v", sum)
	}
}

func TestRunOncePreviewFailureIsRetried(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations()}
	p := &fakePreviewer{err: os.ErrDeadlineExceeded}
	o := opts(t, dir, f, p, false)
	o.MaxAttempts = 2
	sum, err := RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Extracted != 2 || sum.Previewed != 0 || sum.Failed != 2 {
		t.Fatalf("%+v", sum)
	}
	rec, _ := o.State.Get(21)
	if rec.Done || rec.Height != 2101426 || rec.Error == "" {
		t.Fatalf("%+v", rec)
	}
	js, _ := os.ReadFile(filepath.Join(dir, "proposal-21.json"))
	if !strings.Contains(string(js), `"error"`) {
		t.Fatal(string(js))
	}
}

func TestRunOnceGivesUpAfterMaxAttempts(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{errs: map[int]error{20: os.ErrDeadlineExceeded, 21: os.ErrDeadlineExceeded}}
	o := opts(t, dir, f, nil, true)
	o.MaxAttempts = 1
	if _, err := RunOnce(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	calls := f.calls
	sum, err := RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.New != 0 || sum.Skipped != 2 || f.calls != calls {
		t.Fatalf("%+v calls %d -> %d", sum, calls, f.calls)
	}
}

func TestRunOnceUsesHeightHint(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations()}
	o := opts(t, dir, f, nil, true)
	if _, err := RunOnce(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	// #20 was processed first with no hint; #21 started after #20's block.
	if len(f.since) != 2 || f.since[0] != 0 || f.since[1] != 1674267 {
		t.Fatalf("%v", f.since)
	}
}

func TestRunOnceRecordsBaseHeightAndLag(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations()}
	p := &fakePreviewer{baseHeight: 1_910_636}
	o := opts(t, dir, f, p, false)
	o.MainnetHeight = func() (int64, error) { return 1_910_700, nil }
	if _, err := RunOnce(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	var out Output
	js, _ := os.ReadFile(filepath.Join(dir, "proposal-21.json"))
	if err := json.Unmarshal(js, &out); err != nil {
		t.Fatal(err)
	}
	if out.BaseHeight != 1_910_636 || out.MainnetHeight != 1_910_700 || out.LagBlocks != 64 {
		t.Fatalf("heights: %+v", out)
	}
	md, _ := os.ReadFile(filepath.Join(dir, "proposal-21.md"))
	if !strings.Contains(string(md), "Fork base: 1910636") || !strings.Contains(string(md), "mainnet head 1910700: 64 blocks behind") {
		t.Fatalf("markdown:\n%s", md)
	}
	if strings.Contains(string(md), "Stale base") {
		t.Fatalf("64-block lag must not warn:\n%s", md)
	}
}

// A frozen base is the difference between a preview and a guess: the report
// must say how far behind mainnet it ran, and warn loudly once the gap is
// more than StaleAfterBlocks.
func TestRunOnceWarnsOnStaleBase(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations()}
	base := int64(1_800_000)
	p := &fakePreviewer{baseHeight: base}
	o := opts(t, dir, f, p, false)
	o.MainnetHeight = func() (int64, error) { return base + StaleAfterBlocks + 1, nil }
	if _, err := RunOnce(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	md, _ := os.ReadFile(filepath.Join(dir, "proposal-21.md"))
	if !strings.Contains(string(md), "**Stale base.**") || !strings.Contains(string(md), "blocks behind mainnet") {
		t.Fatalf("markdown:\n%s", md)
	}
}

// An offline mainnet must not lose the proposal: the report still gets the
// fork side and the pass continues.
func TestRunOnceMainnetHeightErrorDoesNotFailPass(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations()}
	p := &fakePreviewer{baseHeight: 1_910_636}
	o := opts(t, dir, f, p, false)
	o.MainnetHeight = func() (int64, error) { return 0, os.ErrDeadlineExceeded }
	sum, err := RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Previewed != 2 || sum.Failed != 0 {
		t.Fatalf("%+v", sum)
	}
	md, _ := os.ReadFile(filepath.Join(dir, "proposal-21.md"))
	if !strings.Contains(string(md), "Fork base: 1910636 (mainnet head not read)") {
		t.Fatalf("markdown:\n%s", md)
	}
}

func TestOutputMarkdownEscapesNothingWeCareAbout(t *testing.T) {
	o := &Output{ID: 7, Title: "Set node halt height", Status: "ACTIVE", URL: "gno.land/r/gov/dao:7",
		Creation: &Creation{Height: 12, TxHash: "abc", Caller: "g1x", File: "main.gno"}}
	if md := o.Markdown(""); !strings.Contains(md, "https://gno.land/r/gov/dao:7") || !strings.Contains(md, "bodies/7.gno") {
		t.Fatal(md)
	}
}
