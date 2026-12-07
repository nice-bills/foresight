package fork

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultLayout(t *testing.T) {
	n := Default("/repo")
	if n.Root != "/repo" || n.RPCURL() != "http://127.0.0.1:26657" {
		t.Fatalf("%+v", n)
	}
	if n.Base != "/repo/.cache/fork/base" || n.Genesis != "/repo/.cache/fork/genesis_full.json" {
		t.Fatalf("%+v", n)
	}
	if n.Bin != "/repo/bin/fsnode" || n.Log != "/repo/.cache/fork/preview-node.log" {
		t.Fatalf("%+v", n)
	}
}

// Reset must replace the working copy with the pristine base, including on a
// second run after the copy was modified.
func TestResetCopiesBase(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base")
	run := filepath.Join(dir, "run")
	if err := os.MkdirAll(filepath.Join(base, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "sub", "state"), []byte("pristine"), 0o644); err != nil {
		t.Fatal(err)
	}
	n := &Node{Base: base, Run: run, Unit: "foresight-test-no-such-unit"}
	if err := n.Reset(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(run, "sub", "state")); err != nil || string(b) != "pristine" {
		t.Fatalf("%q %v", b, err)
	}
	if err := os.WriteFile(filepath.Join(run, "sub", "state"), []byte("dirty"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := n.Reset(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(run, "sub", "state")); string(b) != "pristine" {
		t.Fatalf("reset kept dirty state: %q", b)
	}
}

func TestResetMissingBase(t *testing.T) {
	n := &Node{Base: filepath.Join(t.TempDir(), "nope"), Run: filepath.Join(t.TempDir(), "run"),
		Unit: "foresight-test-no-such-unit"}
	if err := n.Reset(); err == nil {
		t.Fatal("a missing base must error, not leave an empty working copy")
	}
}
