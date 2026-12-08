package fork

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nice-bills/foresight/internal/rpc"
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
	// S6: the unit is shared by every checkout, so each run's moniker carries
	// its own nonce.
	if !strings.HasPrefix(n.Name, MonikerFor(n.Unit)+"-") || n.Name == MonikerFor(n.Unit) {
		t.Fatalf("moniker %q has no per-run nonce", n.Name)
	}
	if other := Default("/repo"); other.Name == n.Name {
		t.Fatalf("two runs share the moniker %q", n.Name)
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

// testNode is a node whose data dir has the config Start patches, so Start can
// run without a copy of the real base.
func testNode(t *testing.T) *Node {
	t.Helper()
	dir := t.TempDir()
	run := filepath.Join(dir, "run")
	if err := os.MkdirAll(filepath.Join(run, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "moniker = \"base\"\n\n[rpc]\nladdr = \"tcp://127.0.0.1:26657\"\n"
	if err := os.WriteFile(filepath.Join(run, "config", "config.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return &Node{
		Root: dir, Base: filepath.Join(dir, "base"), Run: run,
		Genesis: filepath.Join(dir, "genesis.json"), Bin: "/bin/true",
		Unit: "foresight-test-unit", RPC: "http://127.0.0.1:1",
		Log: filepath.Join(dir, "node.log"),
	}
}

// systemd and /proc stand-ins: the unit is active, its main process runs on
// runDir, and the port answers as moniker at increasing heights.
func fakeSystemd(t *testing.T, n *Node, moniker, runDir string, heights ...int64) *[]string {
	t.Helper()
	var calls []string
	calls = append(calls, "")
	idx := 0
	n.cmd = func(name string, args ...string) ([]byte, error) {
		calls[0] += name + " " + strings.Join(args, " ") + "\n"
		switch {
		case name == "systemctl" && strings.Contains(strings.Join(args, " "), "is-active"):
			return []byte("active\n"), nil
		case name == "systemctl" && len(args) > 1 && args[1] == "show":
			return []byte("4242\n"), nil
		case name == "systemd-run":
			return nil, nil
		}
		return nil, nil
	}
	n.readFile = func(path string) ([]byte, error) {
		if path != "/proc/4242/cmdline" {
			return nil, os.ErrNotExist
		}
		return []byte("/bin/fsnode\x00start\x00-data-dir\x00" + runDir + "\x00"), nil
	}
	n.status = func() (rpc.NodeStatus, error) {
		h := int64(5) // a node that never moves past its first height
		if len(heights) > 0 {
			h = heights[len(heights)-1]
		}
		if idx < len(heights) {
			h = heights[idx]
			idx++
		}
		return rpc.NodeStatus{Moniker: moniker, Height: h}, nil
	}
	return &calls
}

// S6: CheckOwn fails the run when the port now answers as another node, or
// the chain went backwards under the run.
func TestCheckOwn(t *testing.T) {
	n := testNode(t)
	n.status = func() (rpc.NodeStatus, error) {
		return rpc.NodeStatus{Moniker: n.Moniker(), Height: 100}, nil
	}
	if err := n.CheckOwn(100); err != nil {
		t.Fatalf("own node at its height: %v", err)
	}
	err := n.CheckOwn(101)
	if err == nil || !strings.Contains(err.Error(), "below this run's snapshot height") {
		t.Fatalf("height going backwards: %v", err)
	}
	n.status = func() (rpc.NodeStatus, error) {
		return rpc.NodeStatus{Moniker: "somebody-else", Height: 5}, nil
	}
	err = n.CheckOwn(1)
	if err == nil || !strings.Contains(err.Error(), "another node took the port") {
		t.Fatalf("foreign node: %v", err)
	}
}

// B4: the happy path proves the launched unit, on this data dir, is the node
// that answers, and that the moniker was written before it started.
func TestStartVerifiesItsOwnNode(t *testing.T) {
	n := testNode(t)
	calls := fakeSystemd(t, n, n.Moniker(), n.Run, 5, 6)
	if err := n.Start(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(filepath.Join(n.Run, "config", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfg), `moniker = "foresight-test-unit"`) {
		t.Fatalf("moniker not written into the copy:\n%s", cfg)
	}
	if !strings.Contains((*calls)[0], "systemd-run") {
		t.Fatalf("systemd-run not called:\n%s", (*calls)[0])
	}
}

// B4: a foreign node answering on the port is the failure the review found: the
// old Start returned nil and the whole preview ran against another chain.
func TestStartRejectsForeignNodeOnPort(t *testing.T) {
	n := testNode(t)
	fakeSystemd(t, n, "somebody-else", n.Run, 5, 6)
	err := n.Start(5 * time.Second)
	if err == nil || !strings.Contains(err.Error(), "another node owns the port") {
		t.Fatalf("err = %v", err)
	}
}

// B4: the moniker alone is not enough if the unit's process is not this node's
// data dir (a stale unit with the same name, a template unit).
func TestStartRejectsProcessOnAnotherDataDir(t *testing.T) {
	n := testNode(t)
	fakeSystemd(t, n, n.Moniker(), "/somewhere/else", 5, 6)
	err := n.Start(5 * time.Second)
	if err == nil || !strings.Contains(err.Error(), "is not running on") {
		t.Fatalf("err = %v", err)
	}
}

// B4: a port that already answers is refused before systemd-run, so a run can
// never mistake a leftover node for the one it is about to start.
func TestStartRefusesAPortInUse(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	n := testNode(t)
	n.RPC = "http://" + ln.Addr().String()
	var ran bool
	n.cmd = func(name string, args ...string) ([]byte, error) {
		if name == "systemd-run" {
			ran = true
		}
		return nil, nil
	}
	if err := n.Start(time.Second); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("err = %v", err)
	}
	if ran {
		t.Fatal("systemd-run ran despite the port being taken")
	}
}

// B4: Ctrl-C stops the wait instead of blocking for the whole timeout.
func TestStartContextCancels(t *testing.T) {
	n := testNode(t)
	fakeSystemd(t, n, n.Moniker(), n.Run) // one height: never "making blocks"
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	t0 := time.Now()
	err := n.StartContext(ctx, 10*time.Second)
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(t0) > 2*time.Second {
		t.Fatalf("cancel took %s", time.Since(t0))
	}
}

func TestCmdlineHasDataDir(t *testing.T) {
	run := "/repo/.cache/fork/run"
	cmd := []byte("/bin/fsnode\x00start\x00-data-dir\x00" + run + "\x00")
	if !cmdlineHasDataDir(cmd, run) {
		t.Fatal("space form not recognised")
	}
	if !cmdlineHasDataDir([]byte("/bin/fsnode\x00-data-dir="+run+"\x00"), run) {
		t.Fatal("equals form not recognised")
	}
	if cmdlineHasDataDir(cmd, "/other/run") {
		t.Fatal("a different data dir matched")
	}
	if cmdlineHasDataDir([]byte("/bin/fsnode\x00start\x00"), run) {
		t.Fatal("no -data-dir matched")
	}
}
