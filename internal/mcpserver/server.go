// Package mcpserver exposes Foresight to AI agents over the Model Context
// Protocol (MCP). It is the library behind `foresight mcp`: a stdio server
// whose tools preview a GovDAO proposal, a realm call or a transaction on the
// local fork, and read GovDAO proposals and published notes from mainnet.
//
// The package never broadcasts a transaction. Every preview runs on the same
// local fork copy as `foresight preview`, takes the same heavy-run lock, and
// returns the note twice: Markdown in the tool's text content and the note's
// JSON in its structured content.
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nice-bills/foresight/internal/fork"
	"github.com/nice-bills/foresight/internal/preview"
	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/watch"
)

const (
	// DefaultPreviewTimeout is how long one preview may run. A cold preview
	// starts a node and takes about 20-30 seconds; a busy machine or a large
	// page diff can take longer, so the default leaves room.
	DefaultPreviewTimeout = 10 * time.Minute
	// MinPreviewTimeout and MaxPreviewTimeout bound the timeout_seconds
	// argument. A shorter timeout than this cannot finish a cold preview.
	MinPreviewTimeout = 10 * time.Second
	MaxPreviewTimeout = time.Hour
	// DefaultListPages is how many GovDAO list pages list_recent_proposals
	// reads when the caller does not say. One page holds 10 proposals.
	DefaultListPages = 2
	// MaxListPages caps the pages a single list call may read.
	MaxListPages = 10
	// PublicMaxListPages caps list pages in hosted public mode.
	PublicMaxListPages = 3
	// PublicPreviewTimeout caps one hosted public cold preview. A stuck or
	// failing preview must not hold the server (or a paid container) for long.
	PublicPreviewTimeout = 2 * time.Minute
	// PublicNotesTTL is how old an active proposal's cached note may be before
	// it is labelled with its age and refreshed once. Notes for finished
	// proposals never expire.
	PublicNotesTTL = 24 * time.Hour
	// NegativeCacheTTL expires cached failure outcomes.
	NegativeCacheTTL = 6 * time.Hour
	// NotFoundCacheTTL expires cached not-found outcomes quickly so a proposal
	// that appears after an early request is not blocked for hours.
	NotFoundCacheTTL = 10 * time.Minute
	// ProposalListCacheTTL keeps /api/proposals and list tool calls cheap.
	ProposalListCacheTTL = 60 * time.Second
)

// Options configures the MCP server.
type Options struct {
	// Root is the repo root. It must hold .cache/fork, bin/ and
	// data/local/keys for the preview tools to run.
	Root string
	// RPCURL is the mainnet RPC endpoint used to read GovDAO pages and
	// published notes. Default https://rpc.gno.land.
	RPCURL string
	// IndexerURL is the public tx-indexer endpoint used to fetch a proposal's
	// creation body. Default https://indexer.gno.land/graphql/query.
	IndexerURL string
	// Log receives progress lines. They must never go to stdout: stdout is
	// the MCP protocol stream. Nil discards them.
	Log func(format string, a ...any)
	// Public restricts the server to safe tools, mainnet proposal ids only,
	// cached proposal notes, and no local file inputs.
	Public bool
	// NotesDir is where public proposal notes are cached. Empty means
	// <Root>/.cache/notes.
	NotesDir string
	// CORSOrigin is the browser origin allowed to call the JSON API. Empty
	// means https://foresight-gno.onrender.com.
	CORSOrigin string
	// PreviewBridgeURL, when set, makes cold public previews call this local
	// HTTP bridge (the Modal light container's bridge to the heavy Modal
	// function) instead of running the fork in this process.
	PreviewBridgeURL string
}

// Server holds one MCP server's configuration and the in-process preview
// mutex. The mutex keeps this process from starting two fork nodes at once;
// fork.AcquireRunLock keeps it from colliding with another checkout's guard.
type Server struct {
	root             string
	rpcURL           string
	indexerURL       string
	logf             func(format string, a ...any)
	public           bool
	notesDir         string
	corsOrigin       string
	previewBridgeURL string

	testProposals      []TestProposal
	testProposalByName map[string]TestProposal

	previewMu sync.Mutex // serialises previews in this process

	listCacheMu sync.Mutex
	listCache   map[int]proposalListCacheEntry

	bgMu           sync.Mutex
	previewRunning map[int]bool
}

// New returns a server. Empty option values fall back to the defaults above.
func New(o Options) *Server {
	s := &Server{
		root:             o.Root,
		rpcURL:           o.RPCURL,
		indexerURL:       o.IndexerURL,
		logf:             o.Log,
		public:           o.Public,
		notesDir:         o.NotesDir,
		corsOrigin:       o.CORSOrigin,
		previewBridgeURL: o.PreviewBridgeURL,
		listCache:        map[int]proposalListCacheEntry{},
	}
	if s.root == "" {
		s.root = "."
	}
	if abs, err := filepath.Abs(s.root); err == nil {
		s.root = abs
	}
	if s.rpcURL == "" {
		s.rpcURL = "https://rpc.gno.land"
	}
	if s.indexerURL == "" {
		s.indexerURL = "https://indexer.gno.land/graphql/query"
	}
	if s.logf == nil {
		s.logf = func(string, ...any) {}
	}
	if s.notesDir == "" {
		s.notesDir = filepath.Join(s.root, ".cache/notes")
	}
	if s.corsOrigin == "" {
		s.corsOrigin = "https://foresight-gno.onrender.com"
	}
	if tps, err := loadTestProposals(s.root); err == nil {
		s.testProposals = tps
		s.testProposalByName = make(map[string]TestProposal, len(tps))
		for _, tp := range tps {
			s.testProposalByName[tp.Name] = tp
		}
	} else if !os.IsNotExist(err) {
		s.logf("test proposal allowlist: %v", err)
		s.testProposalByName = map[string]TestProposal{}
	} else {
		s.testProposalByName = map[string]TestProposal{}
	}
	return s
}

// TestProposals returns a copy of the startup-built red-team test-proposal
// allowlist.
func (s *Server) TestProposals() []TestProposal {
	out := make([]TestProposal, len(s.testProposals))
	copy(out, s.testProposals)
	return out
}

// Root returns the repo root the server was built with.
func (s *Server) Root() string { return s.root }

// Run serves MCP over stdin/stdout until ctx is cancelled or the client closes
// the connection. Nothing else may write to stdout while it runs.
func (s *Server) Run(ctx context.Context) error {
	return s.newServer().Run(ctx, &mcp.StdioTransport{})
}

// newServer builds the MCP server and registers every tool. It is a separate
// method so tests can connect it to an in-memory transport.
func (s *Server) newServer() *mcp.Server {
	instructions := serverInstructions
	if s.public {
		instructions = publicServerInstructions
	}
	srv := mcp.NewServer(
		&mcp.Implementation{Name: "foresight", Version: "0.1.0"},
		&mcp.ServerOptions{Instructions: instructions},
	)
	// The interactive Fiscal Note card is an MCP App resource in both hosted
	// public mode and local stdio mode.
	registerFiscalNoteUI(srv)
	if s.public {
		s.registerPublicTools(srv)
		registerPublicPrompts(srv)
		return srv
	}
	mcp.AddTool(srv, &mcp.Tool{
		Meta:  fiscalNoteToolMeta(),
		Name:  "preview_proposal",
		Title: "Preview a GovDAO proposal",
		Description: "See what a GovDAO proposal would change if it executed now, without voting or " +
			"sending anything. Give proposal_id for a live mainnet proposal (Foresight fetches its " +
			"creation body from the public indexer) or proposal_file for a .gno file that creates a " +
			"proposal. It creates and votes on the proposal on a local copy of gno.land, executes it, " +
			"and returns a one-page fiscal note: whether it succeeds, HIGH/MED red flags, realm page " +
			"changes, balance changes, and validator or permission changes. The markdown note is the " +
			"text result; the same note's JSON is the structured result. This is slow (about 20-30 " +
			"seconds cold) and needs the local fork cache (docs/rebuild-cache.md). It never sends a " +
			"mainnet transaction.",
	}, s.previewProposal)
	mcp.AddTool(srv, &mcp.Tool{
		Meta:  fiscalNoteToolMeta(),
		Name:  "preview_call",
		Title: "Preview one realm call",
		Description: "See what calling one function on a realm would do, without signing or sending " +
			"anything. Give the realm path, the function name and the arguments as separate strings, " +
			"for example realm=gno.land/r/moul/x/reaper/v0, function=Post, args=[hello, 0]. Foresight " +
			"runs the call on a local copy of gno.land with a stand-in local key (not the real sender) " +
			"and returns the same fiscal note as preview_proposal. Use it to answer \"is it safe to call " +
			"this?\" or \"what will this do?\". It never sends a mainnet transaction.",
	}, s.previewCall)
	mcp.AddTool(srv, &mcp.Tool{
		Meta:  fiscalNoteToolMeta(),
		Name:  "preview_tx",
		Title: "Preview a transaction file",
		Description: "See what a signed or unsigned gno transaction file would do, without broadcasting " +
			"it. Give the path to a JSON file holding a std.Tx (the format gnokey maketx writes). " +
			"Foresight drops any existing signatures, signs as a local stand-in key on a copy of " +
			"gno.land, runs the transaction and returns the fiscal note. It supports MsgCall, MsgRun and " +
			"MsgSend. The note says plainly that the stand-in key is not the original sender. It never " +
			"sends a mainnet transaction.",
	}, s.previewTx)
	mcp.AddTool(srv, &mcp.Tool{
		Name:  "list_recent_proposals",
		Title: "List recent GovDAO proposals",
		Description: "List recent GovDAO proposals on mainnet with their id, title and status " +
			"(OPEN or ACTIVE for proposals still being voted on, ACCEPTED, DENIED, EXECUTED). This is " +
			"read-only and cheap: it reads the public GovDAO list pages over RPC and needs no fork " +
			"cache. Use it when someone asks what GovDAO is voting on, or to find the id to pass to " +
			"preview_proposal.",
	}, s.listRecentProposals)
	mcp.AddTool(srv, &mcp.Tool{
		Name:  "read_note",
		Title: "Read a published Foresight note",
		Description: "Read a fiscal note that someone published to the Foresight notes realm, so you " +
			"can quote or check it before running a preview yourself. Give note_id from a Foresight " +
			"note page (the notes realm numbers notes separately from GovDAO proposals); version is " +
			"optional (0 or omitted means the latest). The notes realm is not deployed on mainnet yet, " +
			"so this usually needs rpc set to the testnet " +
			"(https://rpc.onyx.testnets.gno.land) where the realm lives. A note is a claim: re-run " +
			"preview_proposal and compare digests before trusting it.",
	}, s.readNote)
	registerAgentTools(srv, s)
	registerPrompts(srv)
	return srv
}

// serverInstructions is shown to the client during initialize. It tells the
// agent what the server is for in the same plain words the tools use.
const serverInstructions = "Foresight previews gno.land changes on a local copy of mainnet. " +
	"Use preview_proposal, preview_call or preview_tx to see what something would do before anyone " +
	"votes or signs; use list_recent_proposals to find proposal ids; use read_note to read notes " +
	"that were already published. Previews are read-only, take 20-30 seconds or more, and never " +
	"send a mainnet transaction. Always repeat the note's caveats: the copy is close to mainnet, " +
	"not exact, and GovDAO member tiers and validator powers are the copy's values."

// previewProposalInput is the argument shape of preview_proposal.
type previewProposalInput struct {
	ProposalID     int    `json:"proposal_id,omitempty" jsonschema:"GovDAO proposal number on mainnet. Use either this or proposal_file, not both."`
	ProposalFile   string `json:"proposal_file,omitempty" jsonschema:"Path to a .gno file that creates a GovDAO proposal. Relative paths are resolved from the Foresight repo root. Use either this or proposal_id, not both."`
	Title          string `json:"title,omitempty" jsonschema:"Optional title for the note. Default: the proposal number or the file name."`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"Optional time limit for the preview in seconds. Default 600, minimum 10, maximum 3600."`
}

type previewCallInput struct {
	Realm          string   `json:"realm" jsonschema:"Realm (package) path, for example gno.land/r/moul/x/reaper/v0. Required."`
	Function       string   `json:"function" jsonschema:"Function to call, for example Post. Required."`
	Args           []string `json:"args,omitempty" jsonschema:"Arguments as separate strings, in the order the function takes them. Each argument is passed exactly as written."`
	Send           string   `json:"send,omitempty" jsonschema:"Optional coins to send with the call, for example 1000000ugnot."`
	GasWanted      int      `json:"gas_wanted,omitempty" jsonschema:"Optional gas limit. Default 20000000, which covers ordinary realm calls."`
	GasFee         string   `json:"gas_fee,omitempty" jsonschema:"Optional fee, for example 20000ugnot. It must cover the chain gas price. Default 20000ugnot."`
	Signer         string   `json:"signer,omitempty" jsonschema:"Optional local stand-in key name. Default fsuser."`
	Title          string   `json:"title,omitempty" jsonschema:"Optional note title. Default realm.function."`
	TimeoutSeconds int      `json:"timeout_seconds,omitempty" jsonschema:"Optional time limit for the preview in seconds. Default 600, minimum 10, maximum 3600."`
}

type previewTxInput struct {
	TxFile         string `json:"tx_file" jsonschema:"Path to a JSON transaction file (std.Tx, the format gnokey maketx writes). Relative paths are resolved from the Foresight repo root. Required."`
	Signer         string `json:"signer,omitempty" jsonschema:"Optional local stand-in key name. Default fsuser."`
	Title          string `json:"title,omitempty" jsonschema:"Optional note title. Default the file name."`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"Optional time limit for the preview in seconds. Default 600, minimum 10, maximum 3600."`
}

type listProposalsInput struct {
	Pages int    `json:"pages,omitempty" jsonschema:"How many GovDAO list pages to read (10 proposals per page). Default 2, maximum 10."`
	RPC   string `json:"rpc,omitempty" jsonschema:"Optional RPC URL. Default the server's mainnet RPC."`
}

type readNoteInput struct {
	NoteID  int    `json:"note_id" jsonschema:"The note id shown on a Foresight note page (not the GovDAO proposal id). Required."`
	Version int    `json:"version,omitempty" jsonschema:"Optional note version. Omit or 0 for the latest."`
	RPC     string `json:"rpc,omitempty" jsonschema:"Optional RPC URL. Default the server's RPC. Use https://rpc.onyx.testnets.gno.land for the testnet notes realm."`
}

// noteJSON is the structured result of a preview: the CLI's -json shape, with
// the report digest added. For cached public results it also names the
// GovDAO proposal or allowlisted test proposal the note belongs to, so the
// interactive MCP App card can show which proposal a result is for without
// re-parsing the title.
type noteJSON struct {
	*report.Note
	Digest       string `json:"digest"`
	ProposalID   int    `json:"proposal_id,omitempty"`
	TestProposal string `json:"test_proposal,omitempty"`
}

func newNoteJSON(n *report.Note) noteJSON {
	return noteJSON{Note: n, Digest: n.Digest()}
}

// previewResult turns a note into the tool result: markdown as text, JSON as
// structured content.
func previewResult(n *report.Note) *mcp.CallToolResult {
	md := n.Markdown() + fmt.Sprintf("\n_Report digest: `%s`_\n", n.Digest())
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: md}},
		StructuredContent: newNoteJSON(n),
	}
}

// previewProposal is the preview_proposal tool handler.
func (s *Server) previewProposal(ctx context.Context, _ *mcp.CallToolRequest, in previewProposalInput) (*mcp.CallToolResult, any, error) {
	if s.public {
		if strings.TrimSpace(in.ProposalFile) != "" {
			return nil, nil, errors.New("proposal_file is not available in the hosted public server; give a mainnet proposal_id instead")
		}
		res, err := s.publicPreviewProposal(ctx, in.ProposalID)
		return res, nil, err
	}
	src, err := parseProposalSource(in)
	if err != nil {
		return nil, nil, err
	}
	timeout, err := previewTimeout(in.TimeoutSeconds)
	if err != nil {
		return nil, nil, err
	}
	if err := s.cacheReady(); err != nil {
		return nil, nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var bodyFile string
	var cleanup func()
	switch {
	case src.id > 0:
		bodyFile, cleanup, err = s.fetchProposalBody(ctx, src.id)
	case src.file != "":
		bodyFile, err = s.resolve(src.file)
		if err != nil {
			return nil, nil, fmt.Errorf("proposal file: %w", err)
		}
		if _, statErr := os.Stat(bodyFile); statErr != nil {
			return nil, nil, fmt.Errorf("proposal file: %w", statErr)
		}
		cleanup = func() {}
	}
	if err != nil {
		return nil, nil, err
	}
	defer cleanup()

	title := strings.TrimSpace(in.Title)
	if title == "" && src.id > 0 {
		title = fmt.Sprintf("GovDAO proposal #%d", src.id)
	}
	if title == "" {
		title = filepath.Base(bodyFile)
	}

	unlock, err := s.lockPreview()
	if err != nil {
		return nil, nil, err
	}
	defer unlock()

	r := preview.DefaultRunner(s.root, s.logf)
	n, tm, err := r.ProposalCtx(ctx, title, bodyFile)
	if err != nil {
		return nil, nil, fmt.Errorf("preview proposal: %w", err)
	}
	s.logf("preview_proposal: %s", tm.String())
	return previewResult(n), nil, nil
}

// previewCall is the preview_call tool handler.
func (s *Server) previewCall(ctx context.Context, _ *mcp.CallToolRequest, in previewCallInput) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(in.Realm) == "" || strings.TrimSpace(in.Function) == "" {
		return nil, nil, errors.New("preview_call needs realm (a realm path) and function (a function name)")
	}
	timeout, err := previewTimeout(in.TimeoutSeconds)
	if err != nil {
		return nil, nil, err
	}
	if err := s.cacheReady(); err != nil {
		return nil, nil, err
	}
	raw, err := preview.CallTxArgs(strings.TrimSpace(in.Realm), strings.TrimSpace(in.Function), in.Args, in.Send, int64(in.GasWanted), in.GasFee)
	if err != nil {
		return nil, nil, err
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = strings.TrimSpace(in.Realm) + "." + strings.TrimSpace(in.Function)
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	unlock, err := s.lockPreview()
	if err != nil {
		return nil, nil, err
	}
	defer unlock()

	r := s.txRunner(in.Signer)
	n, tm, err := r.TxCtx(ctx, title, raw)
	if err != nil {
		return nil, nil, fmt.Errorf("preview call: %w", err)
	}
	s.logf("preview_call: %s", tm.TxString())
	return previewResult(n), nil, nil
}

// previewTx is the preview_tx tool handler.
func (s *Server) previewTx(ctx context.Context, _ *mcp.CallToolRequest, in previewTxInput) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(in.TxFile) == "" {
		return nil, nil, errors.New("preview_tx needs tx_file, the path to a JSON transaction file")
	}
	timeout, err := previewTimeout(in.TimeoutSeconds)
	if err != nil {
		return nil, nil, err
	}
	if err := s.cacheReady(); err != nil {
		return nil, nil, err
	}
	path, err := s.resolve(in.TxFile)
	if err != nil {
		return nil, nil, fmt.Errorf("transaction file: %w", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("transaction file: %w", err)
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = filepath.Base(path)
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	unlock, err := s.lockPreview()
	if err != nil {
		return nil, nil, err
	}
	defer unlock()

	r := s.txRunner(in.Signer)
	n, tm, err := r.TxCtx(ctx, title, raw)
	if err != nil {
		return nil, nil, fmt.Errorf("preview transaction: %w", err)
	}
	s.logf("preview_tx: %s", tm.TxString())
	return previewResult(n), nil, nil
}

// txRunner builds the ordinary-transaction runner with the same keybase the
// CLI's preview command uses.
func (s *Server) txRunner(signer string) *preview.TxRunner {
	if signer == "" {
		signer = preview.DefaultSigner
	}
	return &preview.TxRunner{
		Node:   fork.Default(s.root),
		Keys:   keys(s.root),
		Signer: signer,
		Rules:  report.DefaultRules(1_000_000_000),
		Log:    s.logf,
	}
}

// keys is preview.DefaultRunner's keybase, split out for the tx runner.
func keys(root string) fork.Keys {
	return fork.Keys{
		Bin:     filepath.Join(root, "bin/gnokey"),
		Home:    filepath.Join(root, "data/local/keys"),
		ChainID: "gnoland-1",
		Remote:  "127.0.0.1:26657",
	}
}

// proposalSource is exactly one of a mainnet proposal id or a local file.
type proposalSource struct {
	id   int
	file string
}

// parseProposalSource validates preview_proposal's mutually exclusive inputs.
func parseProposalSource(in previewProposalInput) (proposalSource, error) {
	hasID := in.ProposalID != 0
	hasFile := strings.TrimSpace(in.ProposalFile) != ""
	if hasID == hasFile {
		return proposalSource{}, errors.New("give exactly one of proposal_id (a GovDAO proposal number on mainnet) or proposal_file (a .gno file path)")
	}
	if hasID && in.ProposalID < 0 {
		return proposalSource{}, fmt.Errorf("proposal_id must be a positive GovDAO proposal number, got %d", in.ProposalID)
	}
	return proposalSource{id: in.ProposalID, file: strings.TrimSpace(in.ProposalFile)}, nil
}

// previewTimeout applies the default and the bounds to timeout_seconds.
func previewTimeout(seconds int) (time.Duration, error) {
	if seconds == 0 {
		return DefaultPreviewTimeout, nil
	}
	if seconds < 0 {
		return 0, fmt.Errorf("timeout_seconds must be positive, got %d", seconds)
	}
	d := time.Duration(seconds) * time.Second
	if d < MinPreviewTimeout {
		return 0, fmt.Errorf("timeout_seconds must be at least %d seconds", int(MinPreviewTimeout.Seconds()))
	}
	if d > MaxPreviewTimeout {
		return 0, fmt.Errorf("timeout_seconds must be at most %d seconds", int(MaxPreviewTimeout.Seconds()))
	}
	return d, nil
}

// fetchProposalBody locates a mainnet proposal's creation transaction through
// the same finder the watcher uses, and writes its MsgRun body to a temp file
// the preview runner can execute. The caller must call cleanup.
func (s *Server) fetchProposalBody(ctx context.Context, id int) (string, func(), error) {
	f := &watch.Finder{
		Indexer:   watch.NewIndexer(s.indexerURL),
		Chain:     rpc.New(s.rpcURL),
		MaxBlocks: 200,
		Log:       s.logf,
	}
	creation, err := f.Find(ctx, id)
	if err != nil {
		return "", nil, fmt.Errorf("fetch GovDAO proposal #%d from mainnet: %w (if the indexer cannot find it, save the proposal's creation .gno file and pass proposal_file instead)", id, err)
	}
	dir, err := os.MkdirTemp("", "foresight-mcp-proposal-")
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, "main.gno")
	if err := os.WriteFile(path, []byte(creation.Body), 0o644); err != nil {
		os.RemoveAll(dir)
		return "", nil, err
	}
	s.logf("proposal #%d: creation body from block %d tx %d", id, creation.Height, creation.TxIndex)
	return path, func() { os.RemoveAll(dir) }, nil
}

// cacheReady reports, in plain words, what to do when the local fork copy is
// absent. The preview tools cannot run without it.
func (s *Server) cacheReady() error {
	return cacheError(s.root)
}

// cacheError is cacheReady without a server, so tests can call it.
func cacheError(root string) error {
	base := filepath.Join(root, ".cache/fork/base")
	if st, err := os.Stat(base); err != nil || !st.IsDir() {
		return fmt.Errorf("the local fork cache is missing: %s. Build it once with scripts/fork.sh (the whole recipe is in docs/rebuild-cache.md), then start foresight mcp with -root pointing at that checkout", base)
	}
	for _, p := range []string{
		filepath.Join(root, ".cache/fork/genesis_full.json"),
		filepath.Join(root, "bin/gnokey"),
		filepath.Join(root, "bin/fsnode"),
		filepath.Join(root, "data/local/keys"),
	} {
		if _, err := os.Stat(p); err != nil {
			return fmt.Errorf("the local fork cache is incomplete: %s is missing. Rebuild or point -root at a checkout that has it (see docs/rebuild-cache.md)", p)
		}
	}
	return nil
}

// ErrPreviewBusy is returned when another preview is already running in this
// server. Callers get a fast 503 instead of piling up behind a multi-minute run.
var ErrPreviewBusy = errors.New("a preview is already running, retry in a minute")

// ErrDailyPreviewLimit is returned when the global daily heavy-preview cap is
// reached. Cached notes remain available.
var ErrDailyPreviewLimit = errors.New("daily preview limit reached, cached notes still available")

// lockPreview serialises previews in this process and takes the shared
// heavy-run lock (.cache/fork/heavy.lock), the same flock the end-to-end suite
// and exact replay use. Local stdio agents wait their turn, as before. Public
// mode may fail fast with ErrPreviewBusy instead of piling requests behind a
// multi-minute run.
func (s *Server) lockPreview() (func(), error) {
	lockPath := filepath.Join(s.root, ".cache/fork/heavy.lock")
	if s.public {
		if !s.previewMu.TryLock() {
			return nil, ErrPreviewBusy
		}
		l, err := fork.AcquireRunLock(lockPath, 0)
		if err != nil {
			s.previewMu.Unlock()
			return nil, fmt.Errorf("another Foresight heavy run holds .cache/fork/heavy.lock; wait for it to finish and retry: %w", err)
		}
		return func() {
			l.Release()
			s.previewMu.Unlock()
		}, nil
	}
	s.previewMu.Lock()
	l, err := fork.AcquireRunLock(lockPath, preview.ColdLockWait)
	if err != nil {
		s.previewMu.Unlock()
		return nil, fmt.Errorf("another Foresight heavy run holds .cache/fork/heavy.lock; wait for it to finish and retry: %w", err)
	}
	return func() {
		l.Release()
		s.previewMu.Unlock()
	}, nil
}

// lockBridgePreview serialises cold preview requests in the light server. The
// actual fork lock lives in the separate heavy Modal function.
func (s *Server) lockBridgePreview() (func(), error) {
	if !s.previewMu.TryLock() {
		return nil, ErrPreviewBusy
	}
	return s.previewMu.Unlock, nil
}

// resolve resolves a user-supplied path against the configured repo root,
// follows symlinks, and rejects any canonical path outside the root.
func (s *Server) resolve(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("path is empty")
	}
	root, err := filepath.EvalSymlinks(s.root)
	if err != nil {
		return "", fmt.Errorf("resolve root %s: %w", s.root, err)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve root %s: %w", s.root, err)
	}

	candidate := path
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(root, candidate)
	}
	candidate = filepath.Clean(candidate)

	canonical, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && resolvesOutsideRoot(root, candidate, 0) {
			return "", fmt.Errorf("path %q resolves outside the configured root %s", path, root)
		}
		return "", err
	}
	canonical, err = filepath.Abs(canonical)
	if err != nil {
		return "", err
	}
	if !isWithinRoot(root, canonical) {
		return "", fmt.Errorf("path %q resolves outside the configured root %s", path, root)
	}
	return canonical, nil
}

// isWithinRoot reports whether path is equal to or inside root. Both must be
// clean absolute paths.
func isWithinRoot(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// resolvesOutsideRoot checks a non-existent candidate by resolving the deepest
// existing ancestor (and any dangling symlink at the leaf) so out-of-root paths
// still get a boundary error instead of probing file existence.
func resolvesOutsideRoot(root, candidate string, depth int) bool {
	if depth > 16 {
		return true
	}
	if target, err := os.Readlink(candidate); err == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(candidate), target)
		}
		return resolvesOutsideRoot(root, filepath.Clean(target), depth+1)
	}
	cur := candidate
	var suffix []string
	for {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			resolved, err = filepath.Abs(resolved)
			if err != nil {
				return true
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return !isWithinRoot(root, filepath.Clean(resolved))
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return !isWithinRoot(root, candidate)
		}
		suffix = append(suffix, filepath.Base(cur))
		cur = parent
	}
}

// listResult is the structured result of list_recent_proposals.
type listResult struct {
	RPC       string         `json:"rpc"`
	Height    int64          `json:"height,omitempty"`
	Proposals []proposalItem `json:"proposals"`
}

type proposalItem struct {
	ID     int    `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
	URL    string `json:"url"`
}

type proposalListCacheEntry struct {
	out     listResult
	expires time.Time
}

// fetchRecentProposalsCached keeps the public GovDAO list cheap: one upstream
// fetch per pages value per minute, not one per visitor request.
func (s *Server) fetchRecentProposalsCached(ctx context.Context, pages int, url string) (listResult, error) {
	if !s.public || url != s.rpcURL {
		return s.fetchRecentProposals(ctx, pages, url)
	}
	s.listCacheMu.Lock()
	if e, ok := s.listCache[pages]; ok && time.Now().Before(e.expires) {
		out := e.out
		s.listCacheMu.Unlock()
		return out, nil
	}
	s.listCacheMu.Unlock()
	out, err := s.fetchRecentProposals(ctx, pages, url)
	if err != nil {
		return listResult{}, err
	}
	s.listCacheMu.Lock()
	if s.listCache == nil {
		s.listCache = map[int]proposalListCacheEntry{}
	}
	s.listCache[pages] = proposalListCacheEntry{out: out, expires: time.Now().Add(ProposalListCacheTTL)}
	s.listCacheMu.Unlock()
	return out, nil
}

// fetchRecentProposals reads mainnet's GovDAO list pages into the structured
// shape shared by the MCP tool and GET /api/proposals.
func (s *Server) fetchRecentProposals(ctx context.Context, pages int, url string) (listResult, error) {
	c := rpc.New(url)
	ps, err := watch.List(c, pages)
	if err != nil {
		return listResult{}, fmt.Errorf("read GovDAO proposals from %s: %w", url, err)
	}
	out := listResult{RPC: url, Proposals: make([]proposalItem, 0, len(ps))}
	if h, _, err := c.Height(); err == nil {
		out.Height = h
	}
	for _, p := range ps {
		status := p.Status
		if status == "" {
			status = "unknown"
		}
		out.Proposals = append(out.Proposals, proposalItem{
			ID: p.ID, Title: p.Title, Status: status,
			URL: watch.DAOPath + ":" + strconv.Itoa(p.ID),
		})
	}
	return out, nil
}

// listRecentProposals reads the public GovDAO list pages. It needs no fork.
func (s *Server) listRecentProposals(ctx context.Context, _ *mcp.CallToolRequest, in listProposalsInput) (*mcp.CallToolResult, any, error) {
	pages, err := listPageCountFor(in.Pages, s.public)
	if err != nil {
		return nil, nil, err
	}
	url := s.rpcURL
	if !s.public && strings.TrimSpace(in.RPC) != "" {
		url = strings.TrimSpace(in.RPC)
	}
	out, err := s.fetchRecentProposalsCached(ctx, pages, url)
	if err != nil {
		return nil, nil, err
	}
	var b strings.Builder
	b.WriteString("# Recent GovDAO proposals\n\n")
	if out.Height > 0 {
		fmt.Fprintf(&b, "Mainnet RPC %s at height %d.\n\n", url, out.Height)
	} else {
		fmt.Fprintf(&b, "Mainnet RPC %s.\n\n", url)
	}
	if len(out.Proposals) == 0 {
		b.WriteString("_No proposals on these list pages._\n")
	} else {
		b.WriteString("| Proposal | Status | Title |\n|---|---|---|\n")
		for _, p := range out.Proposals {
			fmt.Fprintf(&b, "| [#%d](%s) | %s | %s |\n", p.ID, p.URL, p.Status, escapeCell(p.Title))
		}
	}
	b.WriteString("\n_Status is what GovDAO's list page says. Use preview_proposal with a proposal id to see what it would change._\n")
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: b.String()}},
		StructuredContent: out,
	}, nil, nil
}

// noteResult is the structured result of read_note.
type noteResult struct {
	NoteID   int    `json:"note_id"`
	Version  int    `json:"version,omitempty"`
	PkgPath  string `json:"pkg_path"`
	RPC      string `json:"rpc"`
	Markdown string `json:"markdown"`
}

// readNote renders one published note from the notes realm. The realm's
// Render path does the work; no preview and no fork are needed.
func (s *Server) readNote(ctx context.Context, _ *mcp.CallToolRequest, in readNoteInput) (*mcp.CallToolResult, any, error) {
	if in.NoteID <= 0 {
		return nil, nil, fmt.Errorf("note_id must be a positive note id, got %d", in.NoteID)
	}
	if in.Version < 0 {
		return nil, nil, fmt.Errorf("version must be 0 (latest) or a positive version, got %d", in.Version)
	}
	path := notePath(in.NoteID, in.Version)
	url := s.rpcURL
	if strings.TrimSpace(in.RPC) != "" {
		url = strings.TrimSpace(in.RPC)
	}
	md, err := rpc.New(url).Render(report.NotesPkgPath, path)
	if err != nil {
		msg := err.Error()
		if strings.Contains(strings.ToLower(msg), "package not found") || strings.Contains(strings.ToLower(msg), "not exist") {
			return nil, nil, fmt.Errorf("the notes realm %s is not live on %s (%s). It is not deployed on mainnet yet; try rpc=https://rpc.onyx.testnets.gno.land for the testnet realm", report.NotesPkgPath, url, msg)
		}
		return nil, nil, fmt.Errorf("read note %d from %s: %w", in.NoteID, url, err)
	}
	out := noteResult{NoteID: in.NoteID, Version: in.Version, PkgPath: report.NotesPkgPath, RPC: url, Markdown: md}
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: md}},
		StructuredContent: out,
	}, nil, nil
}

// notePath is the notes realm's render path for one note version. Version 0
// asks the realm for the latest version.
func notePath(id, version int) string {
	if version > 0 {
		return "note/" + strconv.Itoa(id) + "/" + strconv.Itoa(version)
	}
	return "note/" + strconv.Itoa(id)
}

// listPageCount applies the default and the bounds to pages.
func listPageCount(pages int) (int, error) {
	return listPageCountFor(pages, false)
}

// listPageCountFor applies the hosted public cap (3 pages) when public is set.
func listPageCountFor(pages int, public bool) (int, error) {
	max := MaxListPages
	if public {
		max = PublicMaxListPages
	}
	if pages == 0 {
		return DefaultListPages, nil
	}
	if pages < 0 {
		return 0, fmt.Errorf("pages must be positive, got %d", pages)
	}
	if pages > max {
		return 0, fmt.Errorf("pages must be at most %d (10 proposals per page), got %d", max, pages)
	}
	return pages, nil
}

// escapeCell keeps a proposal title from breaking a markdown table.
func escapeCell(s string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ", "\r", " ").Replace(s)
}
