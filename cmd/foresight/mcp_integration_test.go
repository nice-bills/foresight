package main

// Integration test for `foresight mcp`. It re-executes the test binary as the
// real command (TestMain below), then talks to it over stdin/stdout with the
// official MCP client: initialize, tools/list, and one cheap tool call
// (list_recent_proposals). It is skipped when the machine has no network or the
// caller asks for short tests. It never needs the fork cache.

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nice-bills/foresight/internal/rpc"
)

const mcpChildEnv = "FORESIGHT_TEST_MCP_CHILD"

// TestMain lets the test binary act as `foresight mcp` in a child process. The
// child runs main() with a fixed argument list and exits before the testing
// framework prints anything, so stdout carries only MCP messages.
func TestMain(m *testing.M) {
	if os.Getenv(mcpChildEnv) == "1" {
		os.Args = []string{
			"foresight", "mcp",
			"-root", os.Getenv("FORESIGHT_TEST_ROOT"),
			"-rpc", os.Getenv("FORESIGHT_TEST_RPC"),
		}
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestMCPServerSubprocess(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test: needs a subprocess and the network")
	}
	if os.Getenv("FORESIGHT_MCP_SKIP_NETWORK") == "1" {
		t.Skip("FORESIGHT_MCP_SKIP_NETWORK=1")
	}
	const rpcURL = "https://rpc.gno.land"
	// A cheap reachability check, so a machine without network skips in
	// seconds instead of waiting for the RPC client's own timeout.
	conn, err := net.DialTimeout("tcp", "rpc.gno.land:443", 5*time.Second)
	if err != nil {
		t.Skipf("no network access to %s: %v", rpcURL, err)
	}
	conn.Close()
	if _, _, err := rpc.New(rpcURL).Height(); err != nil {
		t.Skipf("no network access to %s: %v", rpcURL, err)
	}

	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(),
		mcpChildEnv+"=1",
		"FORESIGHT_TEST_ROOT="+repoRoot,
		"FORESIGHT_TEST_RPC="+rpcURL,
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = stdin.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "foresight-test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, &mcp.IOTransport{Reader: stdout, Writer: stdin}, nil)
	if err != nil {
		t.Fatalf("initialize: %v\nstderr:\n%s", err, stderr.String())
	}
	defer cs.Close()

	if init := cs.InitializeResult(); init == nil || init.ServerInfo.Name != "foresight" {
		t.Fatalf("initialize result = %+v, want server name foresight", init)
	}

	names := map[string]bool{}
	for tool, err := range cs.Tools(ctx, nil) {
		if err != nil {
			t.Fatalf("tools/list: %v\nstderr:\n%s", err, stderr.String())
		}
		names[tool.Name] = true
	}
	for _, want := range []string{"preview_proposal", "preview_call", "preview_tx", "list_recent_proposals", "read_note", "predict_tx", "latest_notes", "watch_once", "explain_flags", "compare_notes", "publish_note", "status", "snapshot", "backtest", "shadow_report", "shadow_score"} {
		if !names[want] {
			t.Fatalf("tool %q not listed; got %v", want, names)
		}
	}
	promptNames := map[string]bool{}
	for p, err := range cs.Prompts(ctx, nil) {
		if err != nil {
			t.Fatalf("prompts/list: %v", err)
		}
		promptNames[p.Name] = true
	}
	for _, want := range []string{"should_i_vote", "is_transaction_safe"} {
		if !promptNames[want] {
			t.Fatalf("prompt %q not listed; got %v", want, promptNames)
		}
	}

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_recent_proposals",
		Arguments: map[string]any{"pages": 1},
	})
	if err != nil {
		t.Fatalf("call list_recent_proposals: %v\nstderr:\n%s", err, stderr.String())
	}
	if res.IsError {
		t.Fatalf("list_recent_proposals returned an error: %v", res.Content)
	}
	if len(res.Content) == 0 {
		t.Fatal("list_recent_proposals returned no text content")
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(text.Text, "Recent GovDAO proposals") {
		t.Fatalf("text content = %#v, want a GovDAO table", res.Content[0])
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var structured struct {
		RPC       string `json:"rpc"`
		Proposals []struct {
			ID     int    `json:"id"`
			Status string `json:"status"`
		} `json:"proposals"`
	}
	if err := json.Unmarshal(raw, &structured); err != nil {
		t.Fatalf("structured content %s: %v", raw, err)
	}
	if structured.RPC != rpcURL || len(structured.Proposals) == 0 {
		t.Fatalf("structured content = %s, want rpc and at least one proposal", raw)
	}
	for _, p := range structured.Proposals {
		if p.ID <= 0 || p.Status == "" {
			t.Fatalf("proposal = %+v, want id and status", p)
		}
	}
}
