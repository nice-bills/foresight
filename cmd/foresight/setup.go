package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func cmdSetup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	root := fs.String("root", ".", "Foresight checkout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	r, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	if _, err := exec.LookPath("go"); err != nil {
		return fmt.Errorf("Go is missing; install Go 1.23 or newer")
	}
	if err := exec.Command("go", "version").Run(); err != nil {
		return fmt.Errorf("Go toolchain is not working: %w", err)
	}
	gnoroot := filepath.Join(r, ".cache/gno")
	// Use this checkout's Gno source tree for every child command, even when
	// the caller already exported GNOROOT for a different clone.
	if err := os.Setenv("GNOROOT", gnoroot); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(gnoroot, "gno.land/cmd/gnokey")); err != nil {
		if err := os.MkdirAll(filepath.Dir(gnoroot), 0755); err != nil {
			return err
		}
		clone := exec.Command("git", "clone", "--depth", "1", "--branch", "v1.8.0", "https://github.com/gnolang/gno.git", gnoroot)
		clone.Dir = r
		clone.Stdout = os.Stdout
		clone.Stderr = os.Stderr
		if e := clone.Run(); e != nil {
			return fmt.Errorf("fetch Gno v1.8.0 source: %w", e)
		}
		patch := exec.Command("git", "apply", filepath.Join(r, "scripts", "gno-local.patch"))
		patch.Dir = gnoroot
		patch.Stdout = os.Stdout
		patch.Stderr = os.Stderr
		if e := patch.Run(); e != nil {
			return fmt.Errorf("apply Foresight Gno patch: %w", e)
		}
	}
	needBuild := false
	for _, p := range []string{"bin/gnoland", "bin/gnokey", "bin/gentrim"} {
		if _, err := os.Stat(filepath.Join(r, p)); err != nil {
			needBuild = true
			break
		}
	}
	if needBuild {
		cmd := exec.Command("bash", "scripts/build-gno.sh")
		cmd.Dir = r
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if e := cmd.Run(); e != nil {
			return fmt.Errorf("build Gno binaries: %w", e)
		}
	}
	for _, p := range []string{"bin/gnoland", "bin/gnokey", "bin/gentrim"} {
		if _, err := os.Stat(filepath.Join(r, p)); err != nil {
			return fmt.Errorf("build Gno binaries: %s is still missing", p)
		}
	}
	if _, err := os.Stat(filepath.Join(r, "bin/fsnode")); os.IsNotExist(err) {
		b, err := os.ReadFile(filepath.Join(r, "bin/gnoland"))
		if err != nil {
			return fmt.Errorf("read bin/gnoland: %w", err)
		}
		if err := os.WriteFile(filepath.Join(r, "bin/fsnode"), b, 0755); err != nil {
			return fmt.Errorf("copy bin/fsnode: %w", err)
		}
	}
	prep := exec.Command("bash", "scripts/prepare-inputs.sh")
	prep.Dir = r
	prep.Stdout = os.Stdout
	prep.Stderr = os.Stderr
	if err := prep.Run(); err != nil {
		return fmt.Errorf("prepare local fork inputs: %w", err)
	}
	if _, err := os.Stat(filepath.Join(r, ".cache/fork/base")); err != nil {
		cmd := exec.Command("bash", "scripts/fork.sh")
		cmd.Dir = r
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if e := cmd.Run(); e != nil {
			return fmt.Errorf("build fork cache: %w", e)
		}
	}
	if err := os.MkdirAll(filepath.Join(r, "bin"), 0755); err != nil {
		return err
	}
	build := exec.Command("go", "build", "-o", "bin/foresight", "./cmd/foresight")
	build.Dir = r
	build.Stdout = os.Stdout
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		return err
	}
	fmt.Println("Ready. Ask your agent: Should I vote yes on proposal 31?")
	return nil
}

func cmdMCPInstall(args []string) error {
	fs := flag.NewFlagSet("mcp install", flag.ContinueOnError)
	client := fs.String("client", "", "claude, cursor, codex or vscode")
	dry := fs.Bool("dry-run", false, "show config changes without writing")
	root := fs.String("root", ".", "Foresight checkout")
	home := fs.String("home", "", "override user home (for testing)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *client == "" {
		return fmt.Errorf("mcp install requires --client claude|cursor|codex|vscode")
	}
	r, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	exe := filepath.Join(r, "bin/foresight")
	userHome := *home
	if userHome == "" {
		userHome, err = os.UserHomeDir()
		if err != nil {
			return err
		}
	}
	if *client == "claude" {
		args := []string{"mcp", "add", "--scope", "user", "foresight", "--", exe, "mcp", "-root", r}
		fmt.Printf("Claude Code command:\nclaude %s\n", strings.Join(args, " "))
		if *dry {
			return nil
		}
		if _, err := exec.LookPath("claude"); err != nil {
			fmt.Println("The claude command is not on PATH. Run the command above once Claude Code is installed.")
			return nil
		}
		cmd := exec.Command("claude", args...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("claude mcp add failed: %w (if foresight is already added, run: claude mcp remove foresight --scope user)", err)
		}
		fmt.Println("Added. Restart Claude Code, then ask: \"Should I vote yes on the latest GovDAO proposal?\"")
		return nil
	}
	path, old, updated, err := mcpConfig(*client, userHome, exe, r)
	if err != nil {
		return err
	}
	fmt.Printf("--- %s (before)\n+++ %s (after)\n%s", path, path, simpleDiff(old, updated))
	if *dry {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(updated), 0600)
}

func mcpConfig(client, home, exe, root string) (string, string, string, error) {
	var path, old, updated string
	switch client {
	case "cursor":
		path = filepath.Join(home, ".cursor/mcp.json")
	case "vscode":
		path = filepath.Join(home, ".copilot/mcp-config.json")
	case "codex":
		path = filepath.Join(home, ".codex/config.toml")
	default:
		return "", "", "", fmt.Errorf("unknown MCP client %q", client)
	}
	b, err := os.ReadFile(path)
	if err == nil {
		old = string(b)
	} else if !os.IsNotExist(err) {
		return "", "", "", err
	}
	if client == "codex" {
		if strings.Contains(old, "[mcp_servers.foresight]") {
			return "", "", "", fmt.Errorf("%s already has an [mcp_servers.foresight] entry; edit it manually to avoid overwriting it", path)
		}
		updated = old + fmt.Sprintf("\n[mcp_servers.foresight]\ncommand = %q\nargs = [\"mcp\", \"-root\", %q]\n", exe, root)
		return path, old, updated, nil
	}
	var doc map[string]any
	key := "mcpServers"
	if strings.TrimSpace(old) == "" {
		doc = map[string]any{"mcpServers": map[string]any{}}
	} else if err := json.Unmarshal([]byte(old), &doc); err != nil {
		return "", "", "", fmt.Errorf("parse %s: %w", path, err)
	}
	if client == "vscode" {
		key = "mcpServers"
	}
	servers, ok := doc[key].(map[string]any)
	if !ok {
		return "", "", "", fmt.Errorf("%s %s is not an object", path, key)
	}
	if _, ok := servers["foresight"]; ok {
		return "", "", "", fmt.Errorf("%s already has a foresight server; refusing to replace it", path)
	}
	entry := map[string]any{"command": exe, "args": []string{"mcp", "-root", root}}
	if client == "vscode" {
		entry["type"] = "stdio"
	}
	servers["foresight"] = entry
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", "", "", err
	}
	return path, old, string(out) + "\n", nil
}

func simpleDiff(old, new string) string {
	if old == new {
		return "(already configured)\n"
	}
	var b strings.Builder
	for _, line := range strings.Split(old, "\n") {
		if line != "" {
			b.WriteString("- " + line + "\n")
		}
	}
	for _, line := range strings.Split(new, "\n") {
		if line != "" {
			b.WriteString("+ " + line + "\n")
		}
	}
	return b.String()
}
