package shadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/watch"
)

// CreationFinder is watch.Finder as retro mode uses it.
type CreationFinder interface {
	FindFrom(ctx context.Context, id int, afterHeight int64) (*watch.Creation, error)
}

// ExecutionSource is where mainnet's execute transactions come from. The real
// implementation is ExecutionFinder; tests use a map.
type ExecutionSource interface {
	Executions(ctx context.Context, afterHeight int64) (map[int]*Execution, error)
	Resolve(exs map[int]*Execution, headStatus map[int]string)
}

// RetroOptions configures the retrospective scoreboard.
type RetroOptions struct {
	Client     *rpc.Client
	Executions ExecutionSource
	Finder     CreationFinder
	Previewer  watch.Previewer
	OutDir     string
	Scoreboard string
	// IDs limits the run to these proposals. Empty means every proposal with
	// an execute transaction on mainnet.
	IDs []int
	// Pages is how many GovDAO list pages to read for titles and statuses.
	Pages int
	// Reuse loads an existing <out>/proposal-<id>.json instead of previewing
	// the proposal again. Notes written by the watcher are the same shape.
	Reuse bool
	// Chain, when set, replaces the RPC-backed mainnet state (tests). The real
	// default reads mainnet history through Client.
	Chain Chain
	Log   func(format string, a ...any)
}

// Retro scores every already-executed proposal: it takes (or makes) the note
// Foresight produced, and compares its claims to mainnet's own before/after
// state. It never sends a transaction.
func Retro(ctx context.Context, o RetroOptions) ([]*Record, error) {
	if o.Client == nil {
		return nil, errors.New("shadow: no mainnet client")
	}
	statuses, ps, err := HeadStatuses(o.Client, o.maxPages())
	if err != nil {
		return nil, err
	}
	byID := map[int]watch.Proposal{}
	for _, p := range ps {
		byID[p.ID] = p
	}
	exs := map[int]*Execution{}
	if o.Executions != nil {
		exs, err = o.Executions.Executions(ctx, 0)
		if err != nil {
			return nil, err
		}
		o.Executions.Resolve(exs, statuses)
	}
	ids := o.IDs
	if len(ids) == 0 {
		// Every closed proposal is scored, even when the indexer missed its
		// execute transaction: that becomes an unverifiable outcome with the
		// reason, not a proposal silently absent from the scoreboard.
		for _, p := range ps {
			if executedStatus(p.Status) || strings.EqualFold(p.Status, "DENIED") {
				ids = append(ids, p.ID)
			}
		}
		sort.Ints(ids)
	}
	var out []*Record
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		p := byID[id]
		if p.ID == 0 && p.Title == "" {
			p = watch.Proposal{ID: id}
		}
		p.Status = statuses[id]
		rec := o.scoreProposal(ctx, p, exs[id])
		if err := o.save(rec); err != nil {
			return out, err
		}
		out = append(out, rec)
	}
	return out, nil
}

// scoreProposal loads (or previews) one note and scores it.
func (o RetroOptions) scoreProposal(ctx context.Context, p watch.Proposal, ex *Execution) *Record {
	meta := Meta{Proposal: p.ID, Title: p.Title, Status: p.Status,
		URL: "https://gno.land/r/gov/dao:" + strconv.Itoa(p.ID)}
	path := filepath.Join(o.OutDir, noteName(p.ID))
	var nf *NoteFile
	source := "reused"
	if o.Reuse {
		nf = loadNote(path)
	} else {
		n, base, digest, err := o.preview(ctx, p)
		if err != nil {
			// A preview that fails is not a reason to throw away a note that
			// already exists (a previous run, or the watcher's own note): the
			// scoreboard is about the note, not about this attempt.
			if nf = loadNote(path); nf == nil {
				return &Record{Proposal: p.ID, Title: p.Title, Status: p.Status,
					URL: meta.URL, BeforeSource: "none", ScoredAt: nowRFC3339(), Error: err.Error()}
			}
			source = "reused-fallback"
			if o.Log != nil {
				o.Log("shadow: #%d preview failed (%v); scoring the existing note", p.ID, err)
			}
		} else {
			if err := writeNote(path, p, n, digest, base); err != nil {
				return &Record{Proposal: p.ID, Title: p.Title, Status: p.Status,
					URL: meta.URL, BeforeSource: "none", ScoredAt: nowRFC3339(), Error: "write note: " + err.Error()}
			}
			source = "previewed"
			nf = loadNote(path)
		}
	}
	if nf == nil {
		return &Record{Proposal: p.ID, Title: p.Title, Status: p.Status,
			URL: meta.URL, BeforeSource: "none", ScoredAt: nowRFC3339(),
			Error: "no note at " + path}
	}
	meta.NoteDigest = nf.Digest
	meta.PreviewBase = nf.BaseHeight
	meta.CreationHeight = nf.CreationHeight
	if o.Finder != nil && meta.CreationHeight == 0 {
		if c, err := o.Finder.FindFrom(ctx, p.ID, 0); err == nil && c != nil {
			meta.CreationHeight = c.Height
		}
	}
	c := o.Chain
	if c == nil {
		c = NewRPCChain(o.Client)
	}
	loadTransfers(o.Executions, ex, o.Log)
	r := Score(nf.Note, meta, ex, c)
	r.NoteSource = source
	if o.Log != nil {
		o.Log("shadow: #%d %q: %d confirmed, %d wrong, %d unverifiable, %d missed",
			r.Proposal, r.Title, r.Confirmed, r.Wrong, r.Unverifiable, r.Missed)
	}
	return r
}

// preview extracts the creation body and runs the real preview runner.
func (o RetroOptions) preview(ctx context.Context, p watch.Proposal) (*report.Note, int64, string, error) {
	if o.Finder == nil || o.Previewer == nil {
		return nil, 0, "", errors.New("no finder/previewer: pass -reuse to score an existing note")
	}
	c, err := o.Finder.FindFrom(ctx, p.ID, 0)
	if err != nil {
		return nil, 0, "", err
	}
	bodyDir := filepath.Join(o.OutDir, "bodies")
	if err := os.MkdirAll(bodyDir, 0o755); err != nil {
		return nil, 0, "", err
	}
	bodyPath := filepath.Join(bodyDir, strconv.Itoa(p.ID)+".gno")
	if err := os.WriteFile(bodyPath, []byte(c.Body), 0o644); err != nil {
		return nil, 0, "", err
	}
	title := p.Title
	if title == "" {
		title = fmt.Sprintf("GovDAO #%d", p.ID)
	}
	pv, err := o.Previewer.Preview(ctx, p, bodyPath)
	if err != nil {
		return nil, 0, "", err
	}
	var n report.Note
	if err := json.Unmarshal(pv.JSON, &n); err != nil {
		return nil, 0, "", fmt.Errorf("decode preview: %w", err)
	}
	return &n, pv.BaseHeight, pv.Digest, nil
}

// save appends unless the same note (or the same earlier failure) is already
// on the scoreboard. Notes with a new digest are always kept: a re-preview is
// a different claim and dropping it would hide a change.
func (o RetroOptions) save(r *Record) error {
	if o.Scoreboard == "" {
		return nil
	}
	seen, err := Has(o.Scoreboard, r.Proposal, r.NoteDigest)
	if err != nil {
		return err
	}
	if seen {
		return nil
	}
	return Append(o.Scoreboard, r)
}

func (o RetroOptions) maxPages() int {
	if o.Pages <= 0 {
		return maxStatusPages
	}
	return o.Pages
}

// NoteFile is a note read back from a watch/retro output file.
type NoteFile struct {
	Note           *report.Note
	Digest         string
	BaseHeight     int64
	CreationHeight int64
	Title          string
	Status         string
}

// loadNote reads <dir>/proposal-<id>.json. A missing or unreadable file is nil:
// the caller decides whether that is an error or a skip.
func loadNote(path string) *NoteFile {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out watch.Output
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	if len(out.Preview) == 0 {
		return nil
	}
	var n report.Note
	if err := json.Unmarshal(out.Preview, &n); err != nil {
		return nil
	}
	nf := &NoteFile{Note: &n, Digest: out.Digest, BaseHeight: out.BaseHeight,
		Title: out.Title, Status: out.Status}
	if out.Creation != nil {
		nf.CreationHeight = out.Creation.Height
	}
	if nf.Digest == "" {
		nf.Digest = n.Digest()
	}
	return nf
}

// writeNote writes the same <out>/proposal-<id>.json shape the watcher writes,
// so a retro note can be scored live later and both paths share one scorer.
func writeNote(path string, p watch.Proposal, n *report.Note, digest string, base int64) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	body, err := json.Marshal(struct {
		*report.Note
		Digest string `json:"digest"`
	}{n, digest})
	if err != nil {
		return err
	}
	out := watch.Output{
		ID: p.ID, Title: p.Title, Status: p.Status,
		URL:        "https://gno.land/r/gov/dao:" + strconv.Itoa(p.ID),
		DetectedAt: time.Now().UTC(), Digest: digest, BaseHeight: base,
		Preview: body,
	}
	b, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func noteName(id int) string { return "proposal-" + strconv.Itoa(id) + ".json" }

// transferLoader is implemented by ExecutionFinder. Tests and other sources
// that do not fetch block results simply leave Execution.TransfersKnown false,
// and the scorer falls back to the historical balance reads.
type transferLoader interface {
	LoadTransfers(*Execution) error
}

// loadTransfers asks the source for the execute tx's own transfer events. A
// failure is logged and the claim falls back to balance reads; it is not a
// reason to drop the proposal.
func loadTransfers(src ExecutionSource, ex *Execution, log func(string, ...any)) {
	if ex == nil || src == nil {
		return
	}
	l, ok := src.(transferLoader)
	if !ok {
		return
	}
	if err := l.LoadTransfers(ex); err != nil && log != nil {
		log("shadow: #%d transfers from block %d: %v", ex.ID, ex.Height, err)
	}
}

// Notes lists the proposal ids with a note file in dir.
func Notes(dir string) ([]int, error) {
	ms, err := filepath.Glob(filepath.Join(dir, "proposal-*.json"))
	if err != nil {
		return nil, err
	}
	var out []int
	for _, m := range ms {
		name := strings.TrimSuffix(filepath.Base(m), ".json")
		id, err := strconv.Atoi(strings.TrimPrefix(name, "proposal-"))
		if err != nil {
			continue
		}
		out = append(out, id)
	}
	sort.Ints(out)
	return out, nil
}

// ScoreOptions configures the live scorer: notes already written by the
// watcher, scored once their proposal executes.
type ScoreOptions struct {
	Client     *rpc.Client
	Executions ExecutionSource
	OutDir     string
	Scoreboard string
	IDs        []int
	Chain      Chain
	Log        func(format string, a ...any)
}

// ScoreNotes appends a score for every noted proposal that has an execute
// transaction on mainnet. It appends only once per (proposal, note digest), so
// a watcher can call it after every pass.
func ScoreNotes(ctx context.Context, o ScoreOptions) ([]*Record, error) {
	if o.Client == nil {
		return nil, errors.New("shadow: no mainnet client")
	}
	ids := o.IDs
	if len(ids) == 0 {
		var err error
		ids, err = Notes(o.OutDir)
		if err != nil {
			return nil, err
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	statuses, _, err := HeadStatuses(o.Client, maxStatusPages)
	if err != nil {
		return nil, err
	}
	exs := map[int]*Execution{}
	if o.Executions != nil {
		exs, err = o.Executions.Executions(ctx, 0)
		if err != nil {
			return nil, err
		}
		o.Executions.Resolve(exs, statuses)
	}
	var out []*Record
	for _, id := range ids {
		ex, ok := exs[id]
		if !ok {
			continue // not executed yet: nothing to judge
		}
		nf := loadNote(filepath.Join(o.OutDir, noteName(id)))
		if nf == nil {
			continue
		}
		// Check the dedupe key before scoring: Score asks mainnet for history,
		// pages and balances, and a watcher pass must not re-query all of it
		// for a note already on the board (N2).
		if o.Scoreboard != "" {
			seen, err := Has(o.Scoreboard, id, nf.Digest)
			if err != nil {
				return out, err
			}
			if seen {
				continue
			}
		}
		m := Meta{Proposal: id, Title: nf.Title, Status: statuses[id],
			URL:        "https://gno.land/r/gov/dao:" + strconv.Itoa(id),
			NoteDigest: nf.Digest, PreviewBase: nf.BaseHeight, CreationHeight: nf.CreationHeight}
		c := o.Chain
		if c == nil {
			c = NewRPCChain(o.Client)
		}
		loadTransfers(o.Executions, ex, o.Log)
		r := Score(nf.Note, m, ex, c)
		r.NoteSource = "watch"
		if o.Scoreboard != "" {
			if err := Append(o.Scoreboard, r); err != nil {
				return out, err
			}
		}
		if o.Log != nil {
			o.Log("shadow: scored #%d: %d confirmed, %d wrong, %d unverifiable, %d missed",
				r.Proposal, r.Confirmed, r.Wrong, r.Unverifiable, r.Missed)
		}
		out = append(out, r)
	}
	return out, nil
}
