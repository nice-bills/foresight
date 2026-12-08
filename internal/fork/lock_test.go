package fork

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// S6: the cold node's port and unit are shared by every checkout and by
// preview, watch, predict and fork.sh. The claim is machine-wide and keyed by
// port, so a second clone cannot Reset the first one's node. It is
// kernel-backed, so a killed run never wedges it.
func TestRunLockIsExclusive(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	n := &Node{Run: filepath.Join(dir, ".cache", "fork", "run")}
	want := filepath.Join(dir, "foresight-26657.lock")
	if got := n.RunLockPath(); got != want {
		t.Fatalf("lock path %q, want %q", got, want)
	}
	release, err := n.LockRun(0)
	if err != nil {
		t.Fatal(err)
	}
	// A different checkout (its own Run dir) still contends for the same port.
	other := &Node{Run: filepath.Join(t.TempDir(), ".cache", "fork", "run")}
	if _, err := other.LockRun(0); err == nil || !strings.Contains(err.Error(), "another foresight run") {
		t.Fatalf("a second checkout's claim was granted: %v", err)
	}
	release()
	release() // safe twice: the deferred cleanup may race the cancel handler
	again, err := n.LockRun(0)
	if err != nil {
		t.Fatalf("the lock was not released: %v", err)
	}
	again()
}

// The lock is keyed by port, and the fallback path is per user.
func TestMachineLockPath(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	if got, want := MachineLockPath("http://127.0.0.1:26657"), "/run/user/1000/foresight-26657.lock"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got, want := MachineLockPath("http://127.0.0.1:26667"), "/run/user/1000/foresight-26667.lock"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	got := MachineLockPath("")
	if !strings.HasSuffix(got, fmt.Sprintf("foresight-%d-26657.lock", os.Getuid())) {
		t.Fatalf("fallback path %q", got)
	}
}

// A lock taken by another process (here: another open file description) is
// waited for, not busy-failed, when a wait is asked for.
func TestRunLockWaits(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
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
