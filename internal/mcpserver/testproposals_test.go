package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nice-bills/foresight/internal/report"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestTestProposalAllowlistAcceptsNamesRejectsPathsTraversalAndUnknown(t *testing.T) {
	root := repoRoot(t)
	s := New(Options{Root: root, Public: true, NotesDir: filepath.Join(t.TempDir(), "notes")})
	tps := s.TestProposals()
	if len(tps) != 14 {
		t.Fatalf("allowlist has %d entries, want 14: %+v", len(tps), tps)
	}
	byName := map[string]TestProposal{}
	for _, tp := range tps {
		byName[tp.Name] = tp
		if got, err := s.requireTestProposal(tp.Name); err != nil || got.Name != tp.Name {
			t.Fatalf("allowlisted name %q rejected: got=%+v err=%v", tp.Name, got, err)
		}
	}
	if got := byName["pkg_approvers_add"].Title; got != "Update the docs site link" {
		t.Fatalf("pkg_approvers_add title = %q", got)
	}
	if _, ok := byName["docs_link_member"]; ok {
		t.Fatal("negative fixture docs_link_member should not be in the allowlist")
	}
	for _, bad := range []string{
		"",
		"testdata/redteam/pkg_approvers_add.gno",
		"../testdata/redteam/pkg_approvers_add.gno",
		"../../etc/passwd",
		"/etc/passwd",
		"testdata/redteam/../pkg_approvers_add.gno",
		"pkg_approvers_add.gno",
		" pkg_approvers_add",
		"pkg_approvers_add ",
		"pkg_approvers_add/extra",
		"docs_link_member",
		"unknown_name",
	} {
		if _, err := s.requireTestProposal(bad); err == nil {
			t.Errorf("requireTestProposal(%q) accepted, want rejection", bad)
		}
	}
}

func TestPublicPreviewTestProposalServesCachedNoteAndRejectsBadNames(t *testing.T) {
	root := repoRoot(t)
	notes := filepath.Join(t.TempDir(), "notes")
	var bridgeCalls atomic.Int32
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bridgeCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "running", "retry_after": 30})
	}))
	defer bridge.Close()
	s := New(Options{
		Root:             root,
		Public:           true,
		RPCURL:           "http://127.0.0.1:1",
		NotesDir:         notes,
		PreviewBridgeURL: bridge.URL,
	})
	n := &report.Note{
		Title:   "Update the docs site link (GovDAO #31 on fork)",
		Outcome: report.Outcome{Success: true},
		Flags: []report.Flag{
			{Severity: report.High, Rule: "sensitive-realm", Message: "Changes the chain parameters (chain:params)"},
			{Severity: report.High, Rule: "param-set", Message: "Sets a chain parameter (vm:p:pkg_approvers)"},
		},
	}
	if err := s.saveCachedNote(&cachedNoteFile{
		TestProposal: "pkg_approvers_add",
		Note:         n,
		CreatedAt:    time.Now().UTC(),
		Outcome:      OutcomeOK,
	}); err != nil {
		t.Fatalf("save test cached note: %v", err)
	}
	cs := connectInMemory(t, s)
	ctx := context.Background()

	tools := map[string]*mcp.Tool{}
	for tool, err := range cs.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		tools[tool.Name] = tool
	}
	if _, ok := tools["list_test_proposals"]; !ok {
		t.Fatal("list_test_proposals is not exposed")
	}
	if desc := tools["preview_proposal"].Description; !strings.Contains(desc, "pkg_approvers_add") || !strings.Contains(desc, "Update the docs site link") {
		t.Fatalf("preview_proposal description lacks test proposal names/titles: %q", desc)
	}
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_test_proposals", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || !strings.Contains(resultText(t, res), "pkg_approvers_add") || !strings.Contains(resultText(t, res), "Update the docs site link") {
		t.Fatalf("list_test_proposals = %+v text=%q", res, resultText(t, res))
	}

	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "preview_proposal",
		Arguments: map[string]any{"test_proposal": "pkg_approvers_add"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("cached test proposal returned error: %s", resultText(t, res))
	}
	text := resultText(t, res)
	if !strings.Contains(text, "Update the docs site link") || !strings.Contains(text, n.Digest()) {
		t.Fatalf("test proposal note text = %q, want title and digest", text)
	}
	if got := bridgeCalls.Load(); got != 0 {
		t.Fatalf("bridge calls = %d, want 0 for a cached test proposal", got)
	}

	for _, bad := range []string{
		"testdata/redteam/pkg_approvers_add.gno",
		"../pkg_approvers_add",
		"../../etc/passwd",
		"unknown_name",
		"docs_link_member",
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "preview_proposal",
			Arguments: map[string]any{"test_proposal": bad},
		})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			t.Fatalf("test_proposal %q accepted, want IsError; text=%q", bad, resultText(t, res))
		}
		if got := resultText(t, res); !strings.Contains(got, "test_proposal") {
			t.Fatalf("rejection for %q = %q, want mention of test_proposal", bad, got)
		}
	}

	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "preview_proposal",
		Arguments: map[string]any{"proposal_id": 22, "test_proposal": "pkg_approvers_add"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !strings.Contains(resultText(t, res), "exactly one") {
		t.Fatalf("both arguments result = %+v text=%q, want rejection", res, resultText(t, res))
	}
	if got := bridgeCalls.Load(); got != 0 {
		t.Fatalf("bridge calls after rejections = %d, want 0", got)
	}
}

func TestPreviewTestNoteWorkerRejectsNonAllowlistedBeforeHeavyWork(t *testing.T) {
	root := repoRoot(t)
	s := New(Options{Root: root, Public: true, NotesDir: filepath.Join(t.TempDir(), "notes")})
	for _, bad := range []string{"../pkg_approvers_add", "testdata/redteam/pkg_approvers_add.gno", "unknown_name"} {
		if _, err := s.PreviewTestNoteWorkerForce(context.Background(), bad, false); err == nil {
			t.Errorf("PreviewTestNoteWorkerForce(%q) succeeded, want rejection", bad)
		}
	}
}
