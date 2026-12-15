package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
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
	if len(props) != 1 {
		t.Fatalf("preview_proposal properties = %v, want only proposal_id", props)
	}
	if _, ok := props["proposal_id"]; !ok {
		t.Fatalf("preview_proposal has no proposal_id: %v", props)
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
