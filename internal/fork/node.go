package fork

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/nice-bills/foresight/internal/rpc"
)

// Node is one throw-away copy of the forked chain.
type Node struct {
	Root     string // repo root
	Base     string // pristine data dir (built by scripts/fork.sh)
	Run      string // working copy
	Genesis  string
	Bin      string // gnoland binary
	Unit     string // systemd --user unit name
	RPC      string
	Log      string
	LogLevel string // "warn" (default) or "info"; info is for bench_preview.sh
}

// Default returns the repo's standard layout.
func Default(root string) *Node {
	f := filepath.Join(root, ".cache/fork")
	return &Node{
		Root: root, Base: filepath.Join(f, "base"), Run: filepath.Join(f, "run"),
		Genesis: filepath.Join(f, "genesis_full.json"), Bin: filepath.Join(root, "bin/fsnode"),
		Unit: "foresight-preview", RPC: "http://127.0.0.1:26657", Log: filepath.Join(f, "preview-node.log"),
		LogLevel: os.Getenv("FORESIGHT_NODE_LOG"),
	}
}


// Reset replaces the working copy with the pristine base (copy-on-write).
func (n *Node) Reset() error {
	n.Stop()
	if err := os.RemoveAll(n.Run); err != nil {
		return err
	}
	if out, err := exec.Command("cp", "-a", "--reflink=auto", n.Base, n.Run).CombinedOutput(); err != nil {
		return fmt.Errorf("copy base: %v: %s", err, out)
	}
	return nil
}

// Start launches the node as a systemd user unit and waits for blocks.
func (n *Node) Start(timeout time.Duration) error {
	gnoroot := filepath.Join(n.Root, ".cache/gno")
	_ = exec.Command("systemctl", "--user", "reset-failed", n.Unit).Run()
	cmd := exec.Command("systemd-run", "--user", "--unit="+n.Unit, "--collect",
		"--setenv=GOMAXPROCS=3", "--setenv=GNOROOT="+gnoroot,
		"-p", "StandardOutput=append:"+n.Log, "-p", "StandardError=append:"+n.Log,
		n.Bin, "start", "-data-dir", n.Run, "-genesis", n.Genesis,
		"-skip-genesis-sig-verification", "-skip-failing-genesis-txs", "-log-level", n.logLevel(), "-log-format", "console")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("start node: %v: %s", err, out)
	}
	c := rpc.New(n.RPC)
	deadline := time.Now().Add(timeout)
	var first int64 = -1
	for time.Now().Before(deadline) {
		if h, _, err := c.Height(); err == nil {
			if first < 0 {
				first = h
			} else if h > first {
				return nil // making blocks
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("node did not start making blocks within %s (see %s)", timeout, n.Log)
}

// logLevel is "warn" unless the caller asked for something else. Info is only
// useful for bench_preview.sh, which reads the startup marks from the log.
func (n *Node) logLevel() string {
	if n.LogLevel != "" {
		return n.LogLevel
	}
	return "warn"
}

// Stop stops the node (no error if it is not running).
func (n *Node) Stop() {
	_ = exec.Command("systemctl", "--user", "stop", n.Unit).Run()
}
