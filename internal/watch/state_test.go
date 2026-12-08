package watch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "state.json")
	s, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Seen(1) || s.Highest() != -1 {
		t.Fatal("empty state should have no records")
	}
	at := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	s.Put(&Record{ID: 1, Height: 10, Done: true, DetectedAt: at, Body: "bodies/1.gno"})
	s.Put(&Record{ID: 2, Height: 20, Done: false, Attempts: 2})
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || got.Highest() != 2 || !got.Seen(1) {
		t.Fatalf("%+v", got)
	}
	r, _ := got.Get(1)
	if r.Height != 10 || !r.Done || !r.DetectedAt.Equal(at) {
		t.Fatalf("%+v", r)
	}
	if h := got.HeightBefore(2); h != 10 {
		t.Fatalf("HeightBefore = %d", h)
	}
	if h := got.HeightBefore(1); h != 0 {
		t.Fatalf("HeightBefore = %d", h)
	}
}

func TestLoadStateCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadState(path)
	if err == nil {
		t.Fatal("want error")
	}
	if !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "state") {
		t.Fatalf("error must name the state file: %v", err)
	}
}

func TestLoadStateSeededMarkerRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Seeded {
		t.Fatal("missing state must not be seeded")
	}
	s.Seeded = true
	s.SeededAt = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	s.SeededCount = 3
	s.Put(&Record{ID: 7, Seeded: true, Done: true})
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Seeded || got.SeededCount != 3 || !got.SeededAt.Equal(s.SeededAt) {
		t.Fatalf("%+v", got)
	}
	r, _ := got.Get(7)
	if !r.Seeded || !r.Done {
		t.Fatalf("%+v", r)
	}
}

func TestStateSaveIsAtomicAndCreatesDirs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a", "b", "state.json")
	s := &State{Version: 1, Proposals: map[int]*Record{3: {ID: 3}}}
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Fatalf("%v", entries)
	}
}
