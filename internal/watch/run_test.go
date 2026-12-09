package watch

import (
	"context"
	"encoding/json"
	"fmt"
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

const threeProps = twoProps + `### [Prop #19 - Set node halt height](/r/gov/dao:19)
Status: ACTIVE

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

// seededOpts is opts with an already-seeded state, so the pass processes the
// proposals on the page. The first-run seeding tests use opts directly.
func seededOpts(t *testing.T, dir string, f CreationFinder, p Previewer, dry bool) *Options {
	t.Helper()
	o := opts(t, dir, f, p, dry)
	o.State.Seeded = true
	return o
}

func TestRunOnceDryExtractsWithoutPreviewing(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations()}
	p := &fakePreviewer{}
	o := seededOpts(t, dir, f, p, true)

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
	o := seededOpts(t, dir, f, p, false)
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

func TestRunOnceCallsShadowScore(t *testing.T) {
	dir := t.TempDir()
	o := seededOpts(t, dir, &fakeFinder{creation: creations()}, &fakePreviewer{}, false)
	calls := 0
	o.Score = func(ctx context.Context) error {
		calls++
		if _, err := os.Stat(filepath.Join(dir, "proposal-20.json")); err != nil {
			t.Errorf("scorer ran before the notes were written: %v", err)
		}
		return fmt.Errorf("scoreboard down")
	}
	if _, err := RunOnce(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("score hook calls: %d", calls)
	}
}

func TestRunOnceRetriesFailures(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations(), errs: map[int]error{21: os.ErrDeadlineExceeded}}
	o := seededOpts(t, dir, f, &fakePreviewer{}, true)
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
	o := seededOpts(t, dir, f, p, false)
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
	o := seededOpts(t, dir, f, nil, true)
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
	o := seededOpts(t, dir, f, nil, true)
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
	o := seededOpts(t, dir, f, p, false)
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
	if !strings.Contains(string(md), "Fork height: 1910636") || !strings.Contains(string(md), "mainnet head 1910700: 64 blocks behind") {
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
	o := seededOpts(t, dir, f, p, false)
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
	o := seededOpts(t, dir, f, p, false)
	o.MainnetHeight = func() (int64, error) { return 0, os.ErrDeadlineExceeded }
	sum, err := RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Previewed != 2 || sum.Failed != 0 {
		t.Fatalf("%+v", sum)
	}
	md, _ := os.ReadFile(filepath.Join(dir, "proposal-21.md"))
	if !strings.Contains(string(md), "Fork height: 1910636 (mainnet head not read)") {
		t.Fatalf("markdown:\n%s", md)
	}
}

// The first run must not treat the closed history as new, but it must NOT seed
// an open proposal: #21 is exactly what a voter needs a note for. Only closed
// proposals are recorded; the open ones go through the normal loop.
func TestRunOnceFirstRunSeedsOnlyClosedProposals(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations()}
	p := &fakePreviewer{}
	o := opts(t, dir, f, p, false)
	var logs []string
	o.Log = func(format string, a ...any) { logs = append(logs, fmt.Sprintf(format, a...)) }

	sum, err := RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Seen != 2 || sum.Seeded != 1 || sum.New != 1 || sum.Extracted != 1 || sum.Previewed != 1 || sum.Failed != 0 {
		t.Fatalf("%+v", sum)
	}
	if p.calls != 1 || f.calls != 1 {
		t.Fatalf("first run: previewer=%d finder=%d, want the open proposal only", p.calls, f.calls)
	}
	rec20, ok := o.State.Get(20)
	if !ok || !rec20.Done || !rec20.Seeded || rec20.Height != 0 || rec20.Attempts != 0 {
		t.Fatalf("#20 (ACCEPTED) should be seeded: %+v %v", rec20, ok)
	}
	rec21, ok := o.State.Get(21)
	if !ok || !rec21.Done || rec21.Seeded || rec21.Height != 2101426 {
		t.Fatalf("#21 (ACTIVE) should be previewed, not seeded: %+v %v", rec21, ok)
	}
	if _, err := os.Stat(filepath.Join(dir, "proposal-21.md")); err != nil {
		t.Fatalf("open proposal has no report: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "proposal-20.md")); !os.IsNotExist(err) {
		t.Fatalf("closed proposal was previewed: %v", err)
	}
	st, err := LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !st.Seeded || st.SeededCount != 1 {
		t.Fatalf("state not marked seeded: %+v", st)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "seeded 1 closed proposals") || !strings.Contains(joined, "previewing 1 open proposal") {
		t.Fatalf("log must report the seed and the open proposal:\n%s", joined)
	}

	// Later passes see the seed and do nothing new.
	sum, err = RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Seeded != 0 || sum.New != 0 || sum.Skipped != 2 || f.calls != 1 || p.calls != 1 {
		t.Fatalf("second pass: %+v finder=%d previewer=%d", sum, f.calls, p.calls)
	}
}

// S4: an empty first list read must not mark the state seeded. Otherwise the
// next pass treats the whole history as new and cold-previews all of it.
func TestRunOnceEmptyFirstListDoesNotSeed(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations()}
	p := &fakePreviewer{}
	o := opts(t, dir, f, p, false)
	o.Renderer = fake{"": ""}
	sum, err := RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Seeded != 0 || sum.Seen != 0 {
		t.Fatalf("%+v", sum)
	}
	if o.State.Seeded {
		t.Fatal("an empty list read marked the state seeded")
	}

	// The next pass sees the real list and seeds normally.
	o.Renderer = fake{"": twoProps}
	if _, err := RunOnce(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	rec20, ok := o.State.Get(20)
	if !ok || !rec20.Seeded {
		t.Fatalf("retry did not seed #20: %+v %v", rec20, ok)
	}
	if p.calls != 1 {
		t.Fatalf("previewer calls = %d, want only the open #21", p.calls)
	}
}

// -backfill N previews the newest N existing proposals, and any open proposal
// is previewed regardless: it is never seeded as seen.
func TestRunOnceBackfillPreviewsNewestN(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFinder{creation: creations()}
	f.creation[19] = &Creation{Height: 1632349, TxHash: "hash19", Caller: "g1d", File: "main.gno", Body: "package main\nfunc main(cur realm) {}\n"}
	p := &fakePreviewer{}
	o := opts(t, dir, f, p, false)
	o.Renderer = fake{"": threeProps}
	o.Backfill = 2
	var logs []string
	o.Log = func(format string, a ...any) { logs = append(logs, fmt.Sprintf(format, a...)) }

	sum, err := RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	// #19 is ACTIVE, so it is left for the loop even though it is outside the
	// backfill window; #20 and #21 are the newest 2.
	if sum.Seen != 3 || sum.Seeded != 0 || sum.New != 3 || sum.Extracted != 3 || sum.Previewed != 3 || sum.Failed != 0 {
		t.Fatalf("%+v", sum)
	}
	if p.calls != 3 {
		t.Fatalf("previewer calls = %d, want 3", p.calls)
	}
	for _, id := range []int{19, 20, 21} {
		rec, ok := o.State.Get(id)
		if !ok || !rec.Done || rec.Seeded {
			t.Fatalf("#%d should be previewed, not seeded: %+v", id, rec)
		}
		if _, err := os.Stat(filepath.Join(dir, fmt.Sprintf("proposal-%d.md", id))); err != nil {
			t.Fatalf("#%d report: %v", id, err)
		}
	}
	if !strings.Contains(strings.Join(logs, "\n"), "previewing the newest 2") {
		t.Fatalf("log must report the backfill:\n%s", strings.Join(logs, "\n"))
	}
}

// Once seeded, only a proposal that appeared afterwards is new: the open #21
// was previewed on the first run and is not previewed again.
func TestRunOnceSecondRunOnlyPreviewsNew(t *testing.T) {
	dir := t.TempDir()
	page := fake{"": twoProps}
	f := &fakeFinder{creation: creations()}
	p := &fakePreviewer{}
	o := opts(t, dir, f, p, false)
	o.Renderer = page
	if _, err := RunOnce(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if p.calls != 1 {
		t.Fatalf("seed run previewed %d, want only the open #21", p.calls)
	}

	page[""] = `### [Prop #22 - Pay the working group](/r/gov/dao:22)
Status: ACTIVE

---
` + twoProps
	f.creation[22] = &Creation{Height: 2200000, TxHash: "hash22", Caller: "g1c", File: "main.gno", Body: "package main\nfunc main(cur realm) {}\n"}

	sum, err := RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Seen != 3 || sum.Seeded != 0 || sum.New != 1 || sum.Previewed != 1 || sum.Skipped != 2 || sum.Failed != 0 {
		t.Fatalf("%+v", sum)
	}
	if p.calls != 2 {
		t.Fatalf("previewer calls = %d, want 2", p.calls)
	}
	if _, err := os.Stat(filepath.Join(dir, "proposal-22.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "proposal-20.md")); !os.IsNotExist(err) {
		t.Fatalf("seeded #20 was previewed")
	}
}

// A corrupt state file is an error naming the file, not a silent empty state
// that would re-seed and lose every recorded proposal.
func TestRunOnceCorruptStateFailsWithoutReseeding(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	corrupt := []byte("{not json")
	if err := os.WriteFile(path, corrupt, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &fakeFinder{creation: creations()}
	p := &fakePreviewer{}
	o := &Options{
		Renderer: fake{"": twoProps}, Finder: f, Previewer: p,
		StatePath: path, OutDir: dir, MaxPages: 2,
	}
	_, err := RunOnce(context.Background(), o)
	if err == nil {
		t.Fatal("want an error for corrupt state")
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("error must name the state file: %v", err)
	}
	if f.calls != 0 || p.calls != 0 {
		t.Fatalf("corrupt state still did work: finder=%d previewer=%d", f.calls, p.calls)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(corrupt) {
		t.Fatalf("corrupt state was overwritten: %q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("corrupt run wrote files: %v", entries)
	}
}

func TestOutputMarkdownEscapesNothingWeCareAbout(t *testing.T) {
	o := &Output{ID: 7, Title: "Set node halt height", Status: "ACTIVE", URL: "gno.land/r/gov/dao:7",
		Creation: &Creation{Height: 12, TxHash: "abc", Caller: "g1x", File: "main.gno"}}
	if md := o.Markdown(""); !strings.Contains(md, "https://gno.land/r/gov/dao:7") || !strings.Contains(md, "bodies/7.gno") {
		t.Fatal(md)
	}
}
