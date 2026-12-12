package fork

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeState(t *testing.T, base, name, content string) {
	t.Helper()
	p := filepath.Join(base, "db", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The digest is over the state files only: same bytes, same digest, whatever
// the file order or an unrelated config file says.
func TestStateDigestStableAndContentSensitive(t *testing.T) {
	base := filepath.Join(t.TempDir(), "base")
	writeState(t, base, "state.db/a.ldb", "alpha")
	writeState(t, base, "gnolang.db/b.log", "beta")

	d1, err := StateDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	if len(d1) != 64 {
		t.Fatalf("digest %q", d1)
	}
	d2, err := StateDigest(base) // cache hit
	if err != nil {
		t.Fatal(err)
	}
	if d2 != d1 {
		t.Fatalf("digest moved between runs: %q then %q", d1, d2)
	}

	// A config file (node keys) is outside db and must not change the state
	// digest.
	if err := os.MkdirAll(filepath.Join(base, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "config", "config.toml"), []byte("moniker = \"x\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if d, err := StateDigest(base); err != nil || d != d1 {
		t.Fatalf("config changed the digest: %q %v", d, err)
	}

	// Rewriting a state file changes the digest even at the same size. Move
	// the mtime explicitly so a coarse filesystem clock cannot hide it.
	writeState(t, base, "state.db/a.ldb", "ALPHA")
	future := time.Now().Add(time.Minute)
	if err := os.Chtimes(filepath.Join(base, "db", "state.db", "a.ldb"), future, future); err != nil {
		t.Fatal(err)
	}
	d3, err := StateDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	if d3 == d1 {
		t.Fatal("digest did not change with state")
	}
}

func TestStateDigestMissingDB(t *testing.T) {
	if _, err := StateDigest(filepath.Join(t.TempDir(), "no-base")); err == nil {
		t.Fatal("missing db accepted")
	}
}
