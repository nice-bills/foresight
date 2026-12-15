package mcpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nice-bills/foresight/internal/report"
)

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

func (l *rateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.buckets[key]
	if b == nil {
		// Keep the map bounded if many addresses ever hit the server.
		if len(l.buckets) > 10000 {
			for k, old := range l.buckets {
				if now.Sub(old.last) > 10*time.Minute {
					delete(l.buckets, k)
				}
			}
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

func clientIP(r *http.Request) string {
	for _, h := range []string{"X-Modal-Client-IP", "Fly-Client-IP", "X-Forwarded-For", "X-Real-IP"} {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" {
			if i := strings.IndexByte(v, ','); i >= 0 {
				v = strings.TrimSpace(v[:i])
			}
			if v != "" {
				return v
			}
		}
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
// /api/proposals and /api/note/{id}, with CORS, a per-IP rate limit and a
// request body cap.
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
		if !limiter.allow(clientIP(r)) {
			w.Header().Set("Retry-After", "60")
			writeJSONError(w, http.StatusTooManyRequests, "rate limit exceeded; retry in a minute")
			return
		}
		if r.ContentLength > MaxHTTPRequestBody {
			writeJSONError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("request body exceeds %d bytes", MaxHTTPRequestBody))
			return
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, MaxHTTPRequestBody)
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
	pages, err := listPageCount(pages)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	out, err := s.fetchRecentProposals(r.Context(), pages, s.rpcURL)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type apiNoteResponse struct {
	ProposalID int       `json:"proposal_id"`
	Title      string    `json:"title"`
	Digest     string    `json:"digest"`
	Markdown   string    `json:"markdown"`
	Cached     bool      `json:"cached"`
	CreatedAt  time.Time `json:"created_at"`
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
		switch {
		case errors.Is(err, ErrProposalNotFound):
			writeJSONError(w, http.StatusNotFound, err.Error())
		case strings.Contains(err.Error(), "fork cache is missing"), strings.Contains(err.Error(), "fork cache is incomplete"):
			writeJSONError(w, http.StatusServiceUnavailable, err.Error())
		default:
			if errors.Is(err, io.ErrUnexpectedEOF) {
				writeJSONError(w, http.StatusBadRequest, "request failed: "+err.Error())
				return
			}
			writeJSONError(w, http.StatusInternalServerError, err.Error())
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
