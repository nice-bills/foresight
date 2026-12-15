package fork

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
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
	// Name overrides the node identity written to config.toml. Empty derives
	// it from Unit (see MonikerFor): every cold preview and warm slot unit is
	// unique, so the moniker tells this node apart from any other one.
	Name string

	// cmd, readFile and status are test seams for the systemd, /proc and RPC
	// calls. They are nil in production and fall back to the real ones.
	cmd      func(name string, args ...string) ([]byte, error)
	readFile func(path string) ([]byte, error)
	status   func() (rpc.NodeStatus, error)

	// procMu guards the direct-process fields used in containers without
	// systemd (Modal, plain Docker, CI): the launched fsnode and its wait
	// channel. They are nil in the normal systemd path.
	procMu   sync.Mutex
	proc     *exec.Cmd
	pid      int
	procDone chan struct{}
}

// Default returns the repo's standard layout. The node gets a per-run moniker:
// the unit and port are shared by every checkout, so the unit alone cannot
// prove which process answers.
func Default(root string) *Node {
	f := filepath.Join(root, ".cache/fork")
	n := &Node{
		Root: root, Base: filepath.Join(f, "base"), Run: filepath.Join(f, "run"),
		Genesis: filepath.Join(f, "genesis_full.json"), Bin: filepath.Join(root, "bin/fsnode"),
		Unit: "foresight-preview", RPC: "http://127.0.0.1:26657", Log: filepath.Join(f, "preview-node.log"),
		LogLevel: os.Getenv("FORESIGHT_NODE_LOG"),
	}
	n.Name = NewMoniker(n.Unit)
	return n
}

// NewMoniker is a unique identity for one node process: <unit>-<nonce>. Two
// checkouts (or a restarted run) use the same unit and port, so a nonce is the
// part that says "the process this run started", not merely "this unit".
func NewMoniker(unit string) string {
	return MonikerFor(unit) + "-" + nonce()
}

func nonce() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return strconv.FormatInt(time.Now().UnixNano(), 36)
}

// MonikerFor is the node identity a unit's process reports in /status (its
// config.toml "moniker"). Unit names are unique per port, so a moniker says
// "this is the node this run launched", not merely "some node answers".
func MonikerFor(unit string) string {
	if unit == "" {
		return "foresight"
	}
	return unit
}

// Moniker is the identity this node must report back.
func (n *Node) Moniker() string {
	if n.Name != "" {
		return n.Name
	}
	return MonikerFor(n.Unit)
}

// Reset replaces the working copy with the pristine base (copy-on-write).
func (n *Node) Reset() error {
	n.Stop()
	if err := os.RemoveAll(n.Run); err != nil {
		return err
	}
	// Resolve a symlinked base (the hosted Modal setup links the volume base
	// into the checkout) so cp copies the directory's contents, not the link.
	base := n.Base
	if resolved, err := filepath.EvalSymlinks(base); err == nil {
		base = resolved
	}
	if out, err := exec.Command("cp", "-a", "--reflink=auto", base, n.Run).CombinedOutput(); err != nil {
		return fmt.Errorf("copy base: %v: %s", err, out)
	}
	return nil
}

// Start launches the node as a systemd user unit and waits for blocks. It is
// StartContext with no cancellation.
func (n *Node) Start(timeout time.Duration) error {
	return n.StartContext(context.Background(), timeout)
}

// StartContext launches the node and waits for blocks, giving up early when
// ctx is cancelled (Ctrl-C must not wait 90s for a node nobody wants).
//
// It refuses to launch when the port already answers, and it does not call the
// node started until /status says it is the node this call launched: the
// expected moniker is written to the config first, the unit must be active,
// and its main process must be running on this node's data dir. Without that,
// a second preview (or a leftover backtest node) holding 26657 would make the
// whole run talk to the wrong chain and print a confident, wrong note.
func (n *Node) StartContext(ctx context.Context, timeout time.Duration) error {
	if err := n.setMoniker(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := CheckPortFree(n.RPCURL()); err != nil {
		return err
	}
	if n.useDirect() {
		return n.startDirect(ctx, timeout)
	}
	gnoroot := filepath.Join(n.Root, ".cache/gno")
	_, _ = n.run("systemctl", "--user", "reset-failed", n.Unit)
	args := []string{"--user", "--unit=" + n.Unit, "--collect",
		"--setenv=GOMAXPROCS=3", "--setenv=GNOROOT=" + gnoroot,
		"-p", "StandardOutput=append:" + n.Log, "-p", "StandardError=append:" + n.Log,
		n.Bin, "start", "-data-dir", n.Run, "-genesis", n.Genesis,
		"-skip-genesis-sig-verification", "-skip-failing-genesis-txs", "-log-level", n.logLevel(), "-log-format", "console"}
	if out, err := n.run("systemd-run", args...); err != nil {
		return fmt.Errorf("start node: %v: %s", err, out)
	}
	return n.waitOwnNode(ctx, timeout)
}

// setMoniker writes this node's identity into the working copy's config.toml.
// Run it after Reset (which brings the base's config back) and before Start.
func (n *Node) setMoniker() error {
	path := filepath.Join(n.Run, "config", "config.toml")
	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	out, err := PatchConfig(src, NodeConfig{Moniker: n.Moniker()})
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return os.WriteFile(path, out, 0o644)
}

// waitOwnNode polls until the port answers as this node and its height moves.
func (n *Node) waitOwnNode(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var first int64 = -1
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		st, err := n.nodeStatus()
		if err == nil {
			if st.Moniker != n.Moniker() {
				// Some other node owns the port. Stop only the unit this run
				// started; never touch the process that is actually serving.
				n.Stop()
				return fmt.Errorf("port %s answers as node %q, not the node this run started (%q): another node owns the port",
					n.Remote(), st.Moniker, n.Moniker())
			}
			if err := n.checkOwnProcess(); err != nil {
				n.Stop()
				return err
			}
			if first < 0 {
				first = st.Height
			} else if st.Height > first {
				return nil // making blocks
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	return fmt.Errorf("node did not start making blocks within %s (see %s)", timeout, n.Log)
}

// CheckOwn proves the node on this run's port is still the one this run
// started, and that its height has not gone backwards. Start checks identity
// once; a second checkout (or a leftover process on the same unit) can take
// the port mid-run, and a fresh node would restart from the base height. Call
// it before the "after" snapshot so a lost node fails the run instead of
// describing another chain (S6).
func (n *Node) CheckOwn(since int64) error {
	st, err := n.nodeStatus()
	if err != nil {
		return fmt.Errorf("node on %s: %w", n.Remote(), err)
	}
	if st.Moniker != n.Moniker() {
		return fmt.Errorf("port %s now answers as node %q, not this run's %q: another node took the port",
			n.Remote(), st.Moniker, n.Moniker())
	}
	if st.Height < since {
		return fmt.Errorf("node on %s reports height %d, below this run's snapshot height %d: the chain was replaced mid-run",
			n.Remote(), st.Height, since)
	}
	return nil
}

// nodeStatus reads the identity of whatever answers on the port.
func (n *Node) nodeStatus() (rpc.NodeStatus, error) {
	if n.status != nil {
		return n.status()
	}
	return rpc.New(n.RPCURL()).Status()
}

// useDirect reports whether the node should be launched as a plain child
// process instead of a systemd user unit. FORESIGHT_NO_SYSTEMD=1 forces it;
// otherwise a machine without systemd-run (Modal, Docker) falls back
// automatically. Test seams (cmd != nil) stay on the systemd path.
func (n *Node) useDirect() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("FORESIGHT_NO_SYSTEMD"))) {
	case "1", "true", "yes", "on":
		return true
	}
	if n.cmd != nil {
		return false
	}
	if _, err := exec.LookPath("systemd-run"); err != nil {
		return true
	}
	return false
}

// startDirect launches fsnode as a child process in its own process group,
// appends its log, and waits until the node reports this run's moniker and
// makes a block. It is the container-safe alternative to systemd-run.
func (n *Node) startDirect(ctx context.Context, timeout time.Duration) error {
	gnoroot := filepath.Join(n.Root, ".cache/gno")
	if err := os.MkdirAll(filepath.Dir(n.Log), 0o755); err != nil {
		return err
	}
	logFile, err := os.OpenFile(n.Log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open node log: %w", err)
	}
	cmd := exec.Command(n.Bin, "start", "-data-dir", n.Run, "-genesis", n.Genesis,
		"-skip-genesis-sig-verification", "-skip-failing-genesis-txs",
		"-log-level", n.logLevel(), "-log-format", "console")
	cmd.Env = append(os.Environ(), "GOMAXPROCS=3", "GNOROOT="+gnoroot)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return fmt.Errorf("start node: %w", err)
	}
	logFile.Close()
	done := make(chan struct{})
	n.procMu.Lock()
	n.proc = cmd
	n.pid = cmd.Process.Pid
	n.procDone = done
	n.procMu.Unlock()
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	if err := n.waitOwnNode(ctx, timeout); err != nil {
		n.stopDirect()
		return err
	}
	return nil
}

// stopDirect terminates the child node's process group, waits briefly for it
// to exit, then kills it if it did not.
func (n *Node) stopDirect() {
	n.procMu.Lock()
	proc := n.proc
	pid := n.pid
	done := n.procDone
	n.procMu.Unlock()
	if proc == nil || pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	if done != nil {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = syscall.Kill(-pid, syscall.SIGKILL)
			select {
			case <-done:
			case <-time.After(2 * time.Second):
			}
		}
	}
	n.procMu.Lock()
	if n.pid == pid {
		n.proc = nil
		n.pid = 0
		n.procDone = nil
	}
	n.procMu.Unlock()
}

func (n *Node) checkOwnProcessDirect() error {
	n.procMu.Lock()
	pid := n.pid
	done := n.procDone
	n.procMu.Unlock()
	if pid <= 0 {
		return fmt.Errorf("node process is not running")
	}
	if done != nil {
		select {
		case <-done:
			return fmt.Errorf("node process %d exited", pid)
		default:
		}
	}
	cmdline, err := n.read("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return fmt.Errorf("process %d of node: %v", pid, err)
	}
	if !cmdlineHasDataDir(cmdline, n.Run) {
		return fmt.Errorf("process %d of node is not running on %s", pid, n.Run)
	}
	return nil
}

// checkOwnProcess proves the systemd unit this call launched holds the port:
// the unit is active and its main process runs with this node's data dir.
func (n *Node) checkOwnProcess() error {
	if n.useDirect() {
		return n.checkOwnProcessDirect()
	}
	out, err := n.run("systemctl", "--user", "is-active", n.Unit)
	if err != nil || strings.TrimSpace(string(out)) != "active" {
		return fmt.Errorf("unit %s is not active (%s)", n.Unit, strings.TrimSpace(string(out)))
	}
	pidOut, err := n.run("systemctl", "--user", "show", "-p", "MainPID", "--value", n.Unit)
	if err != nil {
		return fmt.Errorf("unit %s main pid: %v", n.Unit, err)
	}
	pid := strings.TrimSpace(string(pidOut))
	if pid == "" || pid == "0" {
		return fmt.Errorf("unit %s is active without a main process", n.Unit)
	}
	cmdline, err := n.read("/proc/" + pid + "/cmdline")
	if err != nil {
		return fmt.Errorf("process %s of unit %s: %v", pid, n.Unit, err)
	}
	if !cmdlineHasDataDir(cmdline, n.Run) {
		return fmt.Errorf("process %s of unit %s is not running on %s", pid, n.Unit, n.Run)
	}
	return nil
}

// cmdlineHasDataDir reports whether a NUL-separated /proc/<pid>/cmdline runs
// with "-data-dir <dir>" (or "-data-dir=<dir>"), comparing cleaned paths.
func cmdlineHasDataDir(cmdline []byte, dir string) bool {
	want := filepath.Clean(dir)
	args := strings.Split(string(cmdline), "\x00")
	for i, a := range args {
		switch {
		case a == "-data-dir" && i+1 < len(args):
			if filepath.Clean(args[i+1]) == want {
				return true
			}
		case strings.HasPrefix(a, "-data-dir="):
			if filepath.Clean(strings.TrimPrefix(a, "-data-dir=")) == want {
				return true
			}
		}
	}
	return false
}

// CheckPortFree returns an error when rpcURL's host:port is already bound. A
// node that did not start (or a foreign one) would answer on the port while
// this run's own process died on bind; polling the port alone cannot tell them
// apart, so refuse before launching.
func CheckPortFree(rpcURL string) error {
	u, err := url.Parse(rpcURL)
	if err != nil || u.Host == "" {
		return fmt.Errorf("node RPC %q: %v", rpcURL, err)
	}
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "80")
		if u.Scheme == "https" {
			host = net.JoinHostPort(u.Hostname(), "443")
		}
	}
	conn, err := net.DialTimeout("tcp", host, 500*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		return fmt.Errorf("%s is already in use by another process; stop it (or the foresight run that owns it) and retry", host)
	}
	return nil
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
	if n.useDirect() {
		n.stopDirect()
		return
	}
	_, _ = n.run("systemctl", "--user", "stop", n.Unit)
}

// run executes an external command, or the test seam standing in for it.
func (n *Node) run(name string, args ...string) ([]byte, error) {
	if n.cmd != nil {
		return n.cmd(name, args...)
	}
	return exec.Command(name, args...).CombinedOutput()
}

// read reads a file, or the test seam standing in for it.
func (n *Node) read(path string) ([]byte, error) {
	if n.readFile != nil {
		return n.readFile(path)
	}
	return os.ReadFile(path)
}
