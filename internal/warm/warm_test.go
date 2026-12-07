package warm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// fakeStarter counts starts and stops and can block, so a test can hold a
// refill open and watch a second Acquire wait.
type fakeStarter struct {
	mu      sync.Mutex
	started int
	stopped int
	delay   time.Duration
	fail    error
	ports   []string
}

func (f *fakeStarter) Start(ctx context.Context, s *Slot) error {
	f.mu.Lock()
	delay := f.delay
	f.mu.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.started++
	f.ports = append(f.ports, s.Meta.RPC)
	s.Meta.Height = 1910638
	return nil
}

func (f *fakeStarter) Stop(s *Slot) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped++
}

func (f *fakeStarter) counts() (started, stopped int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.started, f.stopped
}

// fakeCopier makes the run dir, like the real copy does, so Stop/RemoveAll
// paths are exercised.
type fakeCopier struct {
	mu    sync.Mutex
	calls []string
}

func (c *fakeCopier) Copy(base, dst string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, dst)
	return os.MkdirAll(dst, 0o755)
}

func (c *fakeCopier) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.calls)
}

var errTest = errors.New("boom")

// baseDir is a pool base that exists, as New requires.
func baseDir(t *testing.T) string {
	t.Helper()
	b := filepath.Join(t.TempDir(), "base")
	if err := os.MkdirAll(b, 0o755); err != nil {
		t.Fatal(err)
	}
	return b
}

type harness struct {
	pool    *Pool
	starter *fakeStarter
	copier  *fakeCopier
	spawned []int
	root    string
}

func newHarness(t *testing.T, size int, starter *fakeStarter) *harness {
	t.Helper()
	h := &harness{starter: starter, copier: &fakeCopier{}, root: t.TempDir()}
	p, err := New(Options{
		Root:    filepath.Join(h.root, "warm"),
		Base:    baseDir(t),
		Size:    size,
		Starter: starter,
		Copier:  h.copier,
		Poll:    10 * time.Millisecond,
		SpawnRefill: func(slot int) error {
			h.spawned = append(h.spawned, slot)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	h.pool = p
	return h
}

func TestAcquireStartsOnceThenLeases(t *testing.T) {
	h := newHarness(t, 1, &fakeStarter{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	l, err := h.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if h.copier.count() != 1 {
		t.Fatalf("copies = %d, want 1", h.copier.count())
	}
	if started, _ := h.starter.counts(); started != 1 {
		t.Fatalf("starts = %d, want 1", started)
	}
	if l.Remote() != "127.0.0.1:26667" {
		t.Fatalf("remote = %q", l.Remote())
	}
	// The lease holds the slot lock: a second Acquire must not get that node.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel2()
	if _, err := h.pool.Acquire(ctx2); err == nil {
		t.Fatal("a busy slot was handed out twice")
	}

	l.Release(true)
	if len(h.spawned) != 1 || h.spawned[0] != 0 {
		t.Fatalf("refill not queued: %v", h.spawned)
	}
	if _, err := os.Stat(l.Slot.RunDir()); !os.IsNotExist(err) {
		t.Fatalf("run dir survived release: %v", err)
	}
	// A released slot is empty on disk, so an operator can see it.
	ms, err := h.pool.Status()
	if err != nil || ms[0].State != Empty {
		t.Fatalf("status after release: %+v %v", ms, err)
	}
}

func TestAcquireWaitsForInFlightRefill(t *testing.T) {
	h := newHarness(t, 1, &fakeStarter{delay: 300 * time.Millisecond})

	// One process (the pool) refills in the background and holds the lock.
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		s, ok, err := h.pool.lockTry(0)
		if err != nil || !ok {
			done <- errors.New("could not lock slot")
			return
		}
		close(started)
		err = h.pool.refillLocked(context.Background(), s)
		s.unlock()
		done <- err
	}()
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	t0 := time.Now()
	l, err := h.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// It waited for the background refill instead of starting a second node.
	if got := time.Since(t0); got < 250*time.Millisecond {
		t.Fatalf("Acquire returned before the refill finished (%s)", got)
	}
	if started, _ := h.starter.counts(); started != 1 {
		t.Fatalf("starts = %d, want 1 (duplicate refill)", started)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	l.Release(false)
	if len(h.spawned) != 0 {
		t.Fatalf("refill queued despite Release(false): %v", h.spawned)
	}
}

func TestAcquireDiscardsStaleBusySlot(t *testing.T) {
	starter := &fakeStarter{}
	h := newHarness(t, 1, starter)

	// A preview died mid-run: state says Busy, but no process holds the lock
	// and the run dir holds its writes.
	s, ok, err := h.pool.lockTry(0)
	if err != nil || !ok {
		t.Fatal(err)
	}
	s.Meta = Meta{State: Busy, RPC: "127.0.0.1:26667"}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.RunDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	s.unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	l, err := h.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release(false)
	if h.copier.count() != 1 {
		t.Fatalf("copies = %d, want 1 (stale state must be replaced)", h.copier.count())
	}
	if stopped, _ := starter.counts(); stopped != 1 {
		t.Fatalf("stale node was not stopped (%d)", stopped)
	}
}

func TestRefillIsIdempotentWhenReady(t *testing.T) {
	h := newHarness(t, 1, &fakeStarter{})
	ctx := context.Background()
	if err := h.pool.Refill(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if err := h.pool.Refill(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if h.copier.count() != 1 {
		t.Fatalf("copies = %d, want 1", h.copier.count())
	}
	if started, _ := h.starter.counts(); started != 1 {
		t.Fatalf("starts = %d, want 1", started)
	}
}

func TestRefillOutOfRange(t *testing.T) {
	h := newHarness(t, 1, &fakeStarter{})
	if err := h.pool.Refill(context.Background(), 1); err == nil {
		t.Fatal("wanted an error for slot 1 of a size-1 pool")
	}
}

func TestStartFailureLeavesSlotEmpty(t *testing.T) {
	starter := &fakeStarter{fail: errTest}
	h := newHarness(t, 1, starter)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := h.pool.Acquire(ctx); err == nil || !errors.Is(err, errTest) {
		t.Fatalf("err = %v, want %v", err, errTest)
	}
	ms, err := h.pool.Status()
	if err != nil || ms[0].State != Empty {
		t.Fatalf("status after failed start: %+v %v", ms, err)
	}
}

func TestTwoSlotsGetDifferentPorts(t *testing.T) {
	h := newHarness(t, 2, &fakeStarter{})
	var leases []*Lease
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		l, err := h.pool.Acquire(ctx)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		leases = append(leases, l)
	}
	if leases[0].Remote() == leases[1].Remote() {
		t.Fatalf("both leases got %s", leases[0].Remote())
	}
	for _, l := range leases {
		l.Release(false)
	}
}

func TestDownStopsAndClears(t *testing.T) {
	h := newHarness(t, 1, &fakeStarter{})
	ctx := context.Background()
	if err := h.pool.Refill(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if err := h.pool.Down(); err != nil {
		t.Fatal(err)
	}
	if stopped, _ := h.starter.counts(); stopped == 0 {
		t.Fatal("Down did not stop the node")
	}
	ms, err := h.pool.Status()
	if err != nil || ms[0].State != Empty {
		t.Fatalf("status after down: %+v %v", ms, err)
	}
}

// A lock file left behind by a killed process must not wedge the pool: the
// kernel drops the flock, so the slot is refillable again.
func TestDeadLockHolderDoesNotWedge(t *testing.T) {
	h := newHarness(t, 1, &fakeStarter{})
	s, ok, err := h.pool.lockTry(0)
	if err != nil || !ok {
		t.Fatal(err)
	}
	s.Meta = Meta{State: Starting, RPC: "127.0.0.1:26667"}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	// Simulate the holder dying: release the kernel lock without cleaning up.
	s.unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	l, err := h.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	l.Release(false)
}
