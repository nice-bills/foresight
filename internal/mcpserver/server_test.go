package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nice-bills/foresight/internal/report"
)

func TestParseProposalSource(t *testing.T) {
	cases := []struct {
		name    string
		in      previewProposalInput
		want    proposalSource
		wantErr string
	}{
		{"id only", previewProposalInput{ProposalID: 31}, proposalSource{id: 31}, ""},
		{"file only", previewProposalInput{ProposalFile: " testdata/p.gno "}, proposalSource{file: "testdata/p.gno"}, ""},
		{"both", previewProposalInput{ProposalID: 31, ProposalFile: "p.gno"}, proposalSource{}, "exactly one"},
		{"neither", previewProposalInput{}, proposalSource{}, "exactly one"},
		{"negative id", previewProposalInput{ProposalID: -3}, proposalSource{}, "positive"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseProposalSource(c.in)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestPreviewTimeout(t *testing.T) {
	cases := []struct {
		seconds int
		want    string
		wantErr string
	}{
		{0, "10m0s", ""},
		{60, "1m0s", ""},
		{10, "10s", ""},
		{3600, "1h0m0s", ""},
		{-1, "", "positive"},
		{9, "", "at least 10"},
		{3601, "", "at most 3600"},
	}
	for _, c := range cases {
		got, err := previewTimeout(c.seconds)
		if c.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("timeout(%d) err = %v, want %q", c.seconds, err, c.wantErr)
			}
			continue
		}
		if err != nil {
			t.Fatalf("timeout(%d): %v", c.seconds, err)
		}
		if got.String() != c.want {
			t.Fatalf("timeout(%d) = %s, want %s", c.seconds, got, c.want)
		}
	}
}

func TestListPageCount(t *testing.T) {
	for _, c := range []struct {
		in      int
		want    int
		wantErr string
	}{
		{0, DefaultListPages, ""},
		{1, 1, ""},
		{MaxListPages, MaxListPages, ""},
		{-1, 0, "positive"},
		{MaxListPages + 1, 0, "at most"},
	} {
		got, err := listPageCount(c.in)
		if c.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("listPageCount(%d) err = %v, want %q", c.in, err, c.wantErr)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Fatalf("listPageCount(%d) = %d, %v; want %d", c.in, got, err, c.want)
		}
	}
}

func TestCacheErrorNamesTheRecipe(t *testing.T) {
	root := t.TempDir()
	err := cacheError(root)
	if err == nil || !strings.Contains(err.Error(), "docs/rebuild-cache.md") {
		t.Fatalf("missing cache error = %v, want a pointer to docs/rebuild-cache.md", err)
	}

	mk := func(rel string, dir bool) {
		p := filepath.Join(root, rel)
		var err error
		if dir {
			err = os.MkdirAll(p, 0o755)
		} else {
			err = os.MkdirAll(filepath.Dir(p), 0o755)
			if err == nil {
				err = os.WriteFile(p, []byte("x"), 0o644)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	mk(".cache/fork/base", true)
	if err := cacheError(root); err == nil || !strings.Contains(err.Error(), "genesis_full.json") {
		t.Fatalf("incomplete cache error = %v, want genesis_full.json", err)
	}
	mk(".cache/fork/genesis_full.json", false)
	mk("bin/gnokey", false)
	mk("bin/fsnode", false)
	mk("data/local/keys", true)
	if err := cacheError(root); err != nil {
		t.Fatalf("complete fake cache: %v", err)
	}
}

// The handlers must reject bad arguments and a missing cache before starting a
// node or touching the network.
func TestHandlersRejectBeforeWork(t *testing.T) {
	s := New(Options{Root: t.TempDir()})
	ctx := context.Background()
	cases := []struct {
		name    string
		call    func() error
		wantErr string
	}{
		{
			"proposal both sources",
			func() error {
				_, _, err := s.previewProposal(ctx, nil, previewProposalInput{ProposalID: 1, ProposalFile: "p.gno"})
				return err
			},
			"exactly one",
		},
		{
			"proposal no source",
			func() error {
				_, _, err := s.previewProposal(ctx, nil, previewProposalInput{})
				return err
			},
			"exactly one",
		},
		{
			"proposal bad timeout",
			func() error {
				_, _, err := s.previewProposal(ctx, nil, previewProposalInput{ProposalFile: "p.gno", TimeoutSeconds: 1})
				return err
			},
			"at least 10",
		},
		{
			"proposal missing cache",
			func() error {
				_, _, err := s.previewProposal(ctx, nil, previewProposalInput{ProposalFile: "p.gno"})
				return err
			},
			"fork cache is missing",
		},
		{
			"call no realm",
			func() error {
				_, _, err := s.previewCall(ctx, nil, previewCallInput{Function: "Post"})
				return err
			},
			"needs realm",
		},
		{
			"call missing cache",
			func() error {
				_, _, err := s.previewCall(ctx, nil, previewCallInput{Realm: "gno.land/r/x", Function: "Do"})
				return err
			},
			"fork cache is missing",
		},
		{
			"tx no file",
			func() error {
				_, _, err := s.previewTx(ctx, nil, previewTxInput{})
				return err
			},
			"needs tx_file",
		},
		{
			"tx missing cache",
			func() error {
				_, _, err := s.previewTx(ctx, nil, previewTxInput{TxFile: "tx.json"})
				return err
			},
			"fork cache is missing",
		},
		{
			"note bad id",
			func() error {
				_, _, err := s.readNote(ctx, nil, readNoteInput{NoteID: 0})
				return err
			},
			"note_id must be a positive",
		},
		{
			"note bad version",
			func() error {
				_, _, err := s.readNote(ctx, nil, readNoteInput{NoteID: 1, Version: -1})
				return err
			},
			"version must be",
		},
		{
			"list bad pages",
			func() error {
				_, _, err := s.listRecentProposals(ctx, nil, listProposalsInput{Pages: -1})
				return err
			},
			"pages must be positive",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.call()
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want %q", err, c.wantErr)
			}
		})
	}
}

func TestNotePath(t *testing.T) {
	for in, want := range map[[2]int]string{
		{3, 0}: "note/3",
		{3, 2}: "note/3/2",
	} {
		if got := notePath(in[0], in[1]); got != want {
			t.Fatalf("notePath(%d,%d) = %q, want %q", in[0], in[1], got, want)
		}
	}
}

func TestAgentToolsMarkdownAndSafety(t *testing.T) {
	s := New(Options{Root: t.TempDir()})
	ctx := context.Background()
	res, _, err := s.explainFlags(ctx, nil, emptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	for _, want := range []string{"sensitive-realm", "param-delegated", "large-outflow", "new-authority"} {
		if !strings.Contains(text, want) {
			t.Fatalf("explain_flags missing %q", want)
		}
	}
	res, _, err = s.status(ctx, nil, emptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	text = res.Content[0].(*mcp.TextContent).Text
	for _, want := range []string{".cache/fork/base", "docs/rebuild-cache.md", "height"} {
		if !strings.Contains(text, want) {
			t.Fatalf("status missing %q", want)
		}
	}
	if _, _, err = s.publishNote(ctx, nil, publishInput{NoteFile: "../../etc/passwd", ProposalID: 1}); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("publish_note path error=%v", err)
	}
	if _, err = s.resolve("../../tmp/nope"); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("resolve path error=%v", err)
	}
}

func TestEveryAgentToolHandler(t *testing.T) {
	root := t.TempDir()
	s := New(Options{Root: root, RPCURL: "http://127.0.0.1:1", IndexerURL: "http://127.0.0.1:1"})
	ctx := context.Background()
	if _, _, err := s.latestNotes(ctx, nil, emptyInput{}); err == nil {
		t.Fatal("latest_notes: expected fake RPC failure")
	}
	if _, _, err := s.watchOnce(ctx, nil, emptyInput{}); err == nil {
		t.Fatal("watch_once: expected fake RPC failure")
	}
	if _, _, err := s.compareNotes(ctx, nil, proposalInput{ProposalID: 1, RPC: "http://127.0.0.1:1"}); err == nil {
		t.Fatal("compare_notes: expected fake RPC failure")
	}
	if _, _, err := s.snapshot(ctx, nil, snapshotInput{Pages: []string{"gno.land/r/gov/dao:"}}); err == nil {
		t.Fatal("snapshot: expected fake RPC failure")
	}
	if _, _, err := s.backtest(ctx, nil, backtestInput{}); err != nil {
		t.Fatalf("backtest empty inputs: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "data/shadow"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data/shadow/scoreboard.jsonl"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.shadowReport(ctx, nil, shadowInput{}); err != nil {
		t.Fatalf("shadow_report: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".cache/watch"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".cache/watch/proposal-1.json"), []byte(`{"title":"fake"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.shadowScore(ctx, nil, shadowInput{}); err == nil {
		t.Fatal("shadow_score: expected fake RPC failure")
	}
	if _, _, err := s.publishNote(ctx, nil, publishInput{NoteFile: "missing.json", ProposalID: 1}); err == nil {
		t.Fatal("publish_note: expected missing file error")
	}
	if _, _, err := s.predictTx(ctx, nil, predictInput{}); err == nil {
		t.Fatal("predict_tx: expected missing tx path error")
	}
}

func TestPreviewResultCarriesJSONAndMarkdown(t *testing.T) {
	n := &report.Note{
		Title:   "t",
		Height:  7,
		Outcome: report.Outcome{Success: true, GasUsed: 12},
		Flags:   []report.Flag{{Severity: report.High, Rule: "validator", Message: "Changes the validator set"}},
	}
	res := previewResult(n)
	if len(res.Content) != 1 {
		t.Fatalf("content = %d items, want 1", len(res.Content))
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(text.Text, "# Foresight: t") || !strings.Contains(text.Text, n.Digest()) {
		t.Fatalf("text content = %#v, want the markdown note and its digest", res.Content[0])
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Title  string `json:"title"`
		Digest string `json:"digest"`
		Flags  []struct {
			Severity string `json:"severity"`
		} `json:"flags"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Title != "t" || got.Digest != n.Digest() || len(got.Flags) != 1 || got.Flags[0].Severity != "high" {
		t.Fatalf("structured content = %s", b)
	}
}

// TestToolsListed connects a real MCP client to the server, without a
// subprocess or network, and checks every tool's schema is advertised.
func TestToolsListed(t *testing.T) {
	ctx := context.Background()
	s := New(Options{Root: t.TempDir()})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ss, err := s.newServer().Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	got := map[string]*mcp.Tool{}
	for tool, err := range cs.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		got[tool.Name] = tool
	}
	for _, name := range []string{"preview_proposal", "preview_call", "preview_tx", "list_recent_proposals", "read_note"} {
		tool, ok := got[name]
		if !ok {
			t.Fatalf("tool %q not listed; got %v", name, mapKeys(got))
		}
		if strings.TrimSpace(tool.Description) == "" {
			t.Fatalf("tool %q has no description", name)
		}
	}
	schema, ok := got["preview_proposal"].InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("preview_proposal schema = %T, want an object", got["preview_proposal"].InputSchema)
	}
	props, _ := schema["properties"].(map[string]any)
	for _, p := range []string{"proposal_id", "proposal_file", "timeout_seconds"} {
		if _, ok := props[p]; !ok {
			t.Fatalf("preview_proposal schema has no %q property: %v", p, props)
		}
	}
}

func mapKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func makeFakeCache(t *testing.T, root string) {
	t.Helper()
	mk := func(rel string, dir bool) {
		p := filepath.Join(root, rel)
		var err error
		if dir {
			err = os.MkdirAll(p, 0o755)
		} else {
			err = os.MkdirAll(filepath.Dir(p), 0o755)
			if err == nil {
				err = os.WriteFile(p, []byte("x"), 0o644)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	mk(".cache/fork/base", true)
	mk(".cache/fork/genesis_full.json", false)
	mk("bin/gnokey", false)
	mk("bin/fsnode", false)
	mk("data/local/keys", true)
}

func TestResolvePathContainment(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(filepath.Join(root, "testdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}

	inRootFile := filepath.Join(root, "testdata", "proposal.gno")
	if err := os.WriteFile(inRootFile, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	escapeLink := filepath.Join(root, "testdata", "escape.gno")
	if err := os.Symlink(outsideFile, escapeLink); err != nil {
		t.Fatal(err)
	}
	danglingEscapeLink := filepath.Join(root, "testdata", "dangling-escape.gno")
	if err := os.Symlink(filepath.Join(outside, "missing.gno"), danglingEscapeLink); err != nil {
		t.Fatal(err)
	}
	inRootLink := filepath.Join(root, "testdata", "alias.gno")
	if err := os.Symlink(inRootFile, inRootLink); err != nil {
		t.Fatal(err)
	}

	wantCanonical, err := filepath.EvalSymlinks(inRootFile)
	if err != nil {
		t.Fatal(err)
	}

	s := New(Options{Root: root})

	// Allowed in-root file (relative, absolute, and in-root symlink).
	for _, in := range []string{"testdata/proposal.gno", inRootFile, "testdata/alias.gno"} {
		got, err := s.resolve(in)
		if err != nil {
			t.Fatalf("resolve(%q) unexpected error: %v", in, err)
		}
		if got != wantCanonical {
			t.Fatalf("resolve(%q) = %q, want %q", in, got, wantCanonical)
		}
	}

	// Rejected paths: absolute outside root, ../ escape, symlink escape (live and dangling).
	badCases := []struct {
		name string
		path string
	}{
		{"absolute outside root", outsideFile},
		{"absolute missing outside root", filepath.Join(outside, "does-not-exist.gno")},
		{"dotdot escape", "../outside/secret.txt"},
		{"dotdot missing escape", "../outside/does-not-exist.gno"},
		{"symlink escape", "testdata/escape.gno"},
		{"dangling symlink escape", "testdata/dangling-escape.gno"},
	}
	for _, c := range badCases {
		t.Run(c.name, func(t *testing.T) {
			got, err := s.resolve(c.path)
			if err == nil || !strings.Contains(err.Error(), "outside the configured root") {
				t.Fatalf("resolve(%q) = (%q, %v), want outside-root error", c.path, got, err)
			}
		})
	}

	// Verify both preview_proposal and preview_tx reject out-of-root paths before
	// touching the fork or lock.
	makeFakeCache(t, root)
	ctx := context.Background()
	for _, c := range badCases {
		t.Run("preview_proposal/"+c.name, func(t *testing.T) {
			_, _, err := s.previewProposal(ctx, nil, previewProposalInput{ProposalFile: c.path})
			if err == nil || !strings.Contains(err.Error(), "outside the configured root") {
				t.Fatalf("previewProposal(%q) err = %v, want outside-root error", c.path, err)
			}
		})
		t.Run("preview_tx/"+c.name, func(t *testing.T) {
			_, _, err := s.previewTx(ctx, nil, previewTxInput{TxFile: c.path})
			if err == nil || !strings.Contains(err.Error(), "outside the configured root") {
				t.Fatalf("previewTx(%q) err = %v, want outside-root error", c.path, err)
			}
		})
	}
}

func TestLocalMCPAppFiscalNoteResourceAndToolMeta(t *testing.T) {
	s := New(Options{Root: t.TempDir()})
	cs := connectInMemory(t, s)
	assertFiscalNoteResource(t, cs)

	ctx := context.Background()
	tr, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*mcp.Tool{}
	for _, tool := range tr.Tools {
		got[tool.Name] = tool
	}
	for _, name := range []string{"preview_proposal", "preview_tx", "preview_call"} {
		tool, ok := got[name]
		if !ok {
			t.Fatalf("local tool %q not listed", name)
		}
		assertFiscalToolMeta(t, tool)
	}
	if _, ok := got["list_recent_proposals"]; !ok {
		t.Fatal("list_recent_proposals not listed in local mode")
	}
	if got["list_recent_proposals"].Meta != nil {
		t.Fatalf("list_recent_proposals unexpectedly has _meta: %#v", got["list_recent_proposals"].Meta)
	}
}
