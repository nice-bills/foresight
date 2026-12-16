package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nice-bills/foresight/internal/fork"
	"github.com/nice-bills/foresight/internal/report"
)

func connectInMemory(t *testing.T, s *Server) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ss, err := s.newServer().Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "public-test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func resultText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if res == nil {
		t.Fatal("nil tool result")
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestPublicModeToolFiltering(t *testing.T) {
	s := New(Options{Root: t.TempDir(), Public: true, NotesDir: filepath.Join(t.TempDir(), "notes")})
	cs := connectInMemory(t, s)
	ctx := context.Background()

	got := map[string]*mcp.Tool{}
	for tool, err := range cs.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		got[tool.Name] = tool
	}
	want := append([]string(nil), publicToolNames...)
	sort.Strings(want)
	names := make([]string, 0, len(got))
	for name := range got {
		names = append(names, name)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("public tools = %v, want exactly %v", names, want)
	}
	for _, forbidden := range []string{"preview_tx", "preview_call", "publish_note", "snapshot", "watch_once", "predict_tx", "backtest", "shadow_report", "shadow_score"} {
		if _, ok := got[forbidden]; ok {
			t.Fatalf("dangerous tool %q is exposed in public mode", forbidden)
		}
	}
	schema, ok := got["preview_proposal"].InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("preview_proposal schema = %T", got["preview_proposal"].InputSchema)
	}
	props, _ := schema["properties"].(map[string]any)
	if len(props) != 2 {
		t.Fatalf("preview_proposal properties = %v, want proposal_id and test_proposal", props)
	}
	if _, ok := props["proposal_id"]; !ok {
		t.Fatalf("preview_proposal has no proposal_id: %v", props)
	}
	if _, ok := props["test_proposal"]; !ok {
		t.Fatalf("preview_proposal has no test_proposal: %v", props)
	}
	if _, ok := props["proposal_file"]; ok {
		t.Fatal("preview_proposal exposes proposal_file in public mode")
	}
}

func TestPublicModeRejectsArbitraryCode(t *testing.T) {
	s := New(Options{Root: t.TempDir(), Public: true, NotesDir: filepath.Join(t.TempDir(), "notes")})
	cs := connectInMemory(t, s)
	ctx := context.Background()
	cases := []struct {
		name string
		args map[string]any
		want string
	}{
		{"proposal file path", map[string]any{"proposal_id": 1, "proposal_file": "../../etc/passwd"}, "proposal_file"},
		{"inline code", map[string]any{"proposal_id": 1, "code": "package main\nfunc main() { panic(\"pwn\") }"}, "code"},
		{"arbitrary code only", map[string]any{"code": "package main\nfunc main() {}"}, "code"},
		{"tx file", map[string]any{"proposal_id": 1, "tx_file": "/etc/passwd"}, "tx_file"},
		{"realm call", map[string]any{"proposal_id": 1, "realm": "gno.land/r/x", "function": "Do"}, "unknown field"},
		{"zero id", map[string]any{"proposal_id": 0}, "positive"},
		{"negative id", map[string]any{"proposal_id": -7}, "positive"},
		{"missing id", map[string]any{}, "required"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "preview_proposal", Arguments: c.args})
			if err != nil {
				if !strings.Contains(err.Error(), c.want) {
					t.Fatalf("call error = %v, want %q", err, c.want)
				}
				return
			}
			if !res.IsError {
				t.Fatalf("result = %+v, want IsError", res)
			}
			if text := resultText(t, res); !strings.Contains(text, c.want) {
				t.Fatalf("error text = %q, want %q", text, c.want)
			}
		})
	}
}

func fakeRenderRPC(t *testing.T, page string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		resp := map[string]any{
			"result": map[string]any{
				"response": map[string]any{
					"ResponseBase": map[string]any{
						"Data": base64.StdEncoding.EncodeToString([]byte(page)),
					},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPublicModeRejectsUnknownProposalID(t *testing.T) {
	rpcSrv := fakeRenderRPC(t, "# Proposal not found\n\nProposal 999 does not exist.\n")
	s := New(Options{Root: t.TempDir(), Public: true, RPCURL: rpcSrv.URL, NotesDir: filepath.Join(t.TempDir(), "notes")})
	cs := connectInMemory(t, s)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "preview_proposal",
		Arguments: map[string]any{"proposal_id": 999},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !strings.Contains(resultText(t, res), "does not exist") {
		t.Fatalf("result = %+v, want not-found tool error", res)
	}
}

func TestPublicJSONAPICORSAndCache(t *testing.T) {
	dir := t.TempDir()
	s := New(Options{Root: dir, Public: true, NotesDir: filepath.Join(dir, "notes")})
	n := &report.Note{Title: "GovDAO proposal #7 (GovDAO #7 on fork)", Outcome: report.Outcome{Success: true}}
	c := &cachedNoteFile{
		ProposalID: 7, Note: n, Digest: n.Digest(),
		Markdown:  n.Markdown() + "\n_Report digest: `" + n.Digest() + "`_\n",
		CreatedAt: time.Now().UTC(),
	}
	if err := s.saveCachedNote(c); err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	// Cached note: no fork, no network needed.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/note/7", nil)
	req.Header.Set("Origin", "https://foresight-gno.onrender.com")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://foresight-gno.onrender.com" {
		t.Fatalf("CORS origin = %q", got)
	}
	var out struct {
		ProposalID int    `json:"proposal_id"`
		Digest     string `json:"digest"`
		Markdown   string `json:"markdown"`
		Cached     bool   `json:"cached"`
		Title      string `json:"title"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	if out.ProposalID != 7 || out.Digest != n.Digest() || !out.Cached || !strings.Contains(out.Markdown, n.Digest()) || out.Title != n.Title {
		t.Fatalf("response = %+v", out)
	}

	// Preflight and bad id.
	req, _ = http.NewRequest(http.MethodOptions, ts.URL+"/api/note/7", nil)
	req.Header.Set("Origin", "https://foresight-gno.onrender.com")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent || resp.Header.Get("Access-Control-Allow-Origin") == "" {
		t.Fatalf("preflight status = %d headers = %v", resp.StatusCode, resp.Header)
	}
	resp, err = http.Get(ts.URL + "/api/note/not-a-number")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad id status = %d, want 400", resp.StatusCode)
	}

	// Request body limit applies before the MCP handler sees the request.
	big := strings.Repeat("x", MaxHTTPRequestBody+1)
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(big))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized status = %d, want 413", resp.StatusCode)
	}
}

func TestRateLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := newRateLimiter(60, 2)
	l.now = func() time.Time { return now }
	if !l.allow("1.2.3.4") || !l.allow("1.2.3.4") {
		t.Fatal("burst requests should pass")
	}
	if l.allow("1.2.3.4") {
		t.Fatal("third immediate request should be limited")
	}
	if !l.allow("5.6.7.8") {
		t.Fatal("other IP should not be limited")
	}
	now = now.Add(time.Second)
	if !l.allow("1.2.3.4") {
		t.Fatal("one second should refill one token at 60/min")
	}
}

func TestPublicNoteCachePathStaysInNotesDir(t *testing.T) {
	dir := t.TempDir()
	s := New(Options{Root: dir, Public: true, NotesDir: filepath.Join(dir, "notes")})
	if _, err := s.loadCachedNote(0); err == nil {
		t.Fatal("id 0 should be rejected")
	}
	if _, err := s.loadCachedNote(-1); err == nil {
		t.Fatal("negative id should be rejected")
	}
	if p := s.noteCachePath(42); filepath.Dir(p) != filepath.Join(dir, "notes") {
		t.Fatalf("cache path %q escaped notes dir", p)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes", "proposal-42.json")); !os.IsNotExist(err) {
		t.Fatalf("unexpected cache file: %v", err)
	}
}

func TestRejectsJSONRPCBatchBody(t *testing.T) {
	dir := t.TempDir()
	s := New(Options{Root: dir, Public: true, NotesDir: filepath.Join(dir, "notes")})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	body := `[{"jsonrpc":"2.0","id":1,"method":"tools/list"},{"jsonrpc":"2.0","id":2,"method":"tools/list"}]`
	resp, err := http.Post(ts.URL+"/mcp", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "batch") {
		t.Fatalf("batch status=%d body=%s, want 400 batch rejection", resp.StatusCode, raw)
	}
}

func TestClientIPUsesOnlyProxyAppendedEntry(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "http://example.test/", nil)
	req.RemoteAddr = "127.0.0.1:4567"
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 5.6.7.8")
	req.Header.Set("Fly-Client-IP", "9.9.9.9")
	req.Header.Set("X-Modal-Client-IP", "8.8.8.8")
	req.Header.Set("X-Real-IP", "7.7.7.7")
	if got := clientIP(req); got != "5.6.7.8" {
		t.Fatalf("clientIP = %q, want rightmost X-Forwarded-For 5.6.7.8", got)
	}
	req.Header.Del("X-Forwarded-For")
	if got := clientIP(req); got != "127.0.0.1" {
		t.Fatalf("clientIP fallback = %q, want RemoteAddr host 127.0.0.1", got)
	}
}

func TestRateLimiterBucketMapIsBounded(t *testing.T) {
	now := time.Unix(1000, 0)
	l := newRateLimiter(60, 2)
	l.now = func() time.Time { return now }
	for i := 0; i < maxRateLimitBuckets; i++ {
		key := "10.0." + strconv.Itoa(i/256) + "." + strconv.Itoa(i%256)
		l.buckets[key] = &rateBucket{tokens: 1, last: now}
	}
	if l.allow("198.51.100.1") {
		t.Fatal("new key should be refused when the bucket map is full")
	}
	if !l.allow("10.0.0.0") {
		t.Fatal("existing key should still pass when map is full")
	}
}

func TestPublicNotFoundCachedWithoutSecondRPC(t *testing.T) {
	var calls atomic.Int32
	page := "# Proposal not found\n\nProposal 999 does not exist.\n"
	rpcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		resp := map[string]any{"result": map[string]any{"response": map[string]any{
			"ResponseBase": map[string]any{"Data": base64.StdEncoding.EncodeToString([]byte(page))},
		}}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer rpcSrv.Close()
	notes := filepath.Join(t.TempDir(), "notes")
	s := New(Options{Root: t.TempDir(), Public: true, RPCURL: rpcSrv.URL, NotesDir: notes})
	if _, _, err := s.publicProposalNote(context.Background(), 999); !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("first err = %v, want not found", err)
	}
	if _, _, err := s.publicProposalNote(context.Background(), 999); !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("second err = %v, want cached not found", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("RPC calls = %d, want 1 (negative cache should avoid rerun)", got)
	}
	b, err := os.ReadFile(s.errorCachePath(999))
	if err != nil {
		t.Fatalf("negative cache file: %v", err)
	}
	if !strings.Contains(string(b), `"outcome": "not_found"`) {
		t.Fatalf("negative cache missing outcome marker: %s", b)
	}
}

func listPageRPC(t *testing.T, page string, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls != nil {
			calls.Add(1)
		}
		resp := map[string]any{"result": map[string]any{"response": map[string]any{
			"ResponseBase": map[string]any{"Data": base64.StdEncoding.EncodeToString([]byte(page))},
		}}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPublicListPagesCappedAndCached(t *testing.T) {
	var calls atomic.Int32
	page := "# GovDAO\n### [Prop #22 - Set node halt height](/r/gov/dao:22)\nStatus: ACCEPTED\n"
	rpcSrv := listPageRPC(t, page, &calls)
	dir := t.TempDir()
	s := New(Options{Root: dir, Public: true, RPCURL: rpcSrv.URL, NotesDir: filepath.Join(dir, "notes")})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/api/proposals?pages=4")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("pages=4 status = %d, want 400 in public mode", resp.StatusCode)
	}
	for i := 0; i < 2; i++ {
		resp, err = http.Get(ts.URL + "/api/proposals?pages=1")
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"id":22`) {
			t.Fatalf("proposals status=%d body=%s", resp.StatusCode, raw)
		}
	}
	// One list render plus one height query on the first request; the second
	// request is served from the 60s cache.
	if got := calls.Load(); got != 2 {
		t.Fatalf("RPC calls = %d, want 2 (one uncached list+height, then cache hit)", got)
	}
}

func TestPublicLatestNotesNeverStartsColdPreview(t *testing.T) {
	page := "# GovDAO\n### [Prop #22 - Set node halt height](/r/gov/dao:22)\nStatus: ACCEPTED\n"
	rpcSrv := listPageRPC(t, page, nil)
	dir := t.TempDir()
	s := New(Options{Root: dir, Public: true, RPCURL: rpcSrv.URL, NotesDir: filepath.Join(dir, "notes")})
	res, _, err := s.latestNotes(context.Background(), nil, emptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "Not cached yet") || !strings.Contains(text, "proposal_id=22") {
		t.Fatalf("latest_notes public text = %q, want cached-only guidance", text)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes")); !os.IsNotExist(err) {
		t.Fatalf("latest_notes created cache/started fork work: %v", err)
	}
}

func TestPublicStatusHidesInternals(t *testing.T) {
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes")
	if err := os.MkdirAll(notes, 0o755); err != nil {
		t.Fatal(err)
	}
	s := New(Options{Root: dir, Public: true, NotesDir: notes})
	res, _, err := s.publicStatus(context.Background(), nil, emptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "ready") {
		t.Fatalf("status = %q, want ready", text)
	}
	for _, leak := range []string{dir, "Go:", "127.0.0.1", ".cache/fork"} {
		if strings.Contains(text, leak) {
			t.Fatalf("public status leaks %q: %q", leak, text)
		}
	}
}

func TestPublicPreviewTimeoutIsCapped(t *testing.T) {
	if PublicPreviewTimeout > 2*time.Minute {
		t.Fatalf("PublicPreviewTimeout = %s, want at most 2m", PublicPreviewTimeout)
	}
}

func saveTestCachedNote(t *testing.T, s *Server, id int, age time.Duration) *cachedNoteFile {
	t.Helper()
	n := &report.Note{Title: "GovDAO proposal note", Outcome: report.Outcome{Success: true}}
	c := &cachedNoteFile{
		ProposalID: id,
		Note:       n,
		Digest:     n.Digest(),
		Markdown:   n.Markdown() + "\n_Report digest: `" + n.Digest() + "`_\n",
		CreatedAt:  time.Now().UTC().Add(-age).Truncate(time.Second),
		Outcome:    OutcomeOK,
		ForkHeight: n.Height,
	}
	if err := s.saveCachedNote(c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestOldFinishedProposalNotesNeverExpire(t *testing.T) {
	cases := []struct {
		name string
		page string
	}{
		{"accepted", "### Stats\n- **PROPOSAL HAS BEEN ACCEPTED**\n"},
		{"denied", "### Stats\n- **PROPOSAL HAS BEEN DENIED**\n"},
		{"executed list status", "Status: EXECUTED\n"},
		{"rejected list status", "Status: REJECTED\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rpcSrv := fakeRenderRPC(t, tc.page)
			var bridgeCalls atomic.Int32
			bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				bridgeCalls.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "running", "retry_after": 30})
			}))
			defer bridge.Close()
			dir := t.TempDir()
			s := New(Options{Root: dir, Public: true, RPCURL: rpcSrv.URL, NotesDir: filepath.Join(dir, "notes"), PreviewBridgeURL: bridge.URL})
			saveTestCachedNote(t, s, 7, 72*time.Hour)
			got, cached, err := s.publicProposalNote(context.Background(), 7)
			if err != nil {
				t.Fatalf("old finished note failed: %v", err)
			}
			if !cached || got == nil || got.Note == nil {
				t.Fatalf("got = %+v cached=%v, want cached note", got, cached)
			}
			if strings.Contains(got.Markdown, "previewed at") {
				t.Fatalf("finished note should not be labelled stale: %q", got.Markdown)
			}
			if got := bridgeCalls.Load(); got != 0 {
				t.Fatalf("refresh bridge calls = %d, want 0 for a finished proposal", got)
			}
		})
	}
}

func TestOldActiveNoteServedWithAgeAndRefreshedOncePerDay(t *testing.T) {
	rpcSrv := fakeRenderRPC(t, "### Stats\n- **Proposal is open for votes**\n")
	var bridgeCalls atomic.Int32
	var lastForce atomic.Bool
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req previewBridgeRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		lastForce.Store(req.Force)
		bridgeCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "running", "retry_after": 30})
	}))
	defer bridge.Close()
	dir := t.TempDir()
	s := New(Options{Root: dir, Public: true, RPCURL: rpcSrv.URL, NotesDir: filepath.Join(dir, "notes"), PreviewBridgeURL: bridge.URL})
	old := saveTestCachedNote(t, s, 8, 48*time.Hour)
	for i := 0; i < 2; i++ {
		got, cached, err := s.publicProposalNote(context.Background(), 8)
		if err != nil {
			t.Fatalf("stale active note request %d failed: %v", i+1, err)
		}
		if !cached || got == nil {
			t.Fatalf("request %d: got=%+v cached=%v", i+1, got, cached)
		}
		wantAge := "previewed at " + old.CreatedAt.UTC().Format(time.RFC3339)
		if !strings.Contains(got.Markdown, wantAge) {
			t.Fatalf("request %d markdown = %q, want %q", i+1, got.Markdown, wantAge)
		}
	}
	if got := bridgeCalls.Load(); got != 1 {
		t.Fatalf("refresh bridge calls = %d, want 1 per day", got)
	}
	if !lastForce.Load() {
		t.Fatal("active refresh did not ask the heavy worker to force recompute")
	}
}

func TestStaleActiveNoteStillServedWhenRefreshCapReachedOrStatusFails(t *testing.T) {
	t.Run("cap reached", func(t *testing.T) {
		rpcSrv := fakeRenderRPC(t, "### Stats\n- **Proposal is open for votes**\n")
		bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "limit", "message": "daily preview limit reached, cached notes still available"})
		}))
		defer bridge.Close()
		dir := t.TempDir()
		s := New(Options{Root: dir, Public: true, RPCURL: rpcSrv.URL, NotesDir: filepath.Join(dir, "notes"), PreviewBridgeURL: bridge.URL})
		old := saveTestCachedNote(t, s, 9, 48*time.Hour)
		got, _, err := s.publicProposalNote(context.Background(), 9)
		if err != nil {
			t.Fatalf("stale note failed when cap reached: %v", err)
		}
		if !strings.Contains(got.Markdown, "previewed at "+old.CreatedAt.UTC().Format(time.RFC3339)) {
			t.Fatalf("markdown = %q, want age label", got.Markdown)
		}
	})
	t.Run("status lookup fails", func(t *testing.T) {
		dir := t.TempDir()
		s := New(Options{Root: dir, Public: true, RPCURL: "http://127.0.0.1:1", NotesDir: filepath.Join(dir, "notes")})
		old := saveTestCachedNote(t, s, 10, 48*time.Hour)
		got, _, err := s.publicProposalNote(context.Background(), 10)
		if err != nil {
			t.Fatalf("stale note failed when status lookup failed: %v", err)
		}
		if !strings.Contains(got.Markdown, "previewed at "+old.CreatedAt.UTC().Format(time.RFC3339)) {
			t.Fatalf("markdown = %q, want age label", got.Markdown)
		}
	})
}

func TestNotFoundCacheExpiresAfterAboutTenMinutes(t *testing.T) {
	if NotFoundCacheTTL > 10*time.Minute {
		t.Fatalf("NotFoundCacheTTL = %s, want at most 10m", NotFoundCacheTTL)
	}
	var calls atomic.Int32
	page := "# Proposal not found\n\nProposal 999 does not exist.\n"
	rpcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		resp := map[string]any{"result": map[string]any{"response": map[string]any{
			"ResponseBase": map[string]any{"Data": base64.StdEncoding.EncodeToString([]byte(page))},
		}}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer rpcSrv.Close()
	dir := t.TempDir()
	s := New(Options{Root: dir, Public: true, RPCURL: rpcSrv.URL, NotesDir: filepath.Join(dir, "notes")})
	if err := s.saveCachedNote(&cachedNoteFile{
		ProposalID: 999, Outcome: OutcomeNotFound,
		Error:     "proposal not found: GovDAO proposal #999 does not exist on mainnet",
		CreatedAt: time.Now().UTC().Add(-11 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.publicProposalNote(context.Background(), 999); !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("expired not-found err = %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("RPC calls after 11m not-found = %d, want 1 (expired)", got)
	}
	if _, _, err := s.publicProposalNote(context.Background(), 999); !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("fresh cached not-found err = %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("RPC calls after fresh not-found = %d, want still 1", got)
	}
}

func TestLocalPreviewLockWaitsForHeavyLock(t *testing.T) {
	root := t.TempDir()
	s := New(Options{Root: root})
	lockPath := filepath.Join(root, ".cache/fork/heavy.lock")
	held, err := fork.AcquireRunLock(lockPath, 0)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		unlock, err := s.lockPreview()
		if err != nil {
			done <- err
			return
		}
		unlock()
		done <- nil
	}()
	select {
	case err := <-done:
		held.Release()
		t.Fatalf("local lockPreview returned while heavy.lock was held: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	held.Release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("local lockPreview after release: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("local lockPreview did not wake after heavy.lock release")
	}
}

func TestLocalPreviewLockWaitsInProcessAndPublicFailsFast(t *testing.T) {
	s := New(Options{Root: t.TempDir()})
	unlock, err := s.lockPreview()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		u, err := s.lockPreview()
		if err == nil {
			u()
		}
		done <- err
	}()
	select {
	case err := <-done:
		unlock()
		t.Fatalf("second local preview returned before first released: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("second local preview after release: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second local preview did not wake")
	}

	pub := New(Options{Root: t.TempDir(), Public: true})
	hold, err := pub.lockPreview()
	if err != nil {
		t.Fatal(err)
	}
	defer hold()
	if _, err := pub.lockPreview(); !errors.Is(err, ErrPreviewBusy) {
		t.Fatalf("public parallel preview err = %v, want ErrPreviewBusy", err)
	}
}

func TestUncachedPublicPreviewSpawnsAndReportsRunning(t *testing.T) {
	rpcSrv := fakeRenderRPC(t, "### Stats\n- **Proposal is open for votes**\n")
	var bridgeCalls atomic.Int32
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bridgeCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "running", "retry_after": 30})
	}))
	defer bridge.Close()
	dir := t.TempDir()
	s := New(Options{Root: dir, Public: true, RPCURL: rpcSrv.URL, NotesDir: filepath.Join(dir, "notes"), PreviewBridgeURL: bridge.URL})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/api/note/42")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("uncached status = %d body = %s, want 202", resp.StatusCode, body)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	if out["status"] != "running" || out["retry_after"] != float64(30) {
		t.Fatalf("body = %s, want status running retry_after 30", body)
	}
	if got := bridgeCalls.Load(); got != 1 {
		t.Fatalf("bridge spawn calls = %d, want 1", got)
	}

	cs := connectInMemory(t, s)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "preview_proposal", Arguments: map[string]any{"proposal_id": 42}})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || !strings.Contains(resultText(t, res), "preview started, ask again in about a minute") {
		t.Fatalf("MCP running result = %+v text = %q", res, resultText(t, res))
	}
}

func assertFiscalToolMeta(t *testing.T, tool *mcp.Tool) {
	t.Helper()
	if tool == nil {
		t.Fatal("nil tool")
	}
	if tool.Meta == nil {
		t.Fatalf("tool %q has no _meta", tool.Name)
	}
	ui, ok := tool.Meta["ui"].(map[string]any)
	if !ok {
		t.Fatalf("tool %q _meta.ui = %#v, want object", tool.Name, tool.Meta["ui"])
	}
	if got, _ := ui["resourceUri"].(string); got != FiscalNoteUIURI {
		t.Fatalf("tool %q _meta.ui.resourceUri = %q, want %q", tool.Name, got, FiscalNoteUIURI)
	}
	if got, _ := tool.Meta["ui/resourceUri"].(string); got != FiscalNoteUIURI {
		t.Fatalf("tool %q _meta.ui/resourceUri = %q, want %q", tool.Name, got, FiscalNoteUIURI)
	}
}

func assertFiscalNoteResource(t *testing.T, cs *mcp.ClientSession) {
	t.Helper()
	ctx := context.Background()
	lr, err := cs.ListResources(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var res *mcp.Resource
	for _, r := range lr.Resources {
		if r.URI == FiscalNoteUIURI {
			res = r
		}
	}
	if res == nil {
		t.Fatalf("resources/list did not expose %s: %+v", FiscalNoteUIURI, lr.Resources)
	}
	if res.MIMEType != MCPAppMIMEType {
		t.Fatalf("resource MIMEType = %q, want %q", res.MIMEType, MCPAppMIMEType)
	}
	if strings.TrimSpace(res.Name) == "" {
		t.Fatal("resource has no name")
	}
	rr, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: FiscalNoteUIURI})
	if err != nil {
		t.Fatal(err)
	}
	if len(rr.Contents) != 1 {
		t.Fatalf("resources/read contents = %d, want 1", len(rr.Contents))
	}
	c := rr.Contents[0]
	if c.URI != FiscalNoteUIURI || c.MIMEType != MCPAppMIMEType {
		t.Fatalf("resource contents URI=%q MIMEType=%q", c.URI, c.MIMEType)
	}
	for _, needle := range []string{
		"ui/initialize",
		"ui/notifications/initialized",
		"ui/notifications/tool-result",
		"ui/notifications/tool-input-partial",
		"ui/notifications/size-changed",
		"Simulating on local fork of mainnet",
		"vm:p:pkg_approvers",
		"tools/call",
		"preview_proposal",
	} {
		if !strings.Contains(c.Text, needle) {
			t.Fatalf("Fiscal Note HTML lacks %q", needle)
		}
	}
	if len(c.Text) < 5000 {
		t.Fatalf("Fiscal Note HTML is unexpectedly small: %d bytes", len(c.Text))
	}
	uiMeta, ok := c.Meta["ui"].(map[string]any)
	if !ok {
		t.Fatalf("resource contents _meta.ui = %#v", c.Meta)
	}
	if border, _ := uiMeta["prefersBorder"].(bool); !border {
		t.Fatalf("resource _meta.ui.prefersBorder = %#v, want true", uiMeta["prefersBorder"])
	}
	csp, ok := uiMeta["csp"].(map[string]any)
	if !ok {
		t.Fatalf("resource _meta.ui.csp = %#v, want object", uiMeta["csp"])
	}
	for _, k := range []string{"connectDomains", "resourceDomains"} {
		list, ok := csp[k].([]any)
		if !ok || len(list) != 0 {
			t.Fatalf("resource csp.%s = %#v, want empty list", k, csp[k])
		}
	}
}

func TestPublicMCPAppFiscalNoteResourceAndToolMeta(t *testing.T) {
	dir := t.TempDir()
	s := New(Options{Root: dir, Public: true, NotesDir: filepath.Join(dir, "notes")})
	cs := connectInMemory(t, s)
	assertFiscalNoteResource(t, cs)

	ctx := context.Background()
	tr, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var preview *mcp.Tool
	for _, tool := range tr.Tools {
		if tool.Name == "preview_proposal" {
			preview = tool
		}
	}
	if preview == nil {
		t.Fatal("preview_proposal not listed in public mode")
	}
	assertFiscalToolMeta(t, preview)
}

func TestPublicAPITestNoteServesCacheAndRejectsBadNames(t *testing.T) {
	root := repoRoot(t)
	notes := filepath.Join(t.TempDir(), "notes")
	s := New(Options{
		Root:             root,
		Public:           true,
		NotesDir:         notes,
		RPCURL:           "http://127.0.0.1:1",
		PreviewBridgeURL: "http://127.0.0.1:1",
	})
	n := &report.Note{
		Title:    "Update the docs site link",
		Height:   2295660,
		Outcome:  report.Outcome{Success: true, GasUsed: 18420115},
		Flags:    []report.Flag{{Severity: report.High, Rule: "param-set", Message: "Sets a chain parameter (vm:p:pkg_approvers)"}},
		Pages:    []report.PageChange{{Key: "chain:params", Kind: "changed", Added: 1, Removed: 1}},
		Balances: []report.BalanceChange{},
		Caveats:  []string{"fork caveat"},
	}
	if err := s.saveCachedNote(&cachedNoteFile{
		TestProposal: "pkg_approvers_add",
		Note:         n,
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/test-note/pkg_approvers_add", nil)
	req.Header.Set("Origin", "https://foresight-gno.onrender.com")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://foresight-gno.onrender.com" {
		t.Fatalf("CORS origin = %q", got)
	}
	var out struct {
		TestProposal string              `json:"test_proposal"`
		Title        string              `json:"title"`
		Digest       string              `json:"digest"`
		Markdown     string              `json:"markdown"`
		Cached       bool                `json:"cached"`
		Flags        []report.Flag       `json:"flags"`
		Outcome      report.Outcome      `json:"outcome"`
		Pages        []report.PageChange `json:"pages"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	if out.TestProposal != "pkg_approvers_add" || out.Title != n.Title || out.Digest != n.Digest() || !out.Cached {
		t.Fatalf("response = %+v", out)
	}
	if !strings.Contains(out.Markdown, n.Digest()) || !out.Outcome.Success || len(out.Flags) != 1 || out.Flags[0].Severity != report.High {
		t.Fatalf("response note fields = %+v", out)
	}

	h := s.Handler()
	bad := []struct {
		path string
		want []int
	}{
		{"/api/test-note/", []int{400}},
		{"/api/test-note/../pkg_approvers_add", []int{400}},
		{"/api/test-note/testdata/redteam/pkg_approvers_add.gno", []int{400}},
		{"/api/test-note/pkg_approvers_add/extra", []int{400}},
		{"/api/test-note/%2e%2e%2fetc%2fpasswd", []int{400}},
		{"/api/test-note/%20pkg_approvers_add", []int{400}},
		{"/api/test-note/pkg_approvers_add.gno", []int{400, 404}},
		{"/api/test-note/unknown_name", []int{404}},
		{"/api/test-note/docs_link_member", []int{404}},
	}
	for _, c := range bad {
		r := httptest.NewRequest(http.MethodGet, c.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		okStatus := false
		for _, w := range c.want {
			if rec.Code == w {
				okStatus = true
			}
		}
		if !okStatus {
			t.Errorf("GET %s status = %d body=%s, want %v", c.path, rec.Code, rec.Body.String(), c.want)
		}
	}

	// Method is restricted and an uncached allowlisted name is a clean 404.
	r := httptest.NewRequest(http.MethodPost, "/api/test-note/pkg_approvers_add", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", rec.Code)
	}

	empty := New(Options{Root: root, Public: true, NotesDir: filepath.Join(t.TempDir(), "empty")})
	ets := httptest.NewServer(empty.Handler())
	defer ets.Close()
	eresp, err := http.Get(ets.URL + "/api/test-note/pkg_approvers_add")
	if err != nil {
		t.Fatal(err)
	}
	ebody, _ := io.ReadAll(eresp.Body)
	eresp.Body.Close()
	if eresp.StatusCode != http.StatusNotFound || !strings.Contains(string(ebody), "not cached") {
		t.Fatalf("uncached test note status = %d body = %s, want 404 not cached", eresp.StatusCode, ebody)
	}
}

func TestCachedPreviewResultNamesProposalOrTestProposal(t *testing.T) {
	n := &report.Note{
		Title:   "Update the docs site link",
		Outcome: report.Outcome{Success: true},
	}
	res := cachedPreviewResult(&cachedNoteFile{
		ProposalID: 22,
		Digest:     "abc123",
		Markdown:   "# GovDAO proposal #22",
		Note:       n,
	})
	sc, ok := res.StructuredContent.(noteJSON)
	if !ok {
		t.Fatalf("StructuredContent = %T, want noteJSON", res.StructuredContent)
	}
	if sc.ProposalID != 22 || sc.TestProposal != "" || sc.Digest != "abc123" || sc.Note != n {
		t.Fatalf("proposal structured content = %+v", sc)
	}
	if got := resultText(t, res); got != "# GovDAO proposal #22" {
		t.Fatalf("text content = %q, want cached markdown", got)
	}

	res = cachedPreviewResult(&cachedNoteFile{
		TestProposal: "pkg_approvers_add",
		Digest:       "def456",
		Markdown:     "test markdown",
		Note:         n,
	})
	sc, ok = res.StructuredContent.(noteJSON)
	if !ok {
		t.Fatalf("StructuredContent = %T, want noteJSON", res.StructuredContent)
	}
	if sc.TestProposal != "pkg_approvers_add" || sc.ProposalID != 0 || sc.Digest != "def456" {
		t.Fatalf("test proposal structured content = %+v", sc)
	}
}
