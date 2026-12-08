package fork

import (
	"strings"
	"testing"
	"time"
)

const sampleConfig = `# generated
[rpc]
grpc_laddr = ""
laddr = "tcp://127.0.0.1:26657"
max_open_connections = 0

[p2p]
addr_book_file = "config/addrbook.json"
laddr = "tcp://0.0.0.0:26656"
seeds = ""

[consensus]
create_empty_blocks = true
create_empty_blocks_interval = "0s"
skip_timeout_commit = false
timeout_commit = "1s"
timeout_propose = "3s"
`

func TestPatchConfigPorts(t *testing.T) {
	out, err := PatchConfig([]byte(sampleConfig), NodeConfig{
		RPCAddr: "127.0.0.1:26667", P2PAddr: "127.0.0.1:26666",
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, `laddr = "tcp://127.0.0.1:26667"`) {
		t.Fatalf("rpc laddr not set:\n%s", s)
	}
	if !strings.Contains(s, `laddr = "tcp://127.0.0.1:26666"`) {
		t.Fatalf("p2p laddr not set:\n%s", s)
	}
	// the old [p2p] laddr must be gone, not just shadowed
	if strings.Contains(s, "0.0.0.0:26656") {
		t.Fatalf("old p2p laddr survived:\n%s", s)
	}
	// timeout keys untouched without FastBlocks
	if !strings.Contains(s, `timeout_commit = "1s"`) {
		t.Fatalf("timeout_commit changed without FastBlocks:\n%s", s)
	}
}

func TestPatchConfigFastBlocks(t *testing.T) {
	out, err := PatchConfig([]byte(sampleConfig), NodeConfig{FastBlocks: true})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{
		"skip_timeout_commit = true",
		`timeout_commit = "100ms"`,
		`timeout_propose = "100ms"`,
		`create_empty_blocks_interval = "1s"`,
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
}

func TestPatchConfigFastBlocksCustomTimeouts(t *testing.T) {
	out, err := PatchConfig([]byte(sampleConfig), NodeConfig{
		FastBlocks: true, TimeoutCommit: 250 * time.Millisecond, TimeoutPropose: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, `timeout_commit = "250ms"`) || !strings.Contains(s, `timeout_propose = "50ms"`) {
		t.Fatalf("custom timeouts not applied:\n%s", s)
	}
}

// A config that lost a key must fail loud: silently starting a slow node is
// exactly the 21s preview this change exists to remove.
func TestPatchConfigMissingKey(t *testing.T) {
	noConsensus := strings.Replace(sampleConfig, "[consensus]", "[other]", 1)
	if _, err := PatchConfig([]byte(noConsensus), NodeConfig{FastBlocks: true}); err == nil {
		t.Fatal("wanted an error for a config with no [consensus] section")
	}
	if _, err := PatchConfig([]byte("[rpc]\nladdr = \"tcp://127.0.0.1:26657\"\n"),
		NodeConfig{RPCAddr: "127.0.0.1:1", P2PAddr: "127.0.0.1:2"}); err == nil {
		t.Fatal("wanted an error for a config with no [p2p] section")
	}
}

func TestSlotAddresses(t *testing.T) {
	rpc, p2p, port := SlotAddresses(0)
	if rpc != "127.0.0.1:26667" || p2p != "127.0.0.1:26666" || port != "26667" {
		t.Fatalf("%s %s %s", rpc, p2p, port)
	}
	rpc, p2p, _ = SlotAddresses(1)
	if rpc != "127.0.0.1:26677" || p2p != "127.0.0.1:26676" {
		t.Fatalf("%s %s", rpc, p2p)
	}
}

// B4: the node identity is the moniker /status reports. Start writes it into
// the working copy so "the port answers" can be told apart from "my node
// answers".
func TestPatchConfigMoniker(t *testing.T) {
	src := "moniker = \"bills\"\n\n[rpc]\nladdr = \"tcp://127.0.0.1:26657\"\n\n[p2p]\nladdr = \"tcp://0.0.0.0:26656\"\n"
	out, err := PatchConfig([]byte(src), NodeConfig{Moniker: "foresight-warm-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `moniker = "foresight-warm-1"`) {
		t.Fatalf("moniker not written:\n%s", out)
	}
	// No moniker key: the config is not the one this node expects, so refuse
	// rather than start a node whose identity cannot be checked.
	if _, err := PatchConfig([]byte("[rpc]\nladdr = \"x\"\n"), NodeConfig{Moniker: "m"}); err == nil ||
		!strings.Contains(err.Error(), "moniker") {
		t.Fatalf("missing moniker key: %v", err)
	}
}
