// Package warm keeps node copies of the fork base state already started, so a
// preview does not pay the node's startup cost (21-24s of CPU-bound state load
// plus consensus start-up) on every run. See docs/fast-preview.md.
//
// One preview owns one slot for its whole run: the node is started on a fresh
// reflink copy of the base by a refill, handed out as a lease, and destroyed
// after use. Nothing is rolled back and no preview ever sees another one's
// writes, so a note sees exactly the same state as the cold path; the only
// difference is that the node was started before the request arrived.
//
// Slots coordinate through the filesystem only (a flock per slot plus a small
// state file), never through a daemon:
//
//	warm/0/lock       flock target; held for the whole lease or refill
//	warm/0/slot.json  state, port, height (display only)
//	warm/0/run/       node data dir (reflink copy of base)
//	warm/0/node.log   the node's own log
//
// A process that dies leaves neither a stuck lease nor a stuck refill: the
// kernel drops the flock, and the next Acquire reuses the slot.
package warm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/nice-bills/foresight/internal/fork"
	"github.com/nice-bills/foresight/internal/rpc"
)

// State of one slot, as recorded in slot.json. It is informational: the flock
// is the authority on whether the slot is free.
type State string

const (
	Empty    State = "empty"    // no node; needs a refill
	Starting State = "starting" // a refill is starting the node
	Ready    State = "ready"    // node up, never used
	Busy     State = "busy"     // leased to a preview
)

const layoutVersion = 2

// Meta is the slot.json payload.
type Meta struct {
	State   State  `json:"state"`
	RPC     string `json:"rpc,omitempty"`     // host:port
	Moniker string `json:"moniker,omitempty"` // identity the node must report back
	PID     int    `json:"pid,omitempty"`     // node process, display only
	Height  int64  `json:"height,omitempty"`  // height at hand-out, display only
	Since   string `json:"since,omitempty"`   // RFC3339, display only
	Base    string `json:"base,omitempty"`    // identity of the base the node was started on
	Version int    `json:"version"`           // layout version
}

// Starter starts and stops the node for a slot. The real implementation drives
// fork.Node; tests pass a fake.
type Starter interface {
	// Start must return only when the node answers RPC and has produced a
	// block, or with an error. It runs on the fresh copy in slot.RunDir().
	Start(ctx context.Context, s *Slot) error
	// Stop must be safe to call when nothing is running.
	Stop(s *Slot)
}

// Copier makes the working copy of the base for a slot. The real one is
// `cp -a --reflink=auto` (0.1s on btrfs); tests pass a fake.
type Copier interface {
	Copy(base, dst string) error
}

// Options configures a Pool.
type Options struct {
	Root    string  // pool dir, e.g. .cache/fork/warm
	Base    string  // pristine data dir, e.g. .cache/fork/base
	Size    int     // how many slots; 1 by default (one node is ~2GB peak)
	Starter Starter // required
	Copier  Copier  // required
	Log     func(format string, a ...any)

	// SpawnRefill starts a detached process that refills slot i. The real one
	// re-execs `foresight warm refill` so the refill outlives the preview that
	// released the slot. Nil disables background refills (the next Acquire
	// then pays the start).
	SpawnRefill func(slot int) error

	// BaseID identifies the base state a slot was filled from. A slot whose
	// Base no longer matches is discarded and refilled, so a node started
	// before `fork.sh --refresh` never serves the old base. Default: the base
	// directory's mtime (a rebuild replaces the directory).
	BaseID func() (string, error)

	// Probe verifies that a slot marked Ready still serves the node the pool
	// started. Default: /status must answer with the slot's moniker. A slot
	// that fails is stopped and refilled instead of handed to a preview.
	Probe func(s *Slot) error

	Poll time.Duration // readiness poll, default 250ms
	Now  func() time.Time
}

func (o *Options) setDefaults() {
	if o.Size <= 0 {
		o.Size = 1
	}
	if o.Poll <= 0 {
		o.Poll = 250 * time.Millisecond
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = func(string, ...any) {}
	}
	if o.BaseID == nil {
		base := o.Base
		o.BaseID = func() (string, error) {
			st, err := os.Stat(base)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d", st.ModTime().UnixNano()), nil
		}
	}
	if o.Probe == nil {
		o.Probe = probeNode
	}
}

// probeNode is the default Probe: the slot must answer /status as the node
// this pool started for it. slot.json alone is not trusted: a node killed
// while idle (OOM on a small box) still reads Ready.
func probeNode(s *Slot) error {
	c := rpc.New(s.URL())
	c.HTTP.Timeout = 2 * time.Second
	st, err := c.Status()
	if err != nil {
		return fmt.Errorf("slot %d does not answer: %w", s.ID, err)
	}
	if want := s.Moniker(); st.Moniker != want {
		return fmt.Errorf("slot %d answers as node %q, not %q", s.ID, st.Moniker, want)
	}
	if st.Height <= 0 {
		// A node that answers /status but has no block cannot serve a preview
		// (a stuck or half-initialised process).
		return fmt.Errorf("slot %d reports height %d", s.ID, st.Height)
	}
	return nil
}

// Pool is the set of slots.
type Pool struct {
	opts Options
}

// New validates the pool layout. It does not start anything.
func New(o Options) (*Pool, error) {
	o.setDefaults()
	if o.Root == "" || o.Base == "" {
		return nil, errors.New("warm: Root and Base are required")
	}
	if o.Starter == nil || o.Copier == nil {
		return nil, errors.New("warm: Starter and Copier are required")
	}
	if st, err := os.Stat(o.Base); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("warm: base dir %s: %v", o.Base, err)
	}
	if err := os.MkdirAll(o.Root, 0o755); err != nil {
		return nil, err
	}
	return &Pool{opts: o}, nil
}

// Slot is one pool slot. Only the holder of its flock may touch its files.
type Slot struct {
	ID   int
	Pool *Pool
	Meta Meta

	file *os.File // lock file, open while the flock is held
}

func (p *Pool) slotDir(i int) string   { return filepath.Join(p.opts.Root, fmt.Sprintf("%d", i)) }
func (p *Pool) statePath(i int) string { return filepath.Join(p.slotDir(i), "slot.json") }

// RunDir is the node data dir for the slot.
func (s *Slot) RunDir() string  { return filepath.Join(s.Pool.slotDir(s.ID), "run") }
func (s *Slot) LogPath() string { return filepath.Join(s.Pool.slotDir(s.ID), "node.log") }
func (s *Slot) Unit() string    { return fmt.Sprintf("foresight-warm-%d", s.ID) }
func (s *Slot) RPC() string     { return s.Meta.RPC }

// Moniker is the identity the node this slot starts must report back. The
// nonce is recorded when the node starts, so a restart under the same unit is
// not mistaken for the previous process; a slot without one (written by an
// older layout, which load() discards) falls back to the unit name.
func (s *Slot) Moniker() string {
	if s.Meta.Moniker != "" {
		return s.Meta.Moniker
	}
	return fork.MonikerFor(s.Unit())
}

// URL is the slot node's JSON-RPC endpoint.
func (s *Slot) URL() string {
	if s.Meta.RPC == "" {
		return ""
	}
	return "http://" + s.Meta.RPC
}

// lockTry takes the slot's flock without waiting. ok is false when another
// process holds it (a refill or a live lease). The lock is machine-wide and
// keyed by the slot's port, not kept in this checkout's pool dir: every clone
// uses the same slot ports and unit names (S6).
func (p *Pool) lockTry(i int) (s *Slot, ok bool, err error) {
	dir := p.slotDir(i)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, false, err
	}
	rpcAddr, _, _ := fork.SlotAddresses(i)
	path := fork.MachineLockPath("http://" + rpcAddr)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, false, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("warm: lock slot %d (%s): %w", i, path, err)
	}
	s = &Slot{ID: i, Pool: p, file: f}
	if err := s.load(); err != nil {
		s.unlock()
		return nil, false, err
	}
	return s, true, nil
}

func (s *Slot) load() error {
	b, err := os.ReadFile(s.Pool.statePath(s.ID))
	if errors.Is(err, os.ErrNotExist) {
		s.Meta = Meta{State: Empty, Version: layoutVersion}
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &s.Meta); err != nil || s.Meta.Version != layoutVersion {
		// A state file from an older layout (or a half-written one) is not
		// trusted: the safe reading is "empty", and the leftover node is
		// stopped on the next refill.
		s.Meta = Meta{State: Empty, Version: layoutVersion}
	}
	return nil
}

func (s *Slot) save() error {
	s.Meta.Version = layoutVersion
	s.Meta.Since = s.Pool.opts.Now().UTC().Format(time.RFC3339)
	b, err := json.MarshalIndent(s.Meta, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.Pool.statePath(s.ID) + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.Pool.statePath(s.ID))
}

func (s *Slot) unlock() {
	if s.file != nil {
		_ = syscall.Flock(int(s.file.Fd()), syscall.LOCK_UN)
		_ = s.file.Close()
		s.file = nil
	}
}

// stop discards the node and its copy, leaving the slot empty. Caller holds
// the lock.
func (s *Slot) stop() {
	s.Pool.opts.Starter.Stop(s)
	_ = os.RemoveAll(s.RunDir())
	s.Meta = Meta{State: Empty, Version: layoutVersion}
	_ = s.save()
}

// Lease is a ready node handed to one preview. Release must be called.
type Lease struct {
	Slot *Slot
}

// URL is the node's JSON-RPC endpoint.
func (l *Lease) URL() string { return l.Slot.URL() }

// Remote is host:port, for gnokey's -remote.
func (l *Lease) Remote() string { return l.Slot.RPC() }

// Release destroys the node: the preview wrote to its state, so that copy can
// never be handed out again. With refill it also queues a background refill so
// the next preview finds a warm node; that request survives this process
// because SpawnRefill detaches.
func (l *Lease) Release(refill bool) {
	if l == nil || l.Slot == nil {
		return
	}
	s := l.Slot
	s.stop()
	s.unlock()
	if !refill || s.Pool.opts.SpawnRefill == nil {
		return
	}
	if err := s.Pool.opts.SpawnRefill(s.ID); err != nil {
		s.Pool.opts.Log("warm: refill slot %d: %v", s.ID, err)
	}
}

// Acquire hands out a ready node, waiting up to ctx for one to become ready.
// With no refill in flight it refills the first free slot itself, so the first
// preview after a pool is empty pays one node start (21s) and later ones do
// not. Refills are never duplicated: only the slot's lock holder copies or
// starts anything.
func (p *Pool) Acquire(ctx context.Context) (*Lease, error) {
	for {
		if l, err := p.tryAcquire(); err != nil || l != nil {
			return l, err
		}
		s, err := p.claim()
		if err != nil {
			return nil, err
		}
		if s != nil {
			err := p.refillLocked(ctx, s)
			s.unlock()
			if err != nil {
				return nil, err
			}
			continue // the slot is ready; lease it on the next pass
		}
		// Every slot is locked: a preview owns it or a refill is running.
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("warm: no node ready: %w", ctx.Err())
		case <-time.After(p.opts.Poll):
		}
	}
}

// tryAcquire returns a lease from a ready slot, or nil when none is ready.
// Slots that are not ready are left untouched: a refill discards them safely
// under the same lock.
func (p *Pool) tryAcquire() (*Lease, error) {
	for i := 0; i < p.opts.Size; i++ {
		s, ok, err := p.lockTry(i)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if s.Meta.State != Ready {
			s.unlock()
			continue
		}
		if err := p.slotReady(s); err != nil {
			// The state file said "ready" but the node is dead or was started
			// on a different base. Discard it; the claim pass refills below.
			p.opts.Log("warm: discarding slot %d: %v", s.ID, err)
			s.stop()
			s.unlock()
			continue
		}
		s.Meta.State = Busy
		if err := s.save(); err != nil {
			s.unlock()
			return nil, err
		}
		return &Lease{Slot: s}, nil
	}
	return nil, nil
}

// claim locks a slot that needs a refill: a free slot that is not already
// ready. It returns nil when every slot is held by a live lease or refill.
func (p *Pool) claim() (*Slot, error) {
	for i := 0; i < p.opts.Size; i++ {
		s, ok, err := p.lockTry(i)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if s.Meta.State == Ready {
			// Raced with a refill that just finished: leave it for the lease
			// pass and try another slot.
			s.unlock()
			continue
		}
		return s, nil
	}
	return nil, nil
}

// slotReady checks a Ready slot before it is handed out: it must have been
// filled from the current base and its node must still answer as this slot's
// process. Both checks exist because slot.json is written by a previous
// process and is not evidence that anything is running.
func (p *Pool) slotReady(s *Slot) error {
	id, err := p.opts.BaseID()
	if err != nil {
		return fmt.Errorf("base identity: %w", err)
	}
	if s.Meta.Base != id {
		return fmt.Errorf("started on base %q, pool base is %q", s.Meta.Base, id)
	}
	return p.opts.Probe(s)
}

// refillLocked makes slot s ready: stop leftovers, copy the base, start the
// node. Caller holds the lock; the caller also unlocks it.
func (p *Pool) refillLocked(ctx context.Context, s *Slot) error {
	if s.Meta.State == Ready && p.slotReady(s) == nil {
		return nil
	}
	rpcAddr, _, _ := fork.SlotAddresses(s.ID)
	s.Meta = Meta{State: Starting, RPC: rpcAddr}
	if err := s.save(); err != nil {
		return err
	}
	p.opts.Starter.Stop(s) // a half-started node from a killed refill
	if err := os.RemoveAll(s.RunDir()); err != nil {
		return err
	}
	p.opts.Log("warm: refilling slot %d", s.ID)
	// Read the base identity BEFORE the copy (N8): a fork.sh --refresh between
	// the copy and the start would otherwise tag an old-base node with the new
	// id, and every later lease would trust it. Read first, so the mismatch is
	// detected by slotReady instead.
	baseID, err := p.opts.BaseID()
	if err != nil {
		s.stop()
		return fmt.Errorf("warm: base identity: %w", err)
	}
	if err := p.opts.Copier.Copy(p.opts.Base, s.RunDir()); err != nil {
		s.stop()
		return fmt.Errorf("warm: copy base: %w", err)
	}
	if err := p.opts.Starter.Start(ctx, s); err != nil {
		s.stop()
		return fmt.Errorf("warm: start slot %d: %w", s.ID, err)
	}
	s.Meta.State = Ready
	s.Meta.Base = baseID
	return s.save()
}

// Refill fills one slot, then exits. It is the body of the detached
// `foresight warm refill` process that a released lease spawns.
func (p *Pool) Refill(ctx context.Context, slot int) error {
	if slot < 0 || slot >= p.opts.Size {
		return fmt.Errorf("warm: slot %d out of range (size %d)", slot, p.opts.Size)
	}
	s, ok, err := p.lockTry(slot)
	if err != nil {
		return err
	}
	if !ok {
		return nil // a lease or another refill owns it; nothing to do
	}
	defer s.unlock()
	if s.Meta.State == Ready && p.slotReady(s) == nil {
		return nil
	}
	return p.refillLocked(ctx, s)
}

// Status reads the slots without taking any lock. It is for operators only:
// the state file is written by whoever holds the lock, so a crashed preview
// still reads as Busy until the next Acquire reclaims the slot.
func (p *Pool) Status() ([]Meta, error) {
	out := make([]Meta, p.opts.Size)
	for i := range out {
		var m Meta
		b, err := os.ReadFile(p.statePath(i))
		switch {
		case errors.Is(err, os.ErrNotExist):
			m = Meta{State: Empty}
		case err != nil:
			return nil, err
		default:
			if json.Unmarshal(b, &m) != nil || m.Version != layoutVersion {
				m = Meta{State: Empty}
			}
		}
		out[i] = m
	}
	return out, nil
}

// Down stops every slot and removes its copy. It waits up to 30s per slot for
// a live lease to finish: run it when no preview is running.
func (p *Pool) Down() error {
	var firstErr error
	for i := 0; i < p.opts.Size; i++ {
		deadline := time.Now().Add(30 * time.Second)
		for {
			s, ok, err := p.lockTry(i)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				break
			}
			if ok {
				s.stop()
				s.unlock()
				break
			}
			if time.Now().After(deadline) {
				if firstErr == nil {
					firstErr = fmt.Errorf("warm: slot %d is still leased", i)
				}
				break
			}
			time.Sleep(p.opts.Poll)
		}
	}
	return firstErr
}
