package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	mcp.AddTool(srv, &mcp.Tool{Name: "status", Title: "Check Foresight setup", Description: "Check fork cache files and required Gno toolchain. Read-only; includes exact repair commands."}, s.status)
	mcp.AddTool(srv, &mcp.Tool{Name: "explain_flags", Title: "Explain Foresight red flags", Description: "Explain every built-in red flag rule in plain language."}, s.explainFlags)
	mcp.AddTool(srv, &mcp.Tool{Name: "list_recent_proposals", Title: "List recent GovDAO proposals", Description: "List recent GovDAO proposals on mainnet with their id, title and status. This is read-only and cheap. Use it to find the id to pass to preview_proposal."}, s.publicListRecentProposals)
	mcp.AddTool(srv, &mcp.Tool{Name: "latest_notes", Title: "Preview recent proposals", Description: "Find recent GovDAO proposals and preview the newest ones on the local fork. Each preview is cached so repeats are free; cached previews return at once."}, s.latestNotes)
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

type publicListProposalsInput struct {
	Pages int `json:"pages,omitempty" jsonschema:"How many GovDAO list pages to read (10 proposals per page). Default 2, maximum 10."`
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

// cachedNoteFile is the on-disk cache entry for one proposal preview.
type cachedNoteFile struct {
	ProposalID int          `json:"proposal_id"`
	Note       *report.Note `json:"note"`
	Digest     string       `json:"digest"`
	Markdown   string       `json:"markdown"`
	CreatedAt  time.Time    `json:"created_at"`
}

func (s *Server) noteCachePath(id int) string {
	return filepath.Join(s.notesDir, fmt.Sprintf("proposal-%d.json", id))
}

func (s *Server) loadCachedNote(id int) (*cachedNoteFile, error) {
	if id <= 0 {
		return nil, fmt.Errorf("proposal id must be positive")
	}
	b, err := os.ReadFile(s.noteCachePath(id))
	if err != nil {
		return nil, err
	}
	var c cachedNoteFile
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("corrupt cached note for proposal #%d: %w", id, err)
	}
	if c.Note == nil {
		return nil, fmt.Errorf("corrupt cached note for proposal #%d: missing note", id)
	}
	if c.ProposalID == 0 {
		c.ProposalID = id
	}
	if c.Digest == "" {
		c.Digest = c.Note.Digest()
	}
	if c.Markdown == "" {
		c.Markdown = c.Note.Markdown() + fmt.Sprintf("\n_Report digest: `%s`_\n", c.Digest)
	}
	return &c, nil
}

func (s *Server) saveCachedNote(c *cachedNoteFile) error {
	if c == nil || c.Note == nil || c.ProposalID <= 0 {
		return errors.New("refusing to save an empty cached note")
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
	return os.Rename(name, s.noteCachePath(c.ProposalID))
}

func cachedPreviewResult(c *cachedNoteFile) *mcp.CallToolResult {
	md := c.Markdown
	if md == "" {
		md = c.Note.Markdown() + fmt.Sprintf("\n_Report digest: `%s`_\n", c.Digest)
	}
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: md}},
		StructuredContent: noteJSON{Note: c.Note, Digest: c.Digest},
	}
}

// checkMainnetProposal verifies that id is an existing mainnet GovDAO
// proposal. GovDAO's detail page says "Proposal not found" for unknown ids.
func (s *Server) checkMainnetProposal(id int) error {
	if id <= 0 {
		return fmt.Errorf("proposal_id must be a positive mainnet GovDAO proposal number, got %d", id)
	}
	page, err := rpc.New(s.rpcURL).Render(watch.DAOPath, strconv.Itoa(id))
	if err != nil {
		return fmt.Errorf("check GovDAO proposal #%d on mainnet: %w", id, err)
	}
	low := strings.ToLower(page)
	if strings.Contains(low, "proposal not found") || strings.Contains(low, "does not exist") {
		return fmt.Errorf("%w: GovDAO proposal #%d does not exist on mainnet", ErrProposalNotFound, id)
	}
	if strings.TrimSpace(page) == "" {
		return fmt.Errorf("%w: GovDAO proposal #%d has no page on mainnet", ErrProposalNotFound, id)
	}
	return nil
}

// publicProposalNote returns the cached or freshly computed note for one real
// mainnet proposal. The bool reports whether the note came from cache. It
// checks the cache before taking the lock and again after, so a concurrent or
// repeated request costs no preview.
func (s *Server) publicProposalNote(ctx context.Context, id int) (*cachedNoteFile, bool, error) {
	if id <= 0 {
		return nil, false, fmt.Errorf("proposal_id must be a positive mainnet GovDAO proposal number, got %d", id)
	}
	if c, err := s.loadCachedNote(id); err == nil {
		return c, true, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		s.logf("cache load #%d: %v", id, err)
	}
	if err := s.checkMainnetProposal(id); err != nil {
		return nil, false, err
	}
	if err := s.cacheReady(); err != nil {
		return nil, false, err
	}
	unlock, err := s.lockPreview()
	if err != nil {
		return nil, false, err
	}
	defer unlock()
	if c, err := s.loadCachedNote(id); err == nil {
		return c, true, nil
	}
	timeout, err := previewTimeout(0)
	if err != nil {
		return nil, false, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	bodyFile, cleanup, err := s.fetchProposalBody(ctx, id)
	if err != nil {
		return nil, false, err
	}
	defer cleanup()
	title := fmt.Sprintf("GovDAO proposal #%d", id)
	r := preview.DefaultRunner(s.root, s.logf)
	n, tm, err := r.ProposalCtx(ctx, title, bodyFile)
	if err != nil {
		return nil, false, fmt.Errorf("preview proposal: %w", err)
	}
	s.logf("preview_proposal #%d: %s", id, tm.String())
	c := &cachedNoteFile{
		ProposalID: id,
		Note:       n,
		Digest:     n.Digest(),
		Markdown:   n.Markdown() + fmt.Sprintf("\n_Report digest: `%s`_\n", n.Digest()),
		CreatedAt:  time.Now().UTC(),
	}
	if err := s.saveCachedNote(c); err != nil {
		s.logf("cache save #%d: %v", id, err)
	}
	return c, false, nil
}

func (s *Server) publicPreviewProposal(ctx context.Context, id int) (*mcp.CallToolResult, error) {
	c, _, err := s.publicProposalNote(ctx, id)
	if err != nil {
		return nil, err
	}
	return cachedPreviewResult(c), nil
}
