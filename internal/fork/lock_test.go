package fork

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// B4: the cold node's port and unit are shared by preview, watch and predict.
// The claim is kernel-backed, so a killed run never wedges it, and a second
// run is refused rather than allowed to Reset the first one's node.
func TestRunLockIsExclusive(t *testing.T) {
	n := &Node{Run: filepath.Join(t.TempDir(), ".cache", "fork", "run")}
	if got, want := n.RunLockPath(), filepath.Join(filepath.Dir(n.Run), "run.lock"); got != want {
		t.Fatalf("lock path %q, want %q", got, want)
	}
	release, err := n.LockRun(0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.LockRun(0); err == nil || !strings.Contains(err.Error(), "another foresight run") {
		t.Fatalf("a second claim was granted: %v", err)
	}
	release()
	release() // safe twice: the deferred cleanup may race the cancel handler
	again, err := n.LockRun(0)
	if err != nil {
		t.Fatalf("the lock was not released: %v", err)
	}
	again()
}

// A lock taken by another process (here: another open file description) is
// waited for, not busy-failed, when a wait is asked for.
func TestRunLockWaits(t *testing.T) {
	n := &Node{Run: filepath.Join(t.TempDir(), "run")}
	held, err := n.LockRun(0)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan func(), 1)
	go func() {
		l, err := n.LockRun(5 * time.Second)
		if err != nil {
			panic(err)
		}
		done <- l
	}()
	select {
	case <-done:
		t.Fatal("the second claim did not wait")
	case <-time.After(100 * time.Millisecond):
	}
	held()
	(<-done)()
}
