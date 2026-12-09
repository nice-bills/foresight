package watch

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Options configures one watcher run.
type Options struct {
	Renderer  Renderer       // mainnet list pages
	Finder    CreationFinder // locates creation transactions
	Previewer Previewer      // nil in dry mode
	State     *State
	StatePath string
	OutDir    string
	Dry       bool
	MaxPages  int
	// MaxAttempts is how often a proposal whose extraction or preview
	// failed is retried. Default 3.
	MaxAttempts int
	// Backfill is used on the first run only (when the state has not been
	// seeded yet): preview the newest N existing proposals instead of
	// recording every existing proposal as already seen. Zero seeds all of
	// them, which previews nothing until a proposal appears afterwards.
	Backfill int
	// MainnetHeight, when set, reports mainnet's head once per pass. Each
	// report then shows the fork base's height and how many blocks behind it
	// is, with a warning above StaleAfterBlocks. An error leaves the line out
	// and is logged; it never aborts the pass.
	MainnetHeight func() (int64, error)
	// Score, when set, runs once at the end of a pass, after the state is
	// saved. Shadow mode uses it to score notes whose proposals have executed
	// since; an error is logged and never fails the pass.
	Score func(ctx context.Context) error
	Now   func() time.Time
	Log   func(format string, a ...any)
}

// Summary counts one pass.
type Summary struct {
	Seen      int // proposals on the list pages
	Seeded    int // existing proposals recorded as seen on the first run
	New       int // processed for the first time (or retried)
	Extracted int // creation body found and written
	Previewed int // report written
	Failed    int
	Skipped   int // already done, or out of attempts
}

// RunOnce checks the list pages and handles every proposal not yet done.
// Body extraction happens in both modes; in dry mode the previewer is never
// called.
func RunOnce(ctx context.Context, o *Options) (Summary, error) {
	var sum Summary
	if o.Renderer == nil {
		return sum, fmt.Errorf("watch: no renderer")
	}
	if o.Finder == nil {
		return sum, fmt.Errorf("watch: no finder")
	}
	if o.OutDir == "" {
		o.OutDir = "."
	}
	if o.State == nil {
		s, err := LoadState(o.StatePath)
		if err != nil {
			return sum, err
		}
		o.State = s
	}
	ps, err := List(o.Renderer, o.maxPages())
	if err != nil {
		return sum, err
	}
	sum.Seen = len(ps)
	// The first successful list read is the seed: record the proposals that
	// already exist as seen so a new watcher does not preview the whole
	// history (or preview the latest N with -backfill). Persist the seed
	// before processing so a crash cannot turn the backfill into a full
	// history preview on the next run.
	seeded, err := o.seedIfNeeded(ps)
	if err != nil {
		return sum, err
	}
	sum.Seeded = seeded
	// Read mainnet's head once per pass: it is the same for every report and
	// a failed read must not stop the pass.
	var head int64
	if o.MainnetHeight != nil {
		h, err := o.MainnetHeight()
		if err != nil {
			o.logf("watch: mainnet height unavailable: %v", err)
		} else {
			head = h
		}
	}
	for _, p := range ps {
		if err := ctx.Err(); err != nil {
			return sum, err
		}
		prev, seen := o.State.Get(p.ID)
		if seen && prev.Done {
			sum.Skipped++
			continue
		}
		if seen && prev.Attempts >= o.maxAttempts() {
			sum.Skipped++
			continue
		}
		sum.New++
		extracted, previewed := o.handle(ctx, p, prev, head)
		if extracted {
			sum.Extracted++
		}
		if previewed {
			sum.Previewed++
		}
		if !extracted || (!o.Dry && !previewed) {
			sum.Failed++
		}
		if o.StatePath != "" {
			if err := o.State.Save(o.StatePath); err != nil {
				return sum, err
			}
		}
	}
	if o.StatePath != "" {
		if err := o.State.Save(o.StatePath); err != nil {
			return sum, err
		}
	}
	// Shadow scoring runs after the state is durable: a scoreboard append for a
	// note the state does not know about would be the only record of it.
	if o.Score != nil {
		if err := o.Score(ctx); err != nil {
			o.logf("watch: shadow scoring: %v", err)
		}
	}
	return sum, nil
}

// handle processes one proposal and records the outcome. It reports whether
// the creation body was extracted and whether a report was produced.
func (o *Options) handle(ctx context.Context, p Proposal, prev *Record, head int64) (extracted, previewed bool) {
	rec := &Record{
		ID: p.ID, Title: p.Title, Status: p.Status,
		DetectedAt: o.now(), UpdatedAt: o.now(), Dry: o.Dry,
	}
	if prev != nil {
		rec.DetectedAt = prev.DetectedAt
		rec.Attempts = prev.Attempts
	}
	rec.Attempts++

	bodyRel := filepath.ToSlash(filepath.Join("bodies", strconv.Itoa(p.ID)+".gno"))
	bodyPath := filepath.Join(o.OutDir, filepath.FromSlash(bodyRel))

	c, err := o.Finder.FindFrom(ctx, p.ID, o.State.HeightBefore(p.ID))
	if err != nil {
		rec.Error = err.Error()
		o.finish(p, rec, nil, Preview{}, head)
		o.logf("proposal #%d: %v", p.ID, err)
		return false, false
	}
	rec.Height, rec.TxIndex, rec.TxHash, rec.Caller = c.Height, c.TxIndex, c.TxHash, c.Caller
	rec.Body = bodyRel
	if err := os.MkdirAll(filepath.Dir(bodyPath), 0o755); err != nil {
		rec.Error = err.Error()
		o.finish(p, rec, c, Preview{}, head)
		return false, false
	}
	if err := os.WriteFile(bodyPath, []byte(c.Body), 0o644); err != nil {
		rec.Error = err.Error()
		o.finish(p, rec, c, Preview{}, head)
		return false, false
	}

	if o.Dry {
		rec.Done = true
		o.finish(p, rec, c, Preview{}, head)
		o.logf("proposal #%d (%s): extracted %s from block %d", p.ID, p.Status, c.File, c.Height)
		return true, false
	}
	if o.Previewer == nil {
		rec.Error = "no previewer configured"
		o.finish(p, rec, c, Preview{}, head)
		return true, false
	}
	pv, err := o.Previewer.Preview(ctx, p, bodyPath)
	if err != nil {
		rec.Error = err.Error()
		o.finish(p, rec, c, Preview{}, head)
		o.logf("proposal #%d: preview: %v", p.ID, err)
		return true, false
	}
	rec.Done = true
	rec.Digest = pv.Digest
	o.finish(p, rec, c, pv, head)
	o.logf("proposal #%d (%s): previewed, digest %s", p.ID, p.Status, pv.Digest)
	return true, true
}

// finish stores the record and writes the markdown + JSON pair.
func (o *Options) finish(p Proposal, rec *Record, c *Creation, pv Preview, head int64) {
	rec.UpdatedAt = o.now()
	out := &Output{
		ID: p.ID, Title: p.Title, Status: p.Status, URL: proposalURL(p.ID),
		Dry: o.Dry, DetectedAt: rec.DetectedAt, Creation: c,
		Digest: pv.Digest, Error: rec.Error,
		BaseHeight: pv.BaseHeight, MainnetHeight: head,
	}
	if head > 0 && pv.BaseHeight > 0 {
		// A warm fork can mint idle blocks past the base, so this is normally
		// positive; clamp anyway so a clock/height skew never renders a
		// negative lag as a fresh base.
		out.LagBlocks = head - pv.BaseHeight
		if out.LagBlocks < 0 {
			out.LagBlocks = 0
		}
	}
	if len(pv.JSON) > 0 {
		out.Preview = json.RawMessage(pv.JSON)
	}
	rec.JSONFile = outputName(p.ID, "json")
	rec.MarkdownFile = outputName(p.ID, "md")
	if err := o.write(out, pv); err != nil {
		rec.Error = err.Error()
	}
	o.State.Put(rec)
}

func (o *Options) write(out *Output, pv Preview) error {
	if err := os.MkdirAll(o.OutDir, 0o755); err != nil {
		return err
	}
	js, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(o.OutDir, outputName(out.ID, "json")), append(js, '\n'), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(o.OutDir, outputName(out.ID, "md")), []byte(out.Markdown(pv.Markdown)), 0o644)
}

func outputName(id int, ext string) string { return "proposal-" + strconv.Itoa(id) + "." + ext }

func proposalURL(id int) string { return DAOPath + ":" + strconv.Itoa(id) }

func (o *Options) maxPages() int {
	if o.MaxPages <= 0 {
		return 5
	}
	return o.MaxPages
}

func (o *Options) maxAttempts() int {
	if o.MaxAttempts <= 0 {
		return 3
	}
	return o.MaxAttempts
}

func (o *Options) now() time.Time {
	if o.Now != nil {
		return o.Now().UTC()
	}
	return time.Now().UTC()
}

func (o *Options) logf(format string, a ...any) {
	if o.Log != nil {
		o.Log(format, a...)
	}
}

// seedIfNeeded records the proposals that already exist when the state has
// never been seeded. It returns how many were recorded as seen without being
// processed. Only closed proposals (ACCEPTED, DENIED, EXECUTED) are recorded:
// an open one is exactly what a voter needs a preview for, so the normal loop
// must see it. Proposals selected by Backfill are left unrecorded too. An empty
// list read seeds nothing and is retried on the next pass, so a render change
// cannot arm a full-history preview. A legacy state file with records but no
// seeded marker is treated as seeded: its records are the seed, and re-seeding
// would hide anything that failed.
func (o *Options) seedIfNeeded(ps []Proposal) (int, error) {
	if o.State.Seeded {
		return 0, nil
	}
	if len(ps) == 0 {
		o.logf("watch: first run: the list page returned no proposals; not seeding, will retry on the next pass")
		return 0, nil
	}
	if len(o.State.Proposals) > 0 {
		o.State.Seeded = true
		return 0, o.saveState()
	}
	n := o.Backfill
	if n < 0 {
		n = 0
	}
	if n > len(ps) {
		n = len(ps)
	}
	keep := make(map[int]bool, n)
	for _, p := range ps[len(ps)-n:] {
		keep[p.ID] = true
	}
	now := o.now()
	seeded, open := 0, 0
	for _, p := range ps {
		if keep[p.ID] {
			continue
		}
		if !closedStatus(p.Status) {
			open++
			continue
		}
		o.State.Put(&Record{
			ID: p.ID, Title: p.Title, Status: p.Status,
			DetectedAt: now, UpdatedAt: now, Done: true, Seeded: true,
		})
		seeded++
	}
	o.State.Seeded = true
	o.State.SeededAt = now
	o.State.SeededCount = seeded
	if n > 0 {
		o.logf("watch: first run: seeded %d closed proposals as seen; previewing the newest %d and %d open proposal(s)", seeded, n, open)
	} else {
		o.logf("watch: first run: seeded %d closed proposals as seen; previewing %d open proposal(s) (use -backfill N to preview closed ones too)", seeded, open)
	}
	return seeded, o.saveState()
}

// closedStatus is the set the first run may record as already seen. Anything
// else (ACTIVE, OPEN, or a status this code cannot read) is left for the
// normal loop, which is the safe way round: a preview more, not a proposal
// silently skipped.
func closedStatus(s string) bool {
	switch strings.ToUpper(s) {
	case "ACCEPTED", "DENIED", "EXECUTED":
		return true
	}
	return false
}

func (o *Options) saveState() error {
	if o.StatePath == "" {
		return nil
	}
	return o.State.Save(o.StatePath)
}

// Run polls until ctx is cancelled, one pass immediately and then every
// interval.
func Run(ctx context.Context, o *Options, interval time.Duration) error {
	if interval <= 0 {
		interval = time.Minute
	}
	for {
		sum, err := RunOnce(ctx, o)
		switch {
		case err != nil && ctx.Err() != nil:
			return nil
		case err != nil:
			o.logf("watch: %v", err)
		default:
			o.logf("watch: %d proposals on the list, %d seeded, %d new, %d extracted, %d previewed, %d failed, %d skipped",
				sum.Seen, sum.Seeded, sum.New, sum.Extracted, sum.Previewed, sum.Failed, sum.Skipped)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(interval):
		}
	}
}
