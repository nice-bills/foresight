package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nice-bills/foresight/internal/preview"
	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/watch"
)

// ErrProposalNotFound is returned when a public preview or API request names
// a GovDAO proposal that does not exist on mainnet.
var ErrProposalNotFound = errors.New("proposal not found")

// Cache outcome markers. Successful notes are written as proposal-<id>.json;
// failures and not-found results are written as proposal-<id>.err.json so a bad
// id never reruns the heavy preview.
const (
	OutcomeOK       = "ok"
	OutcomeNotFound = "not_found"
	OutcomeFailed   = "failed"

	maxNegativeCacheEntries = 200
)

var errCacheExpired = errors.New("cache entry expired")

const publicServerInstructions = "Foresight previews gno.land GovDAO proposals on a local copy of mainnet. " +
	"Use list_recent_proposals to find proposal ids and preview_proposal with a real mainnet proposal id " +
	"to see what executing it would change. Results are cached, so repeating the same preview is instant. " +
	"Previews are read-only, take about 20-30 seconds cold, and never send a mainnet transaction. " +
	"Always repeat the note's caveats: the copy is close to mainnet, not exact, and GovDAO member tiers " +
	"and validator powers are the copy's values."

// publicToolNames is the complete tool set exposed by the hosted public server.
var publicToolNames = []string{
	"status",
	"list_recent_proposals",
	"latest_notes",
	"read_note",
	"explain_flags",
	"compare_notes",
	"preview_proposal",
}

// registerPublicTools advertises only the safe read/preview tools. There is no
// preview_tx, preview_call, publish_note, snapshot, watch_once, predict_tx,
// backtest or shadow tool, and preview_proposal accepts only proposal_id.
func (s *Server) registerPublicTools(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{Name: "status", Title: "Check Foresight setup", Description: "Report whether the hosted public server is ready. Read-only; no file paths or host details."}, s.publicStatus)
	mcp.AddTool(srv, &mcp.Tool{Name: "explain_flags", Title: "Explain Foresight red flags", Description: "Explain every built-in red flag rule in plain language."}, s.explainFlags)
	mcp.AddTool(srv, &mcp.Tool{Name: "list_recent_proposals", Title: "List recent GovDAO proposals", Description: "List recent GovDAO proposals on mainnet with their id, title and status. This is read-only and cheap. Use it to find the id to pass to preview_proposal."}, s.publicListRecentProposals)
	mcp.AddTool(srv, &mcp.Tool{Name: "latest_notes", Title: "Show cached recent previews", Description: "Find recent GovDAO proposals and return their cached previews. Missing previews are listed with the preview_proposal id to run; this tool never starts a cold preview."}, s.latestNotes)
	mcp.AddTool(srv, &mcp.Tool{Name: "read_note", Title: "Read a published Foresight note", Description: "Read a fiscal note that someone published to the Foresight notes realm. Give note_id from a Foresight note page; version is optional (0 or omitted means latest). A note is a claim: re-run preview_proposal and compare digests before trusting it."}, s.publicReadNote)
	mcp.AddTool(srv, &mcp.Tool{Name: "compare_notes", Title: "Compare published notes", Description: "Read the testnet proposal page and report whether publisher report digests agree."}, s.publicCompareNotes)
	srv.AddTool(&mcp.Tool{
		Name:  "preview_proposal",
		Title: "Preview a mainnet GovDAO proposal",
		Description: "See what a real mainnet GovDAO proposal would change if it executed now, without voting or " +
			"sending anything. Give proposal_id for an existing mainnet GovDAO proposal. The preview is cached, so " +
			"a repeat costs nothing. It never sends a mainnet transaction and accepts no code or file path.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"proposal_id": map[string]any{
					"type":        "integer",
					"description": "Existing mainnet GovDAO proposal number. Required.",
				},
			},
			"required":             []string{"proposal_id"},
			"additionalProperties": false,
		},
	}, s.publicPreviewProposalTool)
}

func registerPublicPrompts(s *mcp.Server) {
	s.AddPrompt(&mcp.Prompt{Name: "should_i_vote", Description: "Review a GovDAO proposal before voting.", Arguments: []*mcp.PromptArgument{{Name: "proposal_id", Description: "GovDAO proposal number", Required: true}}}, func(_ context.Context, r *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		id := r.Params.Arguments["proposal_id"]
		return &mcp.GetPromptResult{Description: "Review a proposal with a local simulation.", Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: "Should I vote yes on GovDAO proposal " + id + "? Call preview_proposal, then explain the note and its caveats in plain language. Do not make the vote for me."}}}}, nil
	})
}

func (s *Server) publicStatus(_ context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
	state := "ready"
	if st, err := os.Stat(s.notesDir); err != nil || !st.IsDir() {
		state = "not ready"
	}
	return textResult("# Foresight status\n\nHosted public server: **" + state + "**.\n"), nil, nil
}

type publicListProposalsInput struct {
	Pages int `json:"pages,omitempty" jsonschema:"How many GovDAO list pages to read (10 proposals per page). Default 2, maximum 3."`
}

func (s *Server) publicListRecentProposals(ctx context.Context, req *mcp.CallToolRequest, in publicListProposalsInput) (*mcp.CallToolResult, any, error) {
	return s.listRecentProposals(ctx, req, listProposalsInput{Pages: in.Pages})
}

type publicReadNoteInput struct {
	NoteID  int `json:"note_id" jsonschema:"The note id shown on a Foresight note page (not the GovDAO proposal id). Required."`
	Version int `json:"version,omitempty" jsonschema:"Optional note version. Omit or 0 for the latest."`
}

func (s *Server) publicReadNote(ctx context.Context, req *mcp.CallToolRequest, in publicReadNoteInput) (*mcp.CallToolResult, any, error) {
	return s.readNote(ctx, req, readNoteInput{NoteID: in.NoteID, Version: in.Version})
}

func (s *Server) publicCompareNotes(ctx context.Context, req *mcp.CallToolRequest, in proposalInput) (*mcp.CallToolResult, any, error) {
	return s.compareNotes(ctx, req, proposalInput{ProposalID: in.ProposalID})
}

// publicPreviewInput is the only argument shape public preview_proposal
// accepts. Unknown fields (proposal_file, code, tx_file, realm, ...) are
// rejected by the strict decoder in publicPreviewProposalTool.
type publicPreviewInput struct {
	ProposalID int `json:"proposal_id"`
}

func toolError(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}
}

func (s *Server) publicPreviewProposalTool(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if req == nil || req.Params == nil {
		return toolError("proposal_id is required"), nil
	}
	var in publicPreviewInput
	raw := bytes.TrimSpace(req.Params.Arguments)
	if len(raw) == 0 {
		return toolError("proposal_id is required"), nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return toolError(fmt.Sprintf("invalid arguments: %v. Give an object with proposal_id only", err)), nil
	}
	for k := range fields {
		if k != "proposal_id" {
			return toolError(fmt.Sprintf("invalid arguments: json: unknown field %q. In hosted public mode preview_proposal accepts only proposal_id (an existing mainnet GovDAO proposal number); user-supplied code and file paths are not accepted", k)), nil
		}
	}
	if _, ok := fields["proposal_id"]; !ok {
		return toolError("proposal_id is required"), nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return toolError(fmt.Sprintf("invalid arguments: %v. In hosted public mode preview_proposal accepts only proposal_id (an existing mainnet GovDAO proposal number); user-supplied code and file paths are not accepted", err)), nil
	}
	if in.ProposalID <= 0 {
		return toolError(fmt.Sprintf("proposal_id must be a positive mainnet GovDAO proposal number, got %d", in.ProposalID)), nil
	}
	res, err := s.publicPreviewProposal(ctx, in.ProposalID)
	if err != nil {
		return toolError(err.Error()), nil
	}
	return res, nil
}

// cachedNoteFile is the on-disk cache entry for one proposal preview or one
// cached failure outcome.
type cachedNoteFile struct {
	ProposalID int          `json:"proposal_id"`
	Note       *report.Note `json:"note,omitempty"`
	Digest     string       `json:"digest,omitempty"`
	Markdown   string       `json:"markdown,omitempty"`
	CreatedAt  time.Time    `json:"created_at"`
	Outcome    string       `json:"outcome,omitempty"`
	Error      string       `json:"error,omitempty"`
	ForkHeight int64        `json:"fork_height,omitempty"`
}

func (c *cachedNoteFile) outcome() string {
	if c == nil || c.Outcome == "" {
		return OutcomeOK
	}
	return c.Outcome
}

func (s *Server) noteCachePath(id int) string {
	return filepath.Join(s.notesDir, fmt.Sprintf("proposal-%d.json", id))
}

func (s *Server) errorCachePath(id int) string {
	return filepath.Join(s.notesDir, fmt.Sprintf("proposal-%d.err.json", id))
}

func readCacheFile(path string) (*cachedNoteFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c cachedNoteFile
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("corrupt cached note %s: %w", filepath.Base(path), err)
	}
	return &c, nil
}

func (s *Server) prepareCacheEntry(c *cachedNoteFile, id int) (*cachedNoteFile, error) {
	if c == nil {
		return nil, fmt.Errorf("corrupt cached note for proposal #%d: empty", id)
	}
	if c.ProposalID == 0 {
		c.ProposalID = id
	}
	switch c.outcome() {
	case OutcomeOK:
		if c.Note == nil {
			return nil, fmt.Errorf("corrupt cached note for proposal #%d: missing note", id)
		}
		if c.Digest == "" {
			c.Digest = c.Note.Digest()
		}
		if c.ForkHeight == 0 {
			c.ForkHeight = c.Note.Height
		}
		if c.Markdown == "" {
			c.Markdown = cachedMarkdown(c)
		}
		if !c.CreatedAt.IsZero() && time.Since(c.CreatedAt) > PublicNotesTTL {
			return nil, errCacheExpired
		}
	case OutcomeNotFound, OutcomeFailed:
		if c.Error == "" {
			c.Error = fmt.Sprintf("preview unavailable for proposal #%d", id)
		}
		if c.CreatedAt.IsZero() || time.Since(c.CreatedAt) > NegativeCacheTTL {
			return nil, errCacheExpired
		}
	default:
		return nil, fmt.Errorf("corrupt cached note for proposal #%d: unknown outcome %q", id, c.Outcome)
	}
	return c, nil
}

func cachedMarkdown(c *cachedNoteFile) string {
	md := c.Note.Markdown() + fmt.Sprintf("\n_Report digest: `%s`_\n", c.Digest)
	if c.ForkHeight > 0 {
		md += fmt.Sprintf("_Fork height: %d. Cached note expires after 24h._\n", c.ForkHeight)
	}
	return md
}

// loadCacheEntry returns a fresh success, failure or not-found cache entry.
// Expired entries report errCacheExpired and missing entries os.ErrNotExist.
func (s *Server) loadCacheEntry(id int) (*cachedNoteFile, error) {
	if id <= 0 {
		return nil, fmt.Errorf("proposal id must be positive")
	}
	var firstErr error
	c, err := readCacheFile(s.noteCachePath(id))
	if err == nil {
		cc, perr := s.prepareCacheEntry(c, id)
		if perr == nil {
			return cc, nil
		}
		firstErr = perr
	} else if !errors.Is(err, os.ErrNotExist) {
		firstErr = err
	}
	c, err = readCacheFile(s.errorCachePath(id))
	if err == nil {
		cc, perr := s.prepareCacheEntry(c, id)
		if perr == nil {
			return cc, nil
		}
		if firstErr == nil {
			firstErr = perr
		}
	} else if !errors.Is(err, os.ErrNotExist) && firstErr == nil {
		firstErr = err
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return nil, os.ErrNotExist
}

// loadCachedNote loads a successful cached note only, keeping the helper used
// by older callers and tests.
func (s *Server) loadCachedNote(id int) (*cachedNoteFile, error) {
	c, err := s.loadCacheEntry(id)
	if err != nil {
		return nil, err
	}
	if c.outcome() != OutcomeOK {
		return nil, os.ErrNotExist
	}
	return c, nil
}

// loadPublicCacheEntry returns the cached entry (success or failure) for
// latest_notes without ever triggering heavy work.
func (s *Server) loadPublicCacheEntry(id int) (*cachedNoteFile, bool, error) {
	c, err := s.loadCacheEntry(id)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, errCacheExpired) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return c, true, nil
}

func (s *Server) saveCachedNote(c *cachedNoteFile) error {
	if c == nil || c.ProposalID <= 0 {
		return errors.New("refusing to save an empty cached note")
	}
	if c.Outcome == "" {
		c.Outcome = OutcomeOK
	}
	path := s.noteCachePath(c.ProposalID)
	if c.Outcome == OutcomeOK {
		if c.Note == nil {
			return errors.New("refusing to save a cached note without a note")
		}
		if c.Digest == "" {
			c.Digest = c.Note.Digest()
		}
		if c.ForkHeight == 0 {
			c.ForkHeight = c.Note.Height
		}
		if c.Markdown == "" {
			c.Markdown = cachedMarkdown(c)
		}
	} else {
		if c.Error == "" {
			return errors.New("refusing to save a cached failure without an error message")
		}
		path = s.errorCachePath(c.ProposalID)
	}
	if err := os.MkdirAll(s.notesDir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.notesDir, fmt.Sprintf(".proposal-%d-*.tmp", c.ProposalID))
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func (s *Server) negativeCacheCount() int {
	ents, err := os.ReadDir(s.notesDir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".err.json") {
			n++
		}
	}
	return n
}

func (s *Server) saveNegativeCache(id int, outcome, msg string) *cachedNoteFile {
	if outcome == OutcomeNotFound && s.negativeCacheCount() >= maxNegativeCacheEntries {
		s.logf("negative cache full; not caching not-found for #%d", id)
		return &cachedNoteFile{ProposalID: id, Outcome: outcome, Error: msg, CreatedAt: time.Now().UTC()}
	}
	c := &cachedNoteFile{
		ProposalID: id,
		Outcome:    outcome,
		Error:      msg,
		CreatedAt:  time.Now().UTC(),
	}
	if err := s.saveCachedNote(c); err != nil {
		s.logf("cache save failure #%d: %v", id, err)
	}
	return c
}

func cachedPreviewResult(c *cachedNoteFile) *mcp.CallToolResult {
	md := c.Markdown
	if md == "" {
		md = cachedMarkdown(c)
	}
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: md}},
		StructuredContent: noteJSON{Note: c.Note, Digest: c.Digest},
	}
}

// checkMainnetProposal verifies that id is an existing mainnet GovDAO
// proposal. GovDAO's detail page for an unknown id is exactly
// "# Proposal not found\n\nProposal <id> does not exist.\n"; do not match
// "does not exist" anywhere else in a real proposal body.
func (s *Server) checkMainnetProposal(id int) error {
	if id <= 0 {
		return fmt.Errorf("proposal_id must be a positive mainnet GovDAO proposal number, got %d", id)
	}
	page, err := rpc.New(s.rpcURL).Render(watch.DAOPath, strconv.Itoa(id))
	if err != nil {
		return fmt.Errorf("check GovDAO proposal #%d on mainnet: %w", id, err)
	}
	trimmed := strings.TrimSpace(page)
	exactMissing := strings.HasPrefix(trimmed, "# Proposal not found") &&
		strings.Contains(trimmed, fmt.Sprintf("Proposal %d does not exist.", id))
	if trimmed == "" || exactMissing {
		return fmt.Errorf("%w: GovDAO proposal #%d does not exist on mainnet", ErrProposalNotFound, id)
	}
	return nil
}

func (s *Server) resultFromCacheEntry(c *cachedNoteFile, cached bool) (*cachedNoteFile, bool, error) {
	switch c.outcome() {
	case OutcomeOK:
		if c.Note == nil {
			return nil, cached, fmt.Errorf("corrupt cached note for proposal #%d: missing note", c.ProposalID)
		}
		return c, cached, nil
	case OutcomeNotFound:
		msg := c.Error
		if msg == "" {
			msg = fmt.Sprintf("GovDAO proposal #%d does not exist on mainnet", c.ProposalID)
		}
		return nil, cached, fmt.Errorf("%w: %s", ErrProposalNotFound, strings.TrimPrefix(msg, ErrProposalNotFound.Error()+": "))
	case OutcomeFailed:
		return nil, cached, fmt.Errorf("preview failed for proposal #%d; cached failure, retry in about 6 hours", c.ProposalID)
	default:
		return nil, cached, fmt.Errorf("corrupt cached note for proposal #%d", c.ProposalID)
	}
}

// publicProposalNote returns the cached or freshly computed note for one real
// mainnet proposal. The bool reports whether the note came from cache. Cold
// work is rejected for nonexistent ids, cached failures never rerun, and the
// hosted public timeout is capped at PublicPreviewTimeout.
func (s *Server) publicProposalNote(ctx context.Context, id int) (*cachedNoteFile, bool, error) {
	if id <= 0 {
		return nil, false, fmt.Errorf("proposal_id must be a positive mainnet GovDAO proposal number, got %d", id)
	}
	if c, err := s.loadCacheEntry(id); err == nil {
		return s.resultFromCacheEntry(c, true)
	} else if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errCacheExpired) {
		s.logf("cache load #%d: %v", id, err)
	}
	// Cheap existence check before any heavy work or heavy-function call.
	if err := s.checkMainnetProposal(id); err != nil {
		if errors.Is(err, ErrProposalNotFound) {
			s.saveNegativeCache(id, OutcomeNotFound, err.Error())
		}
		return nil, false, err
	}
	if s.previewBridgeURL != "" {
		return s.publicProposalNoteViaBridge(ctx, id)
	}
	if err := s.cacheReady(); err != nil {
		return nil, false, err
	}
	unlock, err := s.lockPreview()
	if err != nil {
		return nil, false, err
	}
	defer unlock()
	if c, err := s.loadCacheEntry(id); err == nil {
		return s.resultFromCacheEntry(c, true)
	}
	c, err := s.computeAndCacheProposalNote(ctx, id)
	if err != nil {
		return nil, false, err
	}
	return s.resultFromCacheEntry(c, false)
}

type previewBridgeRequest struct {
	ProposalID int `json:"proposal_id"`
}

type previewBridgeResponse struct {
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

// publicProposalNoteViaBridge asks the light container's local Python bridge
// to run the heavy Modal preview function, then reloads and reads the cache
// entry the heavy function wrote.
func (s *Server) publicProposalNoteViaBridge(ctx context.Context, id int) (*cachedNoteFile, bool, error) {
	unlock, err := s.lockBridgePreview()
	if err != nil {
		return nil, false, err
	}
	defer unlock()
	if c, err := s.loadCacheEntry(id); err == nil {
		return s.resultFromCacheEntry(c, true)
	}
	body, _ := json.Marshal(previewBridgeRequest{ProposalID: id})
	// Keep the heavy request alive if the browser/client disconnects so the
	// result is still written to the cache.
	reqCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), PublicPreviewTimeout+45*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, s.previewBridgeURL, bytes.NewReader(body))
	if err != nil {
		return nil, false, fmt.Errorf("preview bridge request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: PublicPreviewTimeout + 50*time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("preview bridge unavailable, try again in a minute")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var br previewBridgeResponse
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &br)
	}
	if resp.StatusCode != http.StatusOK {
		if br.Message != "" {
			return nil, false, errors.New(br.Message)
		}
		return nil, false, fmt.Errorf("preview bridge returned HTTP %d", resp.StatusCode)
	}
	switch br.Status {
	case "limit":
		return nil, false, ErrDailyPreviewLimit
	case "not_found":
		msg := br.Message
		if msg == "" {
			msg = fmt.Sprintf("GovDAO proposal #%d does not exist on mainnet", id)
		}
		return nil, false, fmt.Errorf("%w: %s", ErrProposalNotFound, msg)
	case "ok", "failed", "":
		// Fall through and read the cache entry the heavy function wrote.
	default:
		if br.Message != "" {
			return nil, false, errors.New(br.Message)
		}
		return nil, false, fmt.Errorf("preview failed; try again later")
	}
	if c, err := s.loadCacheEntry(id); err == nil {
		return s.resultFromCacheEntry(c, false)
	} else {
		s.logf("cache load after heavy preview #%d: %v", id, err)
	}
	if br.Message != "" {
		return nil, false, errors.New(br.Message)
	}
	return nil, false, errors.New("preview finished but its cached note was not available yet; retry in a moment")
}

// computeAndCacheProposalNote runs the fork preview on a detached context so a
// client disconnect cannot cancel the run before the result is saved. It caches
// both success and failure outcomes.
func (s *Server) computeAndCacheProposalNote(ctx context.Context, id int) (*cachedNoteFile, error) {
	workCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), PublicPreviewTimeout)
	defer cancel()
	bodyFile, cleanup, err := s.fetchProposalBody(workCtx, id)
	if err != nil {
		msg := fmt.Sprintf("preview proposal #%d failed: fetch creation body: %v", id, err)
		s.logf("%s", msg)
		return s.saveNegativeCache(id, OutcomeFailed, msg), nil
	}
	defer cleanup()
	title := fmt.Sprintf("GovDAO proposal #%d", id)
	r := preview.DefaultRunner(s.root, s.logf)
	n, tm, err := r.ProposalCtx(workCtx, title, bodyFile)
	if err != nil {
		msg := fmt.Sprintf("preview proposal #%d failed: %v", id, err)
		s.logf("%s", msg)
		return s.saveNegativeCache(id, OutcomeFailed, msg), nil
	}
	s.logf("preview_proposal #%d: %s", id, tm.String())
	c := &cachedNoteFile{
		ProposalID: id,
		Note:       n,
		Digest:     n.Digest(),
		CreatedAt:  time.Now().UTC(),
		Outcome:    OutcomeOK,
		ForkHeight: n.Height,
	}
	c.Markdown = cachedMarkdown(c)
	if err := s.saveCachedNote(c); err != nil {
		return nil, fmt.Errorf("save cached note #%d: %w", id, err)
	}
	// A fresh success supersedes any older negative entry for the same id.
	_ = os.Remove(s.errorCachePath(id))
	return c, nil
}

func (s *Server) publicPreviewProposal(ctx context.Context, id int) (*mcp.CallToolResult, error) {
	c, _, err := s.publicProposalNote(ctx, id)
	if err != nil {
		return nil, err
	}
	return cachedPreviewResult(c), nil
}

// PublicPreviewOutcome is the JSON result printed by the Modal heavy worker
// CLI. It never includes internal paths or host details.
type PublicPreviewOutcome struct {
	ProposalID int    `json:"proposal_id"`
	Outcome    string `json:"outcome"`
	Error      string `json:"error,omitempty"`
	Cached     bool   `json:"cached"`
}

// PreviewNoteWorker computes one public proposal note and caches success or
// failure. It is the heavy half of the hosted Modal split (called by the
// `foresight preview-note` CLI inside the heavy function).
func (s *Server) PreviewNoteWorker(ctx context.Context, id int) (PublicPreviewOutcome, error) {
	if id <= 0 {
		return PublicPreviewOutcome{}, fmt.Errorf("proposal_id must be a positive mainnet GovDAO proposal number, got %d", id)
	}
	if c, err := s.loadCacheEntry(id); err == nil {
		return PublicPreviewOutcome{ProposalID: id, Outcome: c.outcome(), Error: c.Error, Cached: true}, nil
	} else if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errCacheExpired) {
		s.logf("cache load #%d: %v", id, err)
	}
	if err := s.checkMainnetProposal(id); err != nil {
		if errors.Is(err, ErrProposalNotFound) {
			c := s.saveNegativeCache(id, OutcomeNotFound, err.Error())
			return PublicPreviewOutcome{ProposalID: id, Outcome: c.Outcome, Error: c.Error}, nil
		}
		return PublicPreviewOutcome{}, err
	}
	if err := s.cacheReady(); err != nil {
		return PublicPreviewOutcome{}, err
	}
	unlock, err := s.lockPreview()
	if err != nil {
		return PublicPreviewOutcome{}, err
	}
	defer unlock()
	if c, err := s.loadCacheEntry(id); err == nil {
		return PublicPreviewOutcome{ProposalID: id, Outcome: c.outcome(), Error: c.Error, Cached: true}, nil
	}
	c, err := s.computeAndCacheProposalNote(ctx, id)
	if err != nil {
		return PublicPreviewOutcome{}, err
	}
	return PublicPreviewOutcome{ProposalID: id, Outcome: c.Outcome, Error: c.Error}, nil
}
