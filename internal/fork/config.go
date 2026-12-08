package fork

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// NodeConfig overrides for one node data dir. Zero values keep the base
// config's value; only the fields set here are rewritten.
//
// Ports matter because a warm node pool keeps several nodes up at once: the
// base config hard-codes 26657 (RPC) and 26656 (P2P), so every slot past the
// first would collide with the live node.
type NodeConfig struct {
	RPCAddr string // host:port, e.g. "127.0.0.1:26667"
	P2PAddr string // host:port, e.g. "127.0.0.1:26666"
	// Moniker is the node's identity: /status reports it, so a run can prove
	// the port it polls belongs to the node it launched.
	Moniker string

	// FastBlocks makes blocks as soon as consensus can produce them instead of
	// waiting TimeoutCommit between blocks, and stops waiting TimeoutPropose
	// for a proposal we are going to make ourselves (the fork has exactly one
	// validator). A transaction then confirms in one short block instead of
	// ~1s, which is most of the create+vote+execute time.
	//
	// IdleBlockInterval keeps that from becoming a busy loop: with no
	// transactions the node makes one empty block per interval (the mempool
	// wakes consensus immediately when a tx arrives, so previews are not
	// delayed).
	FastBlocks        bool
	TimeoutCommit     time.Duration // default 100ms when FastBlocks
	TimeoutPropose    time.Duration // default 100ms when FastBlocks
	IdleBlockInterval time.Duration // default 1s when FastBlocks
}

// Configure rewrites the node's config.toml in place. Run it on a working
// copy, never on the pristine base.
func (n *Node) Configure(c NodeConfig) error {
	path := filepath.Join(n.Run, "config", "config.toml")
	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	out, err := PatchConfig(src, c)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return os.WriteFile(path, out, 0o644)
}

// PatchConfig applies a NodeConfig to the text of a gnoland config.toml.
// It is section-aware: [rpc] laddr and [p2p] laddr are separate keys with the
// same name, and [p2p] also has addr_book_file.
func PatchConfig(src []byte, c NodeConfig) ([]byte, error) {
	commit, propose, idle := c.TimeoutCommit, c.TimeoutPropose, c.IdleBlockInterval
	if c.FastBlocks {
		if commit <= 0 {
			commit = 100 * time.Millisecond
		}
		if propose <= 0 {
			propose = 100 * time.Millisecond
		}
		if idle <= 0 {
			idle = time.Second
		}
	}
	var (
		out        bytes.Buffer
		section    string
		sawRPC     bool
		sawP2P     bool
		sawCommit  bool
		sawPropose bool
		sawSkip    bool
		sawIdle    bool
		sawName    bool
	)
	for _, line := range strings.SplitAfter(string(src), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "[") && strings.HasSuffix(trim, "]") {
			section = strings.Trim(trim, "[]")
			out.WriteString(line)
			continue
		}
		key, _, ok := strings.Cut(trim, "=")
		key = strings.TrimSpace(key)
		if !ok {
			out.WriteString(line)
			continue
		}
		switch {
		case section == "" && key == "moniker" && c.Moniker != "":
			line = "moniker = " + quote(c.Moniker) + "\n"
			sawName = true
		case section == "rpc" && key == "laddr" && c.RPCAddr != "":
			line = "laddr = " + quote("tcp://"+c.RPCAddr) + "\n"
			sawRPC = true
		case section == "p2p" && key == "laddr" && c.P2PAddr != "":
			line = "laddr = " + quote("tcp://"+c.P2PAddr) + "\n"
			sawP2P = true
		case section == "consensus" && key == "skip_timeout_commit" && c.FastBlocks:
			line = "skip_timeout_commit = true\n"
			sawSkip = true
		case section == "consensus" && key == "timeout_commit" && commit > 0:
			line = "timeout_commit = " + quote(commit.String()) + "\n"
			sawCommit = true
		case section == "consensus" && key == "timeout_propose" && propose > 0:
			line = "timeout_propose = " + quote(propose.String()) + "\n"
			sawPropose = true
		case section == "consensus" && key == "create_empty_blocks_interval" && c.FastBlocks:
			line = "create_empty_blocks_interval = " + quote(idle.String()) + "\n"
			sawIdle = true
		case section == "consensus" && key == "create_empty_blocks_interval":
			sawIdle = true
		case section == "consensus" && key == "skip_timeout_commit":
			sawSkip = true
		}
		out.WriteString(line)
	}
	var missing []string
	if c.RPCAddr != "" && !sawRPC {
		missing = append(missing, "[rpc] laddr")
	}
	if c.P2PAddr != "" && !sawP2P {
		missing = append(missing, "[p2p] laddr")
	}
	if c.Moniker != "" && !sawName {
		missing = append(missing, "moniker")
	}
	if c.FastBlocks && !(sawSkip && sawCommit && sawPropose && sawIdle) {
		missing = append(missing, "consensus fast-block keys")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("config.toml is missing %s", strings.Join(missing, ", "))
	}
	return out.Bytes(), nil
}

// RPCURL is the node's JSON-RPC endpoint, e.g. "http://127.0.0.1:26657".
func (n *Node) RPCURL() string {
	if strings.HasPrefix(n.RPC, "http://") || strings.HasPrefix(n.RPC, "https://") {
		return n.RPC
	}
	if n.RPC == "" {
		return "http://127.0.0.1:26657"
	}
	return "http://" + n.RPC
}

// Remote is the host:port form gnokey's -remote wants.
func (n *Node) Remote() string {
	return strings.TrimPrefix(strings.TrimPrefix(n.RPCURL(), "http://"), "https://")
}

// SlotAddresses returns the RPC and P2P host:port for pool slot i. Slots start
// at 26667/26666: a warm node must never take 26657/26656, which the cold path
// (scripts/preview.sh, systemd unit foresight-preview) still uses.
func SlotAddresses(i int) (rpcAddr, p2pAddr, rpcPort string) {
	rpcPort = strconv.Itoa(26657 + 10*(i+1))
	p2pPort := strconv.Itoa(26656 + 10*(i+1))
	return "127.0.0.1:" + rpcPort, "127.0.0.1:" + p2pPort, rpcPort
}

func quote(s string) string { return strconv.Quote(s) }
