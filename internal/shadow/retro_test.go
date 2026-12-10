package shadow

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/watch"
)

// fakeExecs is the tx-indexer's answer: proposal id -> execute transaction.
type fakeExecs map[int]*Execution

func (f fakeExecs) Executions(context.Context, int64) (map[int]*Execution, error) {
	out := map[int]*Execution{}
	for id, ex := range f {
		cp := *ex
		out[id] = &cp
	}
	return out, nil
}

func (f fakeExecs) Resolve(exs map[int]*Execution, head map[int]string) {
	for id, ex := range exs {
		if ex.Status == "" {
			ex.Status = head[id]
		}
		ex.Executed = ex.Success && executedStatus(ex.Status)
	}
}

// Head lets the scorer clamp the validator delay without a real node.
func (f *fakeChain) Head() (int64, error) { return 1000, nil }

// listServer answers abci_query for the GovDAO list page (page 1 only).
func listServer(t *testing.T, page1 string) *rpc.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		text := ""
		if req.Method == "abci_query" {
			raw, _ := req.Params["data"].(string)
			req := ""
			if b, err := base64.StdEncoding.DecodeString(raw); err == nil {
				req = string(b)
			}
			if req == watch.DAOPath+":" {
				text = page1
			}
		}
		json.NewEncoder(w).Encode(map[string]any{
			"result": map[string]any{"response": map[string]any{
				"ResponseBase": map[string]any{"Data": []byte(text)},
			}},
		})
	}))
	t.Cleanup(srv.Close)
	return rpc.New(srv.URL)
}

func listPage(ids ...int) string {
	var b strings.Builder
	for _, id := range ids {
		fmt.Fprintf(&b, "### [Prop #%d - Prop %d](/r/gov/dao:%d)\n\nStatus: ACCEPTED\n\n", id, id, id)
	}
	return b.String()
}

func memberNote() *report.Note {
	return &report.Note{
		Outcome: report.Outcome{Success: true},
		Pages:   []report.PageChange{{Key: "gno.land/r/gov/dao/memberstore/v0:", Kind: "changed"}},
		Flags:   []report.Flag{{Severity: report.High, Rule: "new-member", Message: "Adds x to the GovDAO member store (gno.land/r/gov/dao/memberstore/v0:)"}},
	}
}

func changedChain() *fakeChain {
	return &fakeChain{
		pages: map[string]map[int64]pageResult{
			"gno.land/r/gov/dao/memberstore/v0:": byHeight("old\n", "new\n"),
		},
		known: history(),
	}
}

// Retro with an existing note scores it, appends once, and a second run does
// not duplicate the line.
func TestRetroReusesNoteAndDedupes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "proposal-16.json")
	n := memberNote()
	if err := writeNote(path, watch.Proposal{ID: 16, Title: "New T1 Member", Status: "ACTIVE"}, n, n.Digest(), 5); err != nil {
		t.Fatal(err)
	}
	sb := filepath.Join(dir, "scoreboard.jsonl")
	o := RetroOptions{
		Client:     listServer(t, listPage(16)),
		Executions: fakeExecs{16: {ID: 16, Height: 11, Hash: "TX", Success: true}},
		OutDir:     dir, Scoreboard: sb, IDs: []int{16}, Reuse: true,
		Chain: changedChain(),
	}
	recs, err := Retro(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].Confirmed != 1 || recs[0].Unverifiable != 2 || recs[0].Wrong != 0 {
		t.Fatalf("%+v", *recs[0])
	}
	if recs[0].PreviewBaseRelation != "before-execution" {
		t.Fatalf("relation %q", recs[0].PreviewBaseRelation)
	}
	if recs[0].NoteSource != "reused" {
		t.Fatalf("source %q", recs[0].NoteSource)
	}
	if rs, _ := Read(sb); len(rs) != 1 {
		t.Fatalf("scoreboard lines: %d", len(rs))
	}
	if _, err := Retro(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if rs, _ := Read(sb); len(rs) != 1 {
		t.Fatalf("second run duplicated: %d", len(rs))
	}
}

type errFinder struct{ c *watch.Creation }

func (f errFinder) FindFrom(context.Context, int, int64) (*watch.Creation, error) { return f.c, nil }

type errPreviewer struct{}

func (errPreviewer) Preview(context.Context, watch.Proposal, string) (watch.Preview, error) {
	return watch.Preview{}, errors.New("node took the port")
}

// A preview that fails falls back to an existing note: the scoreboard grades
// the note, not this attempt.
func TestRetroPreviewFailureFallsBackToNote(t *testing.T) {
	dir := t.TempDir()
	n := memberNote()
	if err := writeNote(filepath.Join(dir, noteName(16)), watch.Proposal{ID: 16, Title: "p"}, n, n.Digest(), 5); err != nil {
		t.Fatal(err)
	}
	recs, err := Retro(context.Background(), RetroOptions{
		Client:     listServer(t, listPage(16)),
		Executions: fakeExecs{16: {ID: 16, Height: 11, Success: true}},
		OutDir:     dir, Scoreboard: filepath.Join(dir, "s.jsonl"), IDs: []int{16},
		Finder:    errFinder{&watch.Creation{Height: 3, Body: "package main"}},
		Previewer: errPreviewer{},
		Chain:     changedChain(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].NoteSource != "reused-fallback" {
		t.Fatalf("%+v", recs[0])
	}
}

// Without a note and with -reuse, the record is an error, kept so the run's
// coverage is visible instead of silently smaller.
func TestRetroMissingNoteIsRecorded(t *testing.T) {
	dir := t.TempDir()
	sb := filepath.Join(dir, "scoreboard.jsonl")
	recs, err := Retro(context.Background(), RetroOptions{
		Client:     listServer(t, listPage(16)),
		Executions: fakeExecs{16: {ID: 16, Height: 11, Success: true}},
		OutDir:     dir, Scoreboard: sb, IDs: []int{16}, Reuse: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || !strings.Contains(recs[0].Error, "no note at") {
		t.Fatalf("%+v", *recs[0])
	}
}

// The live scorer finds notes the watcher wrote, scores the ones whose
// proposal executed, skips the rest, and appends once.
func TestScoreNotesLive(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []int{16, 17} {
		if err := writeNote(filepath.Join(dir, noteName(id)),
			watch.Proposal{ID: id, Title: "p", Status: "ACTIVE"}, memberNote(), memberNote().Digest(), 5); err != nil {
			t.Fatal(err)
		}
	}
	sb := filepath.Join(dir, "scoreboard.jsonl")
	o := ScoreOptions{
		Client:     listServer(t, listPage(16, 17)),
		Executions: fakeExecs{16: {ID: 16, Height: 11, Hash: "TX", Success: true}},
		OutDir:     dir, Scoreboard: sb, Chain: changedChain(),
	}
	got, err := ScoreNotes(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Proposal != 16 {
		t.Fatalf("%+v", got)
	}
	if got[0].NoteSource != "watch" {
		t.Fatalf("source %q", got[0].NoteSource)
	}
	if _, err := ScoreNotes(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if rs, _ := Read(sb); len(rs) != 1 {
		t.Fatalf("duplicated: %d", len(rs))
	}
}

func TestNotesListsIDs(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []int{3, 21} {
		if err := os.WriteFile(filepath.Join(dir, noteName(id)), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(dir, "proposal-x.json"), []byte("{}"), 0o644)
	ids, err := Notes(dir)
	if err != nil || len(ids) != 2 || ids[0] != 3 || ids[1] != 21 {
		t.Fatalf("%v %v", ids, err)
	}
}

// A closed proposal whose execute transaction the indexer did not return is
// still scored (outcome unverifiable), never silently dropped from coverage.
func TestRetroDefaultsToEveryClosedProposal(t *testing.T) {
	dir := t.TempDir()
	recs, err := Retro(context.Background(), RetroOptions{
		Client:     listServer(t, listPage(16, 17)),
		Executions: fakeExecs{16: {ID: 16, Height: 11, Success: true}},
		OutDir:     dir, Scoreboard: filepath.Join(dir, "s.jsonl"), Reuse: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 || recs[0].Proposal != 16 || recs[1].Proposal != 17 {
		t.Fatalf("%+v", recs)
	}
}

type countingChain struct {
	*fakeChain
	calls int
}

func (c *countingChain) HasHistory(h int64) (bool, error) {
	c.calls++
	return c.fakeChain.HasHistory(h)
}

// A note already on the scoreboard is not scored again: the watcher must not
// re-query mainnet for every proposal on every pass (N2).
func TestScoreNotesDedupesBeforeScoring(t *testing.T) {
	dir := t.TempDir()
	if err := writeNote(filepath.Join(dir, noteName(16)),
		watch.Proposal{ID: 16, Title: "p", Status: "ACTIVE"}, memberNote(), memberNote().Digest(), 5); err != nil {
		t.Fatal(err)
	}
	sb := filepath.Join(dir, "scoreboard.jsonl")
	existing := &Record{Proposal: 16, NoteDigest: memberNote().Digest(), ScoredAt: "2026-01-01T00:00:00Z"}
	if err := Append(sb, existing); err != nil {
		t.Fatal(err)
	}
	c := &countingChain{fakeChain: changedChain()}
	got, err := ScoreNotes(context.Background(), ScoreOptions{
		Client:     listServer(t, listPage(16)),
		Executions: fakeExecs{16: {ID: 16, Height: 11, Hash: "TX", Success: true}},
		OutDir:     dir, Scoreboard: sb, Chain: c,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("already-scored note scored again: %+v", got)
	}
	if c.calls != 0 {
		t.Fatalf("mainnet history queried %d times for an already-scored note", c.calls)
	}
}
