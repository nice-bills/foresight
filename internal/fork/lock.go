package fork

import (
	"errors"
	"fmt"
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

// RunLockPath is the lock file that guards n.Run's port and unit. Cold nodes
// keep their data dir at <fork dir>/run, so the lock sits next to it.
func (n *Node) RunLockPath() string {
	if n.Run == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(filepath.Clean(n.Run)), "run.lock")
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
