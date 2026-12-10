package shadow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rec(id int, digest, at string, conf, wrong, unv int, claims ...Claim) *Record {
	return &Record{Proposal: id, Title: "p", NoteDigest: digest, ScoredAt: at,
		Confirmed: conf, Wrong: wrong, Unverifiable: unv, Claims: claims}
}

func TestAppendReadHas(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "scoreboard.jsonl")
	for _, r := range []*Record{rec(1, "a", "t1", 1, 0, 0), rec(2, "b", "t2", 0, 1, 0)} {
		if err := Append(path, r); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := Read(path)
	if err != nil || len(rs) != 2 {
		t.Fatalf("%d %v", len(rs), err)
	}
	if ok, _ := Has(path, 1, "a"); !ok {
		t.Fatal("digest a missing")
	}
	if ok, _ := Has(path, 1, "z"); ok {
		t.Fatal("unknown digest reported")
	}
	if ok, _ := Has(filepath.Join(dir, "none.jsonl"), 1, "a"); ok {
		t.Fatal("missing scoreboard must be empty")
	}
}

// A corrupt line is an error naming the file, never a silently smaller
// scoreboard: the published numbers must not change because a byte broke.
func TestReadCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scoreboard.jsonl")
	if err := os.WriteFile(path, []byte("{not json}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); err == nil || !strings.Contains(err.Error(), "scoreboard.jsonl") {
		t.Fatalf("%v", err)
	}
}

// The latest record for a proposal is what the totals use, so a re-preview
// replaces its own earlier score without losing the audit lines.
func TestSumLatestWins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	for _, r := range []*Record{
		rec(1, "old", "2026-01-01T00:00:00Z", 0, 3, 0),
		rec(1, "new", "2026-01-02T00:00:00Z", 3, 0, 0),
		rec(2, "x", "2026-01-01T00:00:00Z", 1, 1, 4),
	} {
		if err := Append(path, r); err != nil {
			t.Fatal(err)
		}
	}
	rs, _ := Read(path)
	s := Sum(rs)
	if s.Proposals != 2 || s.Confirmed != 4 || s.Wrong != 1 || s.Unverifiable != 4 {
		t.Fatalf("%+v", s)
	}
	if len(rs) != 3 {
		t.Fatalf("records: %d", s.Records)
	}
	if got := s.Precision(); got < 0.79 || got > 0.81 {
		t.Fatalf("precision %v", got)
	}
}

func TestMarkdownAndWrongClaims(t *testing.T) {
	rs := []*Record{
		rec(16, "a", "t", 2, 1, 0, Claim{Kind: "page", Subject: "k", Text: "c", Verdict: Wrong, Detail: "d"}),
	}
	rs[0].Title = "New T1 | Member"
	rs[0].Status = "ACCEPTED"
	s := Sum(rs)
	md := s.Markdown()
	for _, want := range []string{"#16", "New T1 \\| Member", "| page |"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
	w := WrongClaims(rs)
	if len(w) != 1 || !strings.Contains(w[0], "#16") {
		t.Fatalf("%v", w)
	}
}

// A record made before the execution is the experiment the claim is about: a
// later re-preview on a base that already contains the effect must not replace
// it in the published totals (S7).
func TestSumPrefersBeforeExecution(t *testing.T) {
	live := rec(1, "live", "2026-01-01T00:00:00Z", 1, 0, 0)
	live.PreviewBaseRelation = "before-execution"
	retro := rec(1, "retro", "2026-01-02T00:00:00Z", 0, 1, 0)
	retro.PreviewBaseRelation = "after-execution"
	s := Sum([]*Record{live, retro})
	if s.Proposals != 1 || s.Confirmed != 1 || s.Wrong != 0 {
		t.Fatalf("%+v", s)
	}
	// Unknown relation ranks between the two; the before-execution record
	// still wins.
	unknown := rec(1, "unknown", "2026-01-03T00:00:00Z", 0, 1, 0)
	s = Sum([]*Record{live, retro, unknown})
	if s.Confirmed != 1 || s.Wrong != 0 {
		t.Fatalf("unknown relation beat before-execution: %+v", s)
	}
	w := WrongClaims([]*Record{live, retro})
	if len(w) != 0 {
		t.Fatalf("wrong claims from a replaced retro record: %v", w)
	}
}
