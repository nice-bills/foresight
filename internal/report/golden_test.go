package report

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// updateGolden rewrites testdata/golden/*/golden.md.
//
//	go test ./internal/report -run TestGolden -update
var updateGolden = flag.Bool("update", false, "rewrite golden files")

// TestGolden pins the full markdown of notes built from recorded before/after
// snapshots (testdata/golden/<case>/{before,after,outcome}.json, title.txt).
// The fixtures are the docs/examples notes and the red-team membership case,
// so a rule, normalization or rendering change shows up as a reviewable diff
// instead of a surprise in a published note.
func TestGolden(t *testing.T) {
	entries, err := os.ReadDir("testdata/golden")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		e := e
		t.Run(e.Name(), func(t *testing.T) {
			dir := filepath.Join("testdata/golden", e.Name())
			var before, after Snapshot
			var out Outcome
			readGoldenJSON(t, filepath.Join(dir, "before.json"), &before)
			readGoldenJSON(t, filepath.Join(dir, "after.json"), &after)
			readGoldenJSON(t, filepath.Join(dir, "outcome.json"), &out)
			raw, err := os.ReadFile(filepath.Join(dir, "title.txt"))
			if err != nil {
				t.Fatal(err)
			}
			title := string(raw)
			for len(title) > 0 && (title[len(title)-1] == '\n' || title[len(title)-1] == '\r') {
				title = title[:len(title)-1]
			}
			n := Build(title, before, after, out, DefaultRules(1_000_000_000))
			got := n.Markdown()
			wantPath := filepath.Join(dir, "golden.md")
			if *updateGolden {
				if err := os.WriteFile(wantPath, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(wantPath)
			if err != nil {
				t.Fatalf("missing golden (run: go test ./internal/report -update): %v", err)
			}
			if string(want) != got {
				d := Unified(DiffLines(string(want), got), 3)
				t.Fatalf("golden mismatch (run: go test ./internal/report -update)\n--- want\n+++ got\n%s", d)
			}
		})
	}
}

func readGoldenJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}
