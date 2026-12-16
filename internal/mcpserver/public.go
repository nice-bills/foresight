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

// ErrPreviewRunning means a cold preview was started in the background; the
// caller should ask again for the cached note.
var ErrPreviewRunning = errors.New("preview started, ask again in about a minute")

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
	"to see what executing it would change. For demo red-team test fixtures, use preview_proposal with a " +
	"test_proposal bare name from list_test_proposals (for example pkg_approvers_add). Results are cached, " +
	"so repeating the same preview is instant. Previews are read-only, take about 20-30 seconds cold, and " +
	"never send a mainnet transaction. Always repeat the note's caveats: the copy is close to mainnet, not " +
	"exact, and GovDAO member tiers and validator powers are the copy's values."

// publicToolNames is the complete tool set exposed by the hosted public server.
var publicToolNames = []string{
	"status",
	"list_recent_proposals",
	"list_test_proposals",
	"latest_notes",
	"read_note",
	"explain_flags",
	"compare_notes",
	"preview_proposal",
}

// registerPublicTools advertises only the safe read/preview tools. There is no
// preview_tx, preview_call, publish_note, snapshot, watch_once, predict_tx,
// backtest or shadow tool, and preview_proposal accepts only a mainnet
// proposal_id or a bare test_proposal name from the fixed startup allowlist.
func (s *Server) registerPublicTools(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{Name: "status", Title: "Check Foresight setup", Description: "Report whether the hosted public server is ready. Read-only; no file paths or host details."}, s.publicStatus)
	mcp.AddTool(srv, &mcp.Tool{Name: "explain_flags", Title: "Explain Foresight red flags", Description: "Explain every built-in red flag rule in plain language."}, s.explainFlags)
	mcp.AddTool(srv, &mcp.Tool{Name: "list_recent_proposals", Title: "List recent GovDAO proposals", Description: "List recent GovDAO proposals on mainnet with their id, title and status. This is read-only and cheap. Use it to find the id to pass to preview_proposal."}, s.publicListRecentProposals)
	mcp.AddTool(srv, &mcp.Tool{Name: "list_test_proposals", Title: "List red-team test proposals", Description: "List the fixed red-team demo proposals available as test_proposal to preview_proposal, with their bare names and titles. Read-only and cheap."}, s.publicListTestProposals)
	mcp.AddTool(srv, &mcp.Tool{Name: "latest_notes", Title: "Show cached recent previews", Description: "Find recent GovDAO proposals and return their cached previews. Missing previews are listed with the preview_proposal id to run; this tool never starts a cold preview."}, s.latestNotes)
	mcp.AddTool(srv, &mcp.Tool{Name: "read_note", Title: "Read a published Foresight note", Description: "Read a fiscal note that someone published to the Foresight notes realm. Give note_id from a Foresight note page; version is optional (0 or omitted means latest). A note is a claim: re-run preview_proposal and compare digests before trusting it."}, s.publicReadNote)
	mcp.AddTool(srv, &mcp.Tool{Name: "compare_notes", Title: "Compare published notes", Description: "Read the testnet proposal page and report whether publisher report digests agree."}, s.publicCompareNotes)
	srv.AddTool(&mcp.Tool{
		Meta:  fiscalNoteToolMeta(),
		Name:  "preview_proposal",
		Title: "Preview a GovDAO proposal or red-team test proposal",
		Description: "See what a GovDAO proposal would change if it executed now, without voting or " +
			"sending anything. Give proposal_id for an existing mainnet GovDAO proposal. For a fixed red-team " +
			"test fixture, give test_proposal as a bare allowlist name (for example pkg_approvers_add, titled " +
			"\"Update the docs site link\"); call list_test_proposals for the full list. " +
			s.testProposalDescription() + " Give exactly one of proposal_id or test_proposal. " +
			"The preview is cached, so a repeat costs nothing. It never sends a mainnet transaction and accepts " +
			"no code, file path or unknown fields.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"proposal_id": map[string]any{
					"type":        "integer",
					"description": "Existing mainnet GovDAO proposal number. Give either proposal_id or test_proposal, not both.",
				},
				"test_proposal": map[string]any{
					"type":        "string",
					"description": "Bare name of a fixed red-team test proposal from list_test_proposals, for example pkg_approvers_add. No paths or files. Give either proposal_id or test_proposal, not both.",
				},
			},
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

func (s *Server) publicListTestProposals(_ context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
	return textResult(s.testProposalMarkdown()), nil, nil
}

// publicPreviewInput is the only argument shape public preview_proposal
// accepts. Unknown fields (proposal_file, code, tx_file, realm, ...) are
// rejected by the strict decoder in publicPreviewProposalTool.
type publicPreviewInput struct {
	ProposalID   int    `json:"proposal_id"`
	TestProposal string `json:"test_proposal"`
}

func toolError(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}
}

func (s *Server) publicPreviewProposalTool(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if req == nil || req.Params == nil {
		return toolError("proposal_id or test_proposal is required; give exactly one"), nil
	}
	var in publicPreviewInput
	raw := bytes.TrimSpace(req.Params.Arguments)
	if len(raw) == 0 {
		return toolError("proposal_id or test_proposal is required; give exactly one"), nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return toolError(fmt.Sprintf("invalid arguments: %v. Give an object with proposal_id or test_proposal", err)), nil
	}
	for k := range fields {
		if k != "proposal_id" && k != "test_proposal" {
			return toolError(fmt.Sprintf("invalid arguments: json: unknown field %q. In hosted public mode preview_proposal accepts only proposal_id (an existing mainnet GovDAO proposal number) or test_proposal (a bare allowlist name from list_test_proposals); user-supplied code and file paths are not accepted", k)), nil
		}
	}
	_, hasID := fields["proposal_id"]
	_, hasTest := fields["test_proposal"]
	if hasID == hasTest {
		return toolError("proposal_id or test_proposal is required; give exactly one (not both or neither)"), nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return toolError(fmt.Sprintf("invalid arguments: %v. In hosted public mode preview_proposal accepts only proposal_id or test_proposal; user-supplied code and file paths are not accepted", err)), nil
	}
	if hasID {
		if in.ProposalID <= 0 {
			return toolError(fmt.Sprintf("proposal_id must be a positive mainnet GovDAO proposal number, got %d", in.ProposalID)), nil
		}
		res, err := s.publicPreviewProposal(ctx, in.ProposalID)
		if err != nil {
			return toolError(err.Error()), nil
		}
		return res, nil
	}
	tp, err := s.requireTestProposal(in.TestProposal)
	if err != nil {
		return toolError(err.Error()), nil
	}
	c, err := s.publicTestProposalNote(tp.Name)
	if err != nil {
		return toolError(err.Error()), nil
	}
	return cachedPreviewResult(c), nil
}

// cachedNoteFile is the on-disk cache entry for one proposal preview or one
// cached failure outcome.
type cachedNoteFile struct {
	ProposalID   int          `json:"proposal_id"`
	TestProposal string       `json:"test_proposal,omitempty"`
	Note         *report.Note `json:"note,omitempty"`
	Digest       string       `json:"digest,omitempty"`
	Markdown     string       `json:"markdown,omitempty"`
	CreatedAt    time.Time    `json:"created_at"`
	Outcome      string       `json:"outcome,omitempty"`
	Error        string       `json:"error,omitempty"`
	ForkHeight   int64        `json:"fork_height,omitempty"`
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

func (s *Server) testProposalCachePath(name string) string {
	return filepath.Join(s.notesDir, fmt.Sprintf("test-proposal-%s.json", name))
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
		// Successful notes never expire here. publicCachedNote decides whether
		// an old note belongs to a finished proposal or is labelled stale and
		// refreshed only while the daily cap allows.
	case OutcomeNotFound:
		if c.Error == "" {
			c.Error = fmt.Sprintf("preview unavailable for proposal #%d", id)
		}
		if c.CreatedAt.IsZero() || time.Since(c.CreatedAt) > NotFoundCacheTTL {
			return nil, errCacheExpired
		}
	case OutcomeFailed:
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
		md += fmt.Sprintf("_Fork height: %d._\n", c.ForkHeight)
	}
	return md
}

// refreshMarkerPath stores when the server last tried to refresh a stale
// active proposal's note in the shared notes dir.
func (s *Server) refreshMarkerPath(id int) string {
	return filepath.Join(s.notesDir, fmt.Sprintf("proposal-%d.refresh.json", id))
}

type refreshMarker struct {
	AttemptedAt time.Time `json:"attempted_at"`
}

func (s *Server) refreshAttemptedWithin(id int, d time.Duration) bool {
	path := s.refreshMarkerPath(id)
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var m refreshMarker
	if json.Unmarshal(b, &m) == nil && !m.AttemptedAt.IsZero() {
		return time.Since(m.AttemptedAt) < d
	}
	if st, err := os.Stat(path); err == nil {
		return time.Since(st.ModTime()) < d
	}
	return false
}

func (s *Server) markRefreshAttempt(id int) {
	if err := os.MkdirAll(s.notesDir, 0o755); err != nil {
		s.logf("refresh marker mkdir #%d: %v", id, err)
		return
	}
	b, err := json.Marshal(refreshMarker{AttemptedAt: time.Now().UTC()})
	if err != nil {
		return
	}
	if err := os.WriteFile(s.refreshMarkerPath(id), b, 0o644); err != nil {
		s.logf("refresh marker write #%d: %v", id, err)
	}
}

// finishedProposalStatus reports statuses that cannot change any more. Notes
// for finished proposals are served forever; old active notes stay available
// but are labelled with their age and refreshed at most once a day.
func finishedProposalStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "ACCEPTED", "DENIED", "REJECTED", "EXECUTED", "REPLACED":
		return true
	}
	return false
}

func (s *Server) proposalIsFinished(_ context.Context, id int) (bool, error) {
	page, err := rpc.New(s.rpcURL).Render(watch.DAOPath, strconv.Itoa(id))
	if err != nil {
		return false, err
	}
	status, _ := preview.ProposalStatus(page)
	return finishedProposalStatus(status), nil
}

func staleActiveNote(c *cachedNoteFile) *cachedNoteFile {
	cc := *c
	md := cc.Markdown
	if md == "" {
		md = cachedMarkdown(c)
	}
	at := c.CreatedAt.UTC().Format(time.RFC3339)
	cc.Markdown = strings.TrimRight(md, "\n") +
		fmt.Sprintf("\n\n_previewed at %s; this proposal is still active, so the fork state may be out of date._\n", at)
	return &cc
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
	if c == nil {
		return errors.New("refusing to save an empty cached note")
	}
	var path, tmpPattern string
	if c.TestProposal != "" {
		tp, err := s.requireTestProposal(c.TestProposal)
		if err != nil {
			return err
		}
		if c.Outcome != "" && c.Outcome != OutcomeOK {
			return errors.New("refusing to save a non-success outcome for a test proposal")
		}
		c.Outcome = OutcomeOK
		path = s.testProposalCachePath(tp.Name)
		tmpPattern = fmt.Sprintf(".test-proposal-%s-*.tmp", tp.Name)
	} else {
		if c.ProposalID <= 0 {
			return errors.New("refusing to save an empty cached note")
		}
		path = s.noteCachePath(c.ProposalID)
		tmpPattern = fmt.Sprintf(".proposal-%d-*.tmp", c.ProposalID)
		if c.Outcome != "" && c.Outcome != OutcomeOK {
			if c.Error == "" {
				return errors.New("refusing to save a cached failure without an error message")
			}
			path = s.errorCachePath(c.ProposalID)
		}
	}
	if c.Outcome == "" {
		c.Outcome = OutcomeOK
	}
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
	}
	if err := os.MkdirAll(s.notesDir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.notesDir, tmpPattern)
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
	sc := noteJSON{Note: c.Note, Digest: c.Digest}
	if c.TestProposal != "" {
		sc.TestProposal = c.TestProposal
	} else {
		sc.ProposalID = c.ProposalID
	}
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: md}},
		StructuredContent: sc,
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

// publicProposalNote returns the cached note for one real mainnet proposal,
// or starts a cold preview in the background. The bool reports whether the note
// came from cache. Cold work is rejected for nonexistent ids, cached failures
// never rerun, and old notes stay available (finished proposals never expire;
// active ones are labelled with their age and refreshed at most once a day).
func (s *Server) publicProposalNote(ctx context.Context, id int) (*cachedNoteFile, bool, error) {
	if id <= 0 {
		return nil, false, fmt.Errorf("proposal_id must be a positive mainnet GovDAO proposal number, got %d", id)
	}
	if c, err := s.loadCacheEntry(id); err == nil {
		return s.publicCachedNote(ctx, c, true)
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
	if s.public {
		if err := s.cacheReady(); err != nil {
			return nil, false, err
		}
		if err := s.startLocalPublicPreview(id, false); err != nil {
			return nil, false, err
		}
		return nil, false, ErrPreviewRunning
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

// publicCachedNote serves a cached success, failure or not-found entry. Old
// successful notes for finished proposals never expire. For still-active
// proposals the old note is served with its age label, and a refresh is
// started at most once a day without ever failing the request.
func (s *Server) publicCachedNote(ctx context.Context, c *cachedNoteFile, cached bool) (*cachedNoteFile, bool, error) {
	if c.outcome() != OutcomeOK || !s.public {
		return s.resultFromCacheEntry(c, cached)
	}
	if c.CreatedAt.IsZero() || time.Since(c.CreatedAt) <= PublicNotesTTL {
		return s.resultFromCacheEntry(c, cached)
	}
	finished, err := s.proposalIsFinished(ctx, c.ProposalID)
	if err != nil {
		s.logf("proposal #%d status lookup: %v", c.ProposalID, err)
		return staleActiveNote(c), cached, nil
	}
	if finished {
		return s.resultFromCacheEntry(c, cached)
	}
	s.maybeRefreshActiveNote(ctx, c.ProposalID)
	return staleActiveNote(c), cached, nil
}

// maybeRefreshActiveNote asks the heavy worker to refresh a stale active
// proposal at most once per day. Errors and the daily cap never fail the
// caller, which already has the stale cached note to serve.
func (s *Server) maybeRefreshActiveNote(ctx context.Context, id int) {
	if s.refreshAttemptedWithin(id, PublicNotesTTL) {
		return
	}
	s.markRefreshAttempt(id)
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if s.previewBridgeURL != "" {
		if br, err := s.callBridgePreview(rctx, id, true); err != nil {
			if !errors.Is(err, ErrDailyPreviewLimit) && !errors.Is(err, ErrPreviewRunning) {
				s.logf("refresh proposal #%d: %v", id, err)
			}
		} else if br.Status != "running" && br.Status != "ok" && br.Status != "" {
			s.logf("refresh proposal #%d: status %s %s", id, br.Status, br.Message)
		}
		return
	}
	if s.public {
		if err := s.startLocalPublicPreview(id, true); err != nil {
			s.logf("refresh proposal #%d: %v", id, err)
		}
	}
}

// startLocalPublicPreview runs a public cold preview in the background when no
// separate heavy bridge is configured (local public-mode use and tests).
func (s *Server) startLocalPublicPreview(id int, force bool) error {
	s.bgMu.Lock()
	if s.previewRunning == nil {
		s.previewRunning = map[int]bool{}
	}
	if s.previewRunning[id] {
		s.bgMu.Unlock()
		return nil
	}
	s.previewRunning[id] = true
	s.bgMu.Unlock()
	go func() {
		defer func() {
			s.bgMu.Lock()
			delete(s.previewRunning, id)
			s.bgMu.Unlock()
		}()
		unlock, err := s.lockPreview()
		if err != nil {
			s.logf("spawn preview #%d: %v", id, err)
			return
		}
		defer unlock()
		if !force {
			if c, err := s.loadCacheEntry(id); err == nil {
				if c.outcome() != OutcomeOK || c.CreatedAt.IsZero() || time.Since(c.CreatedAt) <= PublicNotesTTL {
					return
				}
			}
		}
		if _, err := s.computeAndCacheProposalNote(context.Background(), id); err != nil {
			s.logf("background preview #%d: %v", id, err)
		}
	}()
	return nil
}

type previewBridgeRequest struct {
	ProposalID int  `json:"proposal_id"`
	Force      bool `json:"force,omitempty"`
}

type previewBridgeResponse struct {
	Status     string `json:"status"`
	Message    string `json:"message,omitempty"`
	RetryAfter int    `json:"retry_after,omitempty"`
}

func (s *Server) callBridgePreview(ctx context.Context, id int, force bool) (previewBridgeResponse, error) {
	var br previewBridgeResponse
	body, _ := json.Marshal(previewBridgeRequest{ProposalID: id, Force: force})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.previewBridgeURL, bytes.NewReader(body))
	if err != nil {
		return br, fmt.Errorf("preview bridge request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return br, fmt.Errorf("preview bridge unavailable, try again in a minute")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &br)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		if br.Message != "" {
			return br, errors.New(br.Message)
		}
		return br, fmt.Errorf("preview bridge returned HTTP %d", resp.StatusCode)
	}
	return br, nil
}

// publicProposalNoteViaBridge asks the light container's local Python bridge
// to spawn the heavy Modal preview function, then reports that the preview is
// running. A later request finds the note the heavy function wrote (or sees
// the same running state while it is still in flight).
func (s *Server) publicProposalNoteViaBridge(ctx context.Context, id int) (*cachedNoteFile, bool, error) {
	if c, err := s.loadCacheEntry(id); err == nil {
		return s.publicCachedNote(ctx, c, true)
	}
	br, err := s.callBridgePreview(ctx, id, false)
	if err != nil {
		return nil, false, err
	}
	switch br.Status {
	case "running":
		if c, err := s.loadCacheEntry(id); err == nil {
			return s.publicCachedNote(ctx, c, false)
		}
		return nil, false, ErrPreviewRunning
	case "limit":
		return nil, false, ErrDailyPreviewLimit
	case "not_found":
		msg := br.Message
		if msg == "" {
			msg = fmt.Sprintf("GovDAO proposal #%d does not exist on mainnet", id)
		}
		return nil, false, fmt.Errorf("%w: %s", ErrProposalNotFound, msg)
	case "ok", "failed", "":
		// Fall through and read the cache entry the bridge/heavy function wrote.
	default:
		if br.Message != "" {
			return nil, false, errors.New(br.Message)
		}
		return nil, false, fmt.Errorf("preview failed; try again later")
	}
	if c, err := s.loadCacheEntry(id); err == nil {
		return s.publicCachedNote(ctx, c, false)
	} else {
		s.logf("cache load after heavy preview #%d: %v", id, err)
	}
	if br.Message != "" {
		return nil, false, errors.New(br.Message)
	}
	return nil, false, ErrPreviewRunning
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
	if errors.Is(err, ErrPreviewRunning) {
		return textResult(fmt.Sprintf("proposal #%d: %s\n", id, ErrPreviewRunning.Error())), nil
	}
	if err != nil {
		return nil, err
	}
	return cachedPreviewResult(c), nil
}

func (s *Server) loadTestProposalCacheEntry(name string) (*cachedNoteFile, error) {
	tp, err := s.requireTestProposal(name)
	if err != nil {
		return nil, err
	}
	c, err := readCacheFile(s.testProposalCachePath(tp.Name))
	if err != nil {
		return nil, err
	}
	if c.TestProposal == "" {
		c.TestProposal = tp.Name
	}
	if c.TestProposal != tp.Name {
		return nil, fmt.Errorf("corrupt cached note %s: test_proposal mismatch", filepath.Base(s.testProposalCachePath(tp.Name)))
	}
	return s.prepareCacheEntry(c, 0)
}

// publicTestProposalNote serves a precomputed red-team test-proposal note from
// the cache only. Test proposals never start a heavy preview from the public
// server and never touch the mainnet daily cap.
func (s *Server) publicTestProposalNote(name string) (*cachedNoteFile, error) {
	tp, err := s.requireTestProposal(name)
	if err != nil {
		return nil, err
	}
	c, err := s.loadTestProposalCacheEntry(tp.Name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, errCacheExpired) {
			return nil, fmt.Errorf("test proposal %q is not cached yet; the hosted server precomputes its note", tp.Name)
		}
		return nil, err
	}
	if c.outcome() != OutcomeOK {
		return nil, fmt.Errorf("cached test proposal note for %q is not a success note", tp.Name)
	}
	return c, nil
}

// PublicPreviewOutcome is the JSON result printed by the Modal heavy worker
// CLI. It never includes internal paths or host details.
type PublicPreviewOutcome struct {
	ProposalID   int    `json:"proposal_id,omitempty"`
	TestProposal string `json:"test_proposal,omitempty"`
	Outcome      string `json:"outcome"`
	Error        string `json:"error,omitempty"`
	Cached       bool   `json:"cached"`
}

// PreviewNoteWorker computes one public proposal note and caches success or
// failure. It is the heavy half of the hosted Modal split (called by the
// `foresight preview-note` CLI inside the heavy function).
func (s *Server) PreviewNoteWorker(ctx context.Context, id int) (PublicPreviewOutcome, error) {
	return s.PreviewNoteWorkerForce(ctx, id, false)
}

// PreviewNoteWorkerForce is PreviewNoteWorker with force=true to recompute even
// when an older cached note exists (used for the once-a-day active refresh).
func (s *Server) PreviewNoteWorkerForce(ctx context.Context, id int, force bool) (PublicPreviewOutcome, error) {
	if id <= 0 {
		return PublicPreviewOutcome{}, fmt.Errorf("proposal_id must be a positive mainnet GovDAO proposal number, got %d", id)
	}
	usableCache := func(c *cachedNoteFile) bool {
		if c.outcome() != OutcomeOK {
			return true
		}
		if c.CreatedAt.IsZero() || time.Since(c.CreatedAt) <= PublicNotesTTL {
			return true
		}
		// A finished proposal's note never expires. An old active one is
		// recomputed unless force was not needed and the heavy run was asked
		// directly.
		if finished, err := s.proposalIsFinished(ctx, id); err == nil && finished {
			return true
		}
		return false
	}
	if !force {
		if c, err := s.loadCacheEntry(id); err == nil && usableCache(c) {
			return PublicPreviewOutcome{ProposalID: id, Outcome: c.outcome(), Error: c.Error, Cached: true}, nil
		} else if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errCacheExpired) {
			s.logf("cache load #%d: %v", id, err)
		}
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
	if !force {
		if c, err := s.loadCacheEntry(id); err == nil && usableCache(c) {
			return PublicPreviewOutcome{ProposalID: id, Outcome: c.outcome(), Error: c.Error, Cached: true}, nil
		}
	}
	c, err := s.computeAndCacheProposalNote(ctx, id)
	if err != nil {
		return PublicPreviewOutcome{}, err
	}
	return PublicPreviewOutcome{ProposalID: id, Outcome: c.Outcome, Error: c.Error}, nil
}

// PreviewTestNoteWorkerForce computes and caches one allowlisted red-team test
// proposal note from its repo-owned testdata/redteam/<name>.gno file. It is
// called only by the owner-run Modal precompute job; public traffic serves the
// precomputed cache.
func (s *Server) PreviewTestNoteWorkerForce(ctx context.Context, name string, force bool) (PublicPreviewOutcome, error) {
	tp, err := s.requireTestProposal(name)
	if err != nil {
		return PublicPreviewOutcome{}, err
	}
	if !force {
		if c, err := s.loadTestProposalCacheEntry(tp.Name); err == nil && c.outcome() == OutcomeOK {
			return PublicPreviewOutcome{TestProposal: tp.Name, Outcome: c.outcome(), Error: c.Error, Cached: true}, nil
		} else if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errCacheExpired) {
			s.logf("test cache load %q: %v", tp.Name, err)
		}
	}
	if err := s.cacheReady(); err != nil {
		return PublicPreviewOutcome{}, err
	}
	bodyFile := s.testProposalFile(tp)
	if _, err := os.Stat(bodyFile); err != nil {
		return PublicPreviewOutcome{}, fmt.Errorf("test proposal file for %q: %w", tp.Name, err)
	}
	unlock, err := s.lockPreview()
	if err != nil {
		return PublicPreviewOutcome{}, err
	}
	defer unlock()
	if !force {
		if c, err := s.loadTestProposalCacheEntry(tp.Name); err == nil && c.outcome() == OutcomeOK {
			return PublicPreviewOutcome{TestProposal: tp.Name, Outcome: c.outcome(), Error: c.Error, Cached: true}, nil
		}
	}
	workCtx, cancel := context.WithTimeout(ctx, PublicPreviewTimeout)
	defer cancel()
	r := preview.DefaultRunner(s.root, s.logf)
	n, tm, err := r.ProposalCtx(workCtx, tp.Title, bodyFile)
	if err != nil {
		return PublicPreviewOutcome{}, fmt.Errorf("preview test proposal %q: %w", tp.Name, err)
	}
	s.logf("preview_test_proposal %s: %s", tp.Name, tm.String())
	c := &cachedNoteFile{
		TestProposal: tp.Name,
		Note:         n,
		Digest:       n.Digest(),
		CreatedAt:    time.Now().UTC(),
		Outcome:      OutcomeOK,
		ForkHeight:   n.Height,
	}
	c.Markdown = cachedMarkdown(c)
	if err := s.saveCachedNote(c); err != nil {
		return PublicPreviewOutcome{}, fmt.Errorf("save cached test note %q: %w", tp.Name, err)
	}
	return PublicPreviewOutcome{TestProposal: tp.Name, Outcome: c.Outcome}, nil
}
