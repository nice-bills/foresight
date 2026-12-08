package warm

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/nice-bills/foresight/internal/fork"
	"github.com/nice-bills/foresight/internal/rpc"
)

// Layout is the real on-disk layout of a pool.
type Layout struct {
	Root     string // .cache/fork/warm
	RepoRoot string // repo root (GNOROOT lives under it)
	Base     string // .cache/fork/base
	Genesis  string // .cache/fork/genesis_full.json
	Bin      string // bin/fsnode
	LogBin   string // bin/foresight (for detached refills)
}

// DefaultLayout is the repo's standard warm-pool layout.
func DefaultLayout(root string) Layout {
	f := filepath.Join(root, ".cache/fork")
	return Layout{
		Root:     filepath.Join(f, "warm"),
		RepoRoot: root,
		Base:     filepath.Join(f, "base"),
		Genesis:  filepath.Join(f, "genesis_full.json"),
		Bin:      filepath.Join(root, "bin/fsnode"),
		LogBin:   filepath.Join(root, "bin/foresight"),
	}
}

// NodeStarter starts pool nodes as per-slot systemd user units. It is the
// production Starter: the pool only ever touches foresight-warm-<n>, never the
// cold path's foresight-preview unit.
type NodeStarter struct {
	Layout     Layout
	FastBlocks bool          // skip_timeout_commit + 100ms commit/propose
	Timeout    time.Duration // readiness timeout, default 90s
}

// Start configures and starts the node on the slot's copy (the pool does the
// copy), then waits for RPC and a new block.
func (s NodeStarter) Start(ctx context.Context, sl *Slot) error {
	rpcAddr, p2pAddr, _ := fork.SlotAddresses(sl.ID)
	sl.Meta.Moniker = fork.NewMoniker(sl.Unit())
	n := &fork.Node{
		Root:    s.Layout.RepoRoot, // for GNOROOT, i.e. .cache/gno
		Base:    s.Layout.Base,
		Run:     sl.RunDir(),
		Genesis: s.Layout.Genesis,
		Bin:     s.Layout.Bin,
		Unit:    sl.Unit(),
		RPC:     "http://" + rpcAddr,
		Log:     sl.LogPath(),
		Name:    sl.Meta.Moniker,
	}
	if err := n.Configure(fork.NodeConfig{
		RPCAddr: rpcAddr, P2PAddr: p2pAddr,
		FastBlocks: s.FastBlocks,
	}); err != nil {
		return err
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	// fork.Node.Start bounds itself with timeout; ctx can stop it earlier.
	done := make(chan error, 1)
	go func() { done <- n.Start(timeout) }()
	select {
	case err := <-done:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		n.Stop()
		return ctx.Err()
	}
	if h, _, err := rpc.New(n.RPCURL()).Height(); err == nil {
		sl.Meta.Height = h
	}
	return nil
}

// Stop stops the slot's unit.
func (s NodeStarter) Stop(sl *Slot) {
	(&fork.Node{Unit: sl.Unit()}).Stop()
}

// ReflinkCopy is the production Copier: a copy-on-write copy of the base
// (0.1s for the 153MB fork on btrfs).
func ReflinkCopy(base, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := exec.Command("cp", "-a", "--reflink=auto", base, dst).CombinedOutput()
	if err != nil {
		return fmt.Errorf("cp base: %v: %s", err, out)
	}
	return nil
}

// CopierFunc adapts a function to Copier.
type CopierFunc func(base, dst string) error

// Copy implements Copier.
func (f CopierFunc) Copy(base, dst string) error { return f(base, dst) }

// Spawner re-execs this binary to refill a slot in the background. The child is
// a systemd user unit, so it survives the preview process that released the
// slot:
//
//	systemd-run --user --unit=foresight-warm-refill-<n> --collect \
//	  bin/foresight warm refill -slot <n> -root <root>
type Spawner struct {
	Bin  string // bin/foresight
	Root string // repo root
	Size int    // pool size, so the child validates the slot the same way
}

// Spawn queues the refill. A failure is reported but never fatal to a preview:
// the note is already written.
func (sp Spawner) Spawn(slot int) error {
	if sp.Bin == "" {
		return fmt.Errorf("warm: no foresight binary for refill")
	}
	size := sp.Size
	if size <= 0 {
		size = 1
	}
	unit := fmt.Sprintf("foresight-warm-refill-%d", slot)
	_ = exec.Command("systemctl", "--user", "reset-failed", unit).Run()
	cmd := exec.Command("systemd-run", "--user", "--unit="+unit, "--collect",
		"-p", "Nice=10", "-p", "StandardOutput=journal", "-p", "StandardError=journal",
		sp.Bin, "warm", "refill", "-slot", fmt.Sprint(slot), "-size", fmt.Sprint(size), "-root", sp.Root)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("queue refill: %v: %s", err, out)
	}
	return nil
}

// NewDefault builds the production pool for a repo root.
func NewDefault(root string, size int, fastBlocks bool, log func(string, ...any)) (*Pool, error) {
	l := DefaultLayout(root)
	// The refill child is this very binary, wherever it was built.
	self, err := os.Executable()
	if err != nil {
		self = l.LogBin
	}
	return New(Options{
		Root:        l.Root,
		Base:        l.Base,
		Size:        size,
		Starter:     NodeStarter{Layout: l, FastBlocks: fastBlocks},
		Copier:      CopierFunc(ReflinkCopy),
		Log:         log,
		SpawnRefill: Spawner{Bin: self, Root: root, Size: size}.Spawn,
	})
}
