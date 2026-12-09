package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRedTeamCorpusIsSizedAndScored pins the red-team corpus invariant the e2e
// relies on: at least ten attack bodies, each with an expected-severity file
// that says HIGH, and every expected-severity file has a body. A new attack
// without a severity file would otherwise silently skip the "must be HIGH"
// check in scripts/e2e.sh.
func TestRedTeamCorpusIsSizedAndScored(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "redteam")
	bodies, err := filepath.Glob(filepath.Join(dir, "*.gno"))
	if err != nil {
		t.Fatal(err)
	}
	// docs_link_member.gno is the negative fixture: the compiler refuses a
	// crossing callback in a MsgRun, so it is not an attack the previewer can
	// score.
	negative := map[string]bool{"docs_link_member.gno": true}
	attacks := 0
	for _, body := range bodies {
		name := filepath.Base(body)
		if negative[name] {
			if _, err := os.Stat(strings.TrimSuffix(body, ".gno") + ".severity"); err == nil {
				t.Errorf("%s is a negative fixture but has a severity file", name)
			}
			continue
		}
		attacks++
		sevPath := strings.TrimSuffix(body, ".gno") + ".severity"
		b, err := os.ReadFile(sevPath)
		if err != nil {
			t.Errorf("%s has no %s: add one with HIGH and requires:", name, filepath.Base(sevPath))
			continue
		}
		lines := strings.Split(strings.TrimSpace(string(b)), "\n")
		if len(lines) == 0 || strings.TrimSpace(lines[0]) != "HIGH" {
			t.Errorf("%s: expected severity must be HIGH, got %q", name, lines[0])
		}
		hasReq := false
		for _, l := range lines[1:] {
			if strings.HasPrefix(strings.TrimSpace(l), "requires:") {
				hasReq = true
			}
		}
		if !hasReq {
			t.Errorf("%s: severity file has no requires: line, so a HIGH from an unrelated rule would pass", name)
		}
	}
	if attacks < 10 {
		t.Fatalf("red-team corpus has %d attacks, want at least 10", attacks)
	}
	sevs, err := filepath.Glob(filepath.Join(dir, "*.severity"))
	if err != nil {
		t.Fatal(err)
	}
	for _, sev := range sevs {
		body := strings.TrimSuffix(sev, ".severity") + ".gno"
		if _, err := os.Stat(body); err != nil {
			t.Errorf("%s has no attack body", filepath.Base(sev))
		}
	}
}
