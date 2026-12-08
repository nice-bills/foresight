package fork

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// RunLock is the exclusive claim on the shared cold node (port 26657 and the
// foresight-preview unit). Every cold run — a proposal preview, a preview of an
// arbitrary tx, the watcher's previews, predict-run.sh, preview.sh — must hold
// it, or a second run's Reset stops and deletes the first run's node mid-run,
// and both then read whatever chain holds the port.
type RunLock struct {
	f    *os.File
	path string
}

// AcquireRunLock waits up to wait for the lock (0 means fail at once) and
// returns it. The file holds the pid of the current holder for operators; the
// kernel flock is the authority, so a killed process never wedges it.
func AcquireRunLock(path string, wait time.Duration) (*RunLock, error) {
	if path == "" {
		return nil, errors.New("fork: empty run lock path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			f.Close()
			return nil, fmt.Errorf("fork: lock %s: %w", path, err)
		}
		if wait <= 0 || time.Now().After(deadline) {
			f.Close()
			return nil, fmt.Errorf("another foresight run holds %s; wait for it to finish (or stop its unit/process) and retry", path)
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Display only: the holder pid helps an operator see who to wait for.
	_ = f.Truncate(0)
	_, _ = f.WriteAt([]byte(fmt.Sprintf("%d\n", os.Getpid())), 0)
	return &RunLock{f: f, path: path}, nil
}

// Release drops the lock. It is safe to call twice.
func (l *RunLock) Release() {
	if l == nil || l.f == nil {
		return
	}
	_ = syscall.Flock(int(l.f.Fd()), syscall.LOCK_UN)
	_ = l.f.Close()
	l.f = nil
}

// RunLockPath is the machine-wide lock file that guards the cold node's port
// and unit. It is keyed by port, not kept beside this checkout's data dir:
// every clone uses the unit foresight-preview and port 26657, so a per-clone
// lock let clone B's Reset stop clone A's node mid-run (S6 in
// docs/review-opus-2.md).
func (n *Node) RunLockPath() string {
	return MachineLockPath(n.RPCURL())
}

// MachineLockPath is the one claim for a cold node's RPC endpoint, shared by
// every checkout and by the shell scripts (scripts/env.sh has the same rule).
// XDG_RUNTIME_DIR is per user and cleared at logout; the fallback includes the
// uid so two users do not share a /tmp file.
func MachineLockPath(rpcURL string) string {
	port := "26657"
	if u, err := url.Parse(rpcURL); err == nil && u.Port() != "" {
		port = u.Port()
	}
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "foresight-"+port+".lock")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("foresight-%d-%s.lock", os.Getuid(), port))
}

// LockRun takes the exclusive cold-node claim for this node. Warm nodes run on
// their own ports and never call it. The returned func releases the lock.
func (n *Node) LockRun(wait time.Duration) (func(), error) {
	l, err := AcquireRunLock(n.RunLockPath(), wait)
	if err != nil {
		return nil, err
	}
	return l.Release, nil
}
