package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPConfigMergesAndRefusesOverwrite(t *testing.T) {
	h := t.TempDir()
	p := filepath.Join(h, ".cursor/mcp.json")
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	old := `{"mcpServers":{"other":{"command":"other"}}}`
	if err := os.WriteFile(p, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	path, before, after, err := mcpConfig("cursor", h, "/x/foresight", "/x")
	if err != nil {
		t.Fatal(err)
	}
	if path != p || !strings.Contains(after, `"other"`) || !strings.Contains(after, `"foresight"`) {
		t.Fatalf("config=%q", after)
	}
	if before != old {
		t.Fatalf("before=%q", before)
	}
	if err := os.WriteFile(p, []byte(after), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := mcpConfig("cursor", h, "/new", "/new"); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("overwrite err=%v", err)
	}
}

func TestCodexConfigAppendAndClaudeInstruction(t *testing.T) {
	h := t.TempDir()
	path, _, out, err := mcpConfig("codex", h, "/x/foresight", "/x")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, ".codex/config.toml") || !strings.Contains(out, "[mcp_servers.foresight]") {
		t.Fatalf("path=%s config=%s", path, out)
	}
	if _, _, _, err := mcpConfig("bogus", h, "/x", "/x"); err == nil {
		t.Fatal("unknown client accepted")
	}
	vp,_,vout,err:=mcpConfig("vscode",h,"/x/foresight","/x");if err!=nil{t.Fatal(err)};if !strings.HasSuffix(vp,".copilot/mcp-config.json")||!strings.Contains(vout,`"type": "stdio"`){t.Fatalf("VS Code path/config: %s %s",vp,vout)}
}
