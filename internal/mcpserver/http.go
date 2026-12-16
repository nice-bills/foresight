package mcpserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nice-bills/foresight/internal/report"
)

var httpRequestCounter atomic.Uint64

const (
	// MaxHTTPRequestBody caps every HTTP request body (MCP JSON-RPC messages
	// are tiny; this leaves plenty of room while preventing memory abuse).
	MaxHTTPRequestBody = 1 << 20
	// defaultRequestsPerMinute and defaultRequestBurst are the simple per-IP
	// limit for all hosted HTTP routes.
	defaultRequestsPerMinute = 60
	defaultRequestBurst      = 20
)

// rateLimiter is a small in-memory per-IP token bucket. One container serves
// the hosted app, so process-local state is enough.
type rateLimiter struct {
	mu      sync.Mutex
	rate    float64 // tokens per second
	burst   float64
	buckets map[string]*rateBucket
	now     func() time.Time
}

type rateBucket struct {
	tokens float64
	last   time.Time
}

func newRateLimiter(perMinute, burst int) *rateLimiter {
	return &rateLimiter{
		rate:    float64(perMinute) / 60,
		burst:   float64(burst),
		buckets: map[string]*rateBucket{},
		now:     time.Now,
	}
}

const maxRateLimitBuckets = 10000

func (l *rateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.buckets[key]
	if b == nil {
		// Keep the map hard-bounded if many addresses ever hit the server.
		if len(l.buckets) >= maxRateLimitBuckets {
			for k, old := range l.buckets {
				if now.Sub(old.last) > 10*time.Minute {
					delete(l.buckets, k)
				}
			}
		}
		if len(l.buckets) >= maxRateLimitBuckets {
			return false
		}
		b = &rateBucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens += now.Sub(b.last).Seconds() * l.rate
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// clientIP returns the peer address Modal's proxy appended. A client can set
// the left entries of X-Forwarded-For, so only the rightmost entry is trusted;
// if no proxy header is present, RemoteAddr is used. Client-supplied
// Fly-Client-IP, X-Modal-Client-IP and X-Real-IP are never trusted.
func clientIP(r *http.Request) string {
	var last string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		for _, part := range strings.Split(v, ",") {
			if p := strings.TrimSpace(part); p != "" {
				last = p
			}
		}
	}
	if last != "" {
		return last
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	if r.RemoteAddr == "" {
		return "unknown"
	}
	return r.RemoteAddr
}

// Handler serves MCP over streamable HTTP at /mcp and the small JSON API at
// /api/proposals, /api/note/{id} and /api/test-note/{name}, with CORS, a
// per-IP rate limit and a request body cap.
func (s *Server) Handler() http.Handler {
	srv := s.newServer()
	mcpHandler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{
			Stateless:    true,
			JSONResponse: true,
		},
	)
	limiter := newRateLimiter(defaultRequestsPerMinute, defaultRequestBurst)
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcpHandler)
	mux.HandleFunc("/api/proposals", s.handleAPIProposals)
	mux.HandleFunc("/api/note/", s.handleAPINote)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			methodNotAllowed(w, "GET, HEAD, OPTIONS")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "foresight"})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.setCORS(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		peer := clientIP(r)
		if !limiter.allow(peer) {
			s.logf("rate limit hit client=%s %s %s", peer, r.Method, r.URL.Path)
			w.Header().Set("Retry-After", "60")
			writeJSONError(w, http.StatusTooManyRequests, "rate limit exceeded; retry in a minute")
			return
		}
		if s.public {
			xff := r.Header.Get("X-Forwarded-For")
			if len(xff) > 200 {
				xff = xff[:200]
			}
			s.logf("http %s %s client=%s remote=%s xff=%q", r.Method, r.URL.Path, peer, r.RemoteAddr, xff)
		}
		if r.ContentLength > MaxHTTPRequestBody {
			writeJSONError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("request body exceeds %d bytes", MaxHTTPRequestBody))
			return
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, MaxHTTPRequestBody)
		}
		// The MCP SDK accepts JSON-RPC batches when the protocol version header
		// is missing or old. One HTTP request must carry one JSON-RPC call.
		if r.Method == http.MethodPost && r.URL.Path == "/mcp" && r.Body != nil {
			buf, err := io.ReadAll(r.Body)
			if err != nil {
				var maxErr *http.MaxBytesError
				if errors.As(err, &maxErr) {
					writeJSONError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("request body exceeds %d bytes", MaxHTTPRequestBody))
					return
				}
				writeJSONError(w, http.StatusBadRequest, "could not read request body")
				return
			}
			trimmed := bytes.TrimSpace(buf)
			if len(trimmed) > 0 && trimmed[0] == '[' {
				writeJSONError(w, http.StatusBadRequest, "JSON-RPC batch requests are not allowed; send one request at a time")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(buf))
		}
		// Route /api/test-note/ before ServeMux so literal ".." segments reach
		// the handler and are rejected with 400 instead of a clean-path redirect.
		if strings.HasPrefix(r.URL.Path, "/api/test-note/") {
			s.handleAPITestNote(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) setCORS(w http.ResponseWriter, r *http.Request) {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return
	}
	if origin == s.corsOrigin {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Add("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Mcp-Session-Id, Mcp-Protocol-Version, Last-Event-ID")
		w.Header().Set("Access-Control-Max-Age", "600")
	}
}

func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func (s *Server) handleAPIProposals(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w, "GET, HEAD, OPTIONS")
		return
	}
	pages := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("pages")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "pages must be an integer")
			return
		}
		pages = n
	}
	pages, err := listPageCountFor(pages, s.public)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	out, err := s.fetchRecentProposalsCached(r.Context(), pages, s.rpcURL)
	if err != nil {
		s.logf("api proposals: %v", err)
		writeJSONError(w, http.StatusBadGateway, "could not read GovDAO proposals from mainnet; try again shortly")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type apiNoteResponse struct {
	ProposalID   int       `json:"proposal_id,omitempty"`
	TestProposal string    `json:"test_proposal,omitempty"`
	Title        string    `json:"title"`
	Digest       string    `json:"digest"`
	Markdown     string    `json:"markdown"`
	Cached       bool      `json:"cached"`
	CreatedAt    time.Time `json:"created_at"`
	*report.Note
}

func (s *Server) handleAPINote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w, "GET, HEAD, OPTIONS")
		return
	}
	raw := strings.TrimPrefix(r.URL.Path, "/api/note/")
	if raw == "" || strings.Contains(raw, "/") {
		writeJSONError(w, http.StatusBadRequest, "note id must be one positive integer proposal id")
		return
	}
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "note id must be one positive integer proposal id")
		return
	}
	c, cached, err := s.publicProposalNote(r.Context(), id)
	if err != nil {
		reqID := fmt.Sprintf("%d", httpRequestCounter.Add(1))
		switch {
		case errors.Is(err, ErrPreviewRunning):
			w.Header().Set("Retry-After", "30")
			writeJSON(w, http.StatusAccepted, map[string]any{"status": "running", "retry_after": 30})
		case errors.Is(err, ErrProposalNotFound):
			writeJSONError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, ErrPreviewBusy):
			w.Header().Set("Retry-After", "60")
			writeJSONError(w, http.StatusServiceUnavailable, err.Error())
		case errors.Is(err, ErrDailyPreviewLimit):
			writeJSONError(w, http.StatusTooManyRequests, err.Error())
		case errors.Is(err, io.ErrUnexpectedEOF):
			writeJSONError(w, http.StatusBadRequest, "request failed; try again")
		case strings.Contains(err.Error(), "fork cache is missing"), strings.Contains(err.Error(), "fork cache is incomplete"):
			s.logf("request %s: api note %d: %v", reqID, id, err)
			writeJSONError(w, http.StatusServiceUnavailable, "preview service is not ready; request id "+reqID)
		default:
			s.logf("request %s: api note %d: %v", reqID, id, err)
			writeJSONError(w, http.StatusInternalServerError, "internal error; request id "+reqID)
		}
		return
	}
	writeJSON(w, http.StatusOK, apiNoteResponse{
		ProposalID: c.ProposalID,
		Title:      c.Note.Title,
		Digest:     c.Digest,
		Markdown:   c.Markdown,
		Cached:     cached,
		CreatedAt:  c.CreatedAt,
		Note:       c.Note,
	})
}

// handleAPITestNote serves GET /api/test-note/<name>: the precomputed cached
// note for one allowlisted red-team test proposal. It is a pure cache read:
// unlike /api/note/<id> it never starts a heavy preview, touches the fork or
// counts toward the daily cap. Unknown names return 404 and paths or traversal
// attempts return 400.
func (s *Server) handleAPITestNote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w, "GET, HEAD, OPTIONS")
		return
	}
	raw := strings.TrimPrefix(r.URL.Path, "/api/test-note/")
	if raw == "" || strings.ContainsAny(raw, `/\`) || strings.Contains(raw, "..") || raw != strings.TrimSpace(raw) {
		writeJSONError(w, http.StatusBadRequest, "test_proposal must be one bare allowlist name")
		return
	}
	tp, err := s.requireTestProposal(raw)
	if err != nil {
		if strings.Contains(err.Error(), "not in the fixed allowlist") {
			writeJSONError(w, http.StatusNotFound, err.Error())
		} else {
			writeJSONError(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	c, err := s.publicTestProposalNote(tp.Name)
	if err != nil {
		if strings.Contains(err.Error(), "is not cached yet") {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		reqID := fmt.Sprintf("%d", httpRequestCounter.Add(1))
		s.logf("request %s: api test-note %s: %v", reqID, tp.Name, err)
		writeJSONError(w, http.StatusInternalServerError, "internal error; request id "+reqID)
		return
	}
	writeJSON(w, http.StatusOK, apiNoteResponse{
		TestProposal: tp.Name,
		Title:        c.Note.Title,
		Digest:       c.Digest,
		Markdown:     c.Markdown,
		Cached:       true,
		CreatedAt:    c.CreatedAt,
		Note:         c.Note,
	})
}
