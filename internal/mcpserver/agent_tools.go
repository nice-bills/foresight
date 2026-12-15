package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nice-bills/foresight/internal/backtest"
	"github.com/nice-bills/foresight/internal/preview"
	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/shadow"
	"github.com/nice-bills/foresight/internal/watch"
)

func registerAgentTools(srv *mcp.Server, s *Server) {
	mcp.AddTool(srv, &mcp.Tool{Name: "status", Title: "Check Foresight setup", Description: "Check fork cache files and required Gno toolchain. Read-only; includes exact repair commands."}, s.status)
	mcp.AddTool(srv, &mcp.Tool{Name: "explain_flags", Title: "Explain Foresight red flags", Description: "Explain every built-in red flag rule in plain language."}, s.explainFlags)
	mcp.AddTool(srv, &mcp.Tool{Name: "latest_notes", Title: "Preview recent proposals", Description: "Find recent GovDAO proposals and preview each on the local fork. Slow; takes the shared heavy-run lock for each preview."}, s.latestNotes)
	mcp.AddTool(srv, &mcp.Tool{Name: "watch_once", Title: "Check GovDAO once", Description: "Find proposal ids newer than the last one seen, preview them locally, and remember progress under the checkout. Does not run continuously."}, s.watchOnce)
	mcp.AddTool(srv, &mcp.Tool{Name: "compare_notes", Title: "Compare published notes", Description: "Read the testnet proposal page and report whether publisher report digests agree."}, s.compareNotes)
	mcp.AddTool(srv, &mcp.Tool{Name: "predict_tx", Title: "Estimate transaction failure", Description: "Preview a transaction file on the local fork and report whether it fails there. Historical failure precision is 8.07% at mainnet's real 0.22% failure rate, so this is a weak predictor, not a safety guarantee."}, s.predictTx)
	mcp.AddTool(srv, &mcp.Tool{Name: "publish_note", Title: "Publish a fiscal note to Onyx", Description: "Simulate publishing by default. Broadcasting requires confirm=true and is restricted to the onyx-1 testnet. Mainnet targets are refused."}, s.publishNote)
	mcp.AddTool(srv, &mcp.Tool{Name: "snapshot", Title: "Read a chain snapshot", Description: "Read selected realm pages and account balances from the configured read-only RPC."}, s.snapshot)
	mcp.AddTool(srv, &mcp.Tool{Name: "backtest", Title: "Score predictions", Description: "Compare prediction JSONL against known outcomes. It does not run simulations."}, s.backtest)
	mcp.AddTool(srv, &mcp.Tool{Name: "shadow_report", Title: "Summarize shadow results", Description: "Read the local shadow scoreboard and summarize which past note claims matched."}, s.shadowReport)
	mcp.AddTool(srv, &mcp.Tool{Name: "shadow_score", Title: "Score saved notes", Description: "Check saved watcher notes against executed proposals on mainnet, then update the local scoreboard. This reads mainnet and writes only under the Foresight checkout."}, s.shadowScore)
}

type emptyInput struct{}

func textResult(md string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: md}}}
}

func (s *Server) status(_ context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "# Foresight status\n\nRoot: `%s`\n\n", s.root)
	checks := []struct{ path, repair string }{{".cache/fork/base", "bash scripts/fork.sh"}, {".cache/fork/genesis_full.json", "bash scripts/fork.sh"}, {".cache/gno/gno.land", "follow docs/rebuild-cache.md section 1"}, {"bin/gnokey", "bash scripts/build-gno.sh"}, {"bin/fsnode", "bash scripts/build-gno.sh"}, {"data/local/keys", "foresight setup"}}
	for _, c := range checks {
		p := filepath.Join(s.root, c.path)
		_, err := os.Stat(p)
		state := "present"
		if err != nil {
			state = "MISSING"
		}
		fmt.Fprintf(&b, "- %s: **%s**", c.path, state)
		if err != nil {
			fmt.Fprintf(&b, " — run `%s`", c.repair)
		}
		b.WriteByte('\n')
	}
	if _, err := os.Stat(filepath.Join(s.root, ".cache/fork/base")); err != nil {
		b.WriteString("\nFork height: unavailable; the local base is missing.\n")
	}
	if st, err := os.Stat(filepath.Join(s.root, ".cache/fork/base")); err == nil && st.IsDir() {
		if ents, e := os.ReadDir(filepath.Join(s.root, ".cache/fork/base")); e == nil {
			fmt.Fprintf(&b, "\nFork base: present (%d top-level entries). ", len(ents))
			if h, _, e := rpc.New("http://127.0.0.1:26657").Height(); e == nil {
				fmt.Fprintf(&b, "local node reports height %d.\n", h)
			} else {
				b.WriteString("height unavailable because no local fork RPC answered at 127.0.0.1:26657.\n")
			}
		}
	}
	if goBin, goErr := exec.LookPath("go"); goErr != nil {
		fmt.Fprintf(&b, "\nGo: check with `go version`; install Go 1.23 or newer if missing.\n")
	} else {
		cmd := exec.Command(goBin, "version")
		out, e := cmd.Output()
		if e != nil {
			fmt.Fprintf(&b, "\nGo: `go version` failed (%v). Previews do not need Go; rebuilding does. Run `source scripts/env.sh`, or install Go 1.23 or newer.\n", e)
		} else {
			fmt.Fprintf(&b, "\nGo: %s", out)
		}
	}
	b.WriteString("\nFor the full cache recipe, see `docs/rebuild-cache.md`.\n")
	return textResult(b.String()), nil, nil
}

func (s *Server) explainFlags(_ context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
	var b strings.Builder
	b.WriteString("# Foresight red flag rules\n\n")
	for _, line := range []string{
		"**fails (HIGH):** the transaction did not finish successfully.",
		"**sensitive-realm (HIGH/MED):** a watched page changed: validators, chain settings, GovDAO, membership, treasury, users or namespace ownership.",
		"**dao-impl-replaced (HIGH):** replaces GovDAO itself, which can orphan pending proposals.",
		"**halt (HIGH):** asks the chain to stop making blocks.",
		"**param-set (HIGH):** changes chain settings or the list of accounts allowed to run code.",
		"**param-delegated (HIGH):** gives another realm control over a chain setting.",
		"**new-authority (HIGH):** appears to grant an account admin-like power.",
		"**new-member / member-removed (HIGH):** adds or removes a GovDAO member.",
		"**large-outflow (HIGH):** moves at least 1,000,000,000 ugnot out of an account.",
		"**new-package (INFO):** deploys a new package; informational, not a danger verdict.",
		"**member-words (MED):** changed text mentions words like member, tier, admin, owner or operator.",
	} {
		b.WriteString("- " + line + "\n")
	}
	b.WriteString("\nRules are warning signals, not proof of harm or safety. Read the note's evidence and caveats.")
	return textResult(b.String()), nil, nil
}

type proposalInput struct {
	ProposalID int    `json:"proposal_id" jsonschema:"GovDAO proposal id. Required."`
	RPC        string `json:"rpc,omitempty" jsonschema:"Optional mainnet RPC endpoint."`
}

func (s *Server) latestNotes(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
	ps, err := s.fetchRecentProposalsCached(ctx, 1, s.rpcURL)
	if err != nil {
		return nil, nil, fmt.Errorf("list GovDAO proposals: %w", err)
	}
	proposals := ps.Proposals
	if s.public && len(proposals) > 2 {
		// The hosted server shows the two newest proposals; public mode never
		// starts a cold preview from latest_notes.
		proposals = proposals[len(proposals)-2:]
	}
	var b strings.Builder
	b.WriteString("# Latest GovDAO proposal previews\n\n")
	if len(proposals) == 0 {
		b.WriteString("No proposals were found.\n")
		return textResult(b.String()), nil, nil
	}
	if s.public {
		for _, p := range proposals {
			c, ok, e := s.loadPublicCacheEntry(p.ID)
			if !ok {
				fmt.Fprintf(&b, "## Proposal #%d: %s\n\nNot cached yet. Run preview_proposal with proposal_id=%d to compute it (heavy previews are capped per day).\n\n", p.ID, p.Title, p.ID)
				continue
			}
			if c.Outcome != "" && c.Outcome != OutcomeOK {
				reason := "preview failed for this proposal; cached result will not rerun soon"
				if c.Outcome == OutcomeNotFound {
					reason = "proposal does not exist on mainnet"
				}
				fmt.Fprintf(&b, "## Proposal #%d: preview unavailable\n\n%s\n\n", p.ID, reason)
				continue
			}
			if e != nil {
				fmt.Fprintf(&b, "## Proposal #%d: preview unavailable\n\n%s\n\n", p.ID, e)
				continue
			}
			res := cachedPreviewResult(c)
			fmt.Fprintf(&b, "## Proposal #%d: %s\n\n", p.ID, p.Title)
			if len(res.Content) > 0 {
				if t, ok := res.Content[0].(*mcp.TextContent); ok {
					b.WriteString(t.Text)
					b.WriteString("\n")
				}
			}
		}
		return textResult(b.String()), nil, nil
	}
	for _, p := range proposals {
		res, _, e := s.previewProposal(ctx, nil, previewProposalInput{ProposalID: p.ID})
		if e != nil {
			fmt.Fprintf(&b, "## Proposal #%d: preview unavailable\n\n%s\n\n", p.ID, e)
			continue
		}
		fmt.Fprintf(&b, "## Proposal #%d: %s\n\n", p.ID, p.Title)
		if len(res.Content) > 0 {
			if t, ok := res.Content[0].(*mcp.TextContent); ok {
				b.WriteString(t.Text)
				b.WriteString("\n")
			}
		}
	}
	return textResult(b.String()), nil, nil
}

func (s *Server) watchOnce(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
	statePath, err := s.resolve(".cache/watch/mcp-watch-state.json")
	if err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(filepath.Dir(statePath), 0755); err != nil {
		return nil, nil, err
	}
	state, err := watch.LoadState(statePath)
	if err != nil {
		return nil, nil, err
	}
	client := rpc.New(s.rpcURL)
	if !state.Seeded {
		ps, e := watch.List(client, 1)
		if e != nil {
			return nil, nil, e
		}
		if len(ps) == 0 {
			return textResult("# GovDAO watch\n\nNo proposals found.\n"), nil, nil
		}
		max := ps[len(ps)-1].ID - 1
		if max < 0 {
			max = 0
		}
		for id := 1; id <= max; id++ {
			state.Put(&watch.Record{ID: id, Done: true, Seeded: true})
		}
		state.Seeded = true
	}
	ps, err := watch.New(client, state.Highest())
	if err != nil {
		return nil, nil, err
	}
	var b strings.Builder
	b.WriteString("# New GovDAO proposal previews\n\n")
	if len(ps) == 0 {
		b.WriteString("No new proposals since the previous pass.\n")
		return textResult(b.String()), nil, nil
	}
	for _, p := range ps {
		res, _, e := s.previewProposal(ctx, nil, previewProposalInput{ProposalID: p.ID})
		if e != nil {
			fmt.Fprintf(&b, "## Proposal #%d: preview failed\n\n%s\n\n", p.ID, e)
			continue
		}
		fmt.Fprintf(&b, "## Proposal #%d: %s\n\n", p.ID, p.Title)
		if len(res.Content) > 0 {
			if t, ok := res.Content[0].(*mcp.TextContent); ok {
				b.WriteString(t.Text)
				b.WriteByte('\n')
			}
		}
		state.Put(&watch.Record{ID: p.ID, Title: p.Title, Status: p.Status, Done: true, Seeded: true})
	}
	if err := state.Save(statePath); err != nil {
		return nil, nil, err
	}
	return textResult(b.String()), nil, nil
}

func (s *Server) compareNotes(ctx context.Context, _ *mcp.CallToolRequest, in proposalInput) (*mcp.CallToolResult, any, error) {
	if in.ProposalID <= 0 {
		return nil, nil, fmt.Errorf("proposal_id must be positive")
	}
	url := strings.TrimSpace(in.RPC)
	if url == "" {
		url = "https://rpc.onyx.testnets.gno.land"
	}
	md, err := rpc.New(url).Render(report.NotesPkgPath, fmt.Sprintf("proposal/%d", in.ProposalID))
	if err != nil {
		return nil, nil, fmt.Errorf("read proposal notes from Onyx testnet: %w", err)
	}
	return textResult(fmt.Sprintf("# Published notes for proposal #%d\n\n%s\n\nCompare the report digest values above. Matching values mean the report contents agree; they do not prove the preview matches mainnet.\n", in.ProposalID, md)), nil, nil
}

type predictInput struct {
	TxFile         string `json:"tx_file" jsonschema:"Path to std.Tx JSON, confined to the Foresight repo root."`
	Signer         string `json:"signer,omitempty" jsonschema:"Optional local stand-in key name."`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"Preview timeout, 10 to 3600 seconds."`
}

type publishInput struct {
	NoteFile   string `json:"note_file" jsonschema:"Path to a note JSON file, confined to the Foresight repo root."`
	ProposalID int    `json:"proposal_id" jsonschema:"GovDAO proposal id represented by this note."`
	Confirm    bool   `json:"confirm,omitempty" jsonschema:"Must be true to broadcast. Omit or false to simulate only."`
}

type snapshotInput struct {
	Pages     []string `json:"pages,omitempty" jsonschema:"Realm page selectors in pkgpath:renderpath form."`
	Addresses []string `json:"addresses,omitempty" jsonschema:"Addresses whose balances to read."`
	RPC       string   `json:"rpc,omitempty" jsonschema:"Optional RPC endpoint."`
}

func (s *Server) snapshot(_ context.Context, _ *mcp.CallToolRequest, in snapshotInput) (*mcp.CallToolResult, any, error) {
	url := strings.TrimSpace(in.RPC)
	if url == "" {
		url = s.rpcURL
	}
	snap, err := preview.Snapshot(rpc.New(url), in.Pages, in.Addresses)
	if err != nil {
		return nil, nil, err
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return textResult("# Chain snapshot\n\nRead-only data from `" + url + "`.\n\n```json\n" + string(data) + "\n```\n"), snap, nil
}

type backtestInput struct {
	Truth           []string `json:"truth" jsonschema:"Repo-relative outcome JSONL paths."`
	Predictions     []string `json:"predictions" jsonschema:"Repo-relative prediction JSONL paths."`
	MainnetFailRate float64  `json:"mainnet_fail_rate,omitempty" jsonschema:"Optional actual base failure rate, e.g. 0.0022157."`
}

func (s *Server) backtest(_ context.Context, _ *mcp.CallToolRequest, in backtestInput) (*mcp.CallToolResult, any, error) {
	var truth, preds []backtest.Result
	for _, p := range in.Truth {
		path, e := s.resolve(p)
		if e != nil {
			return nil, nil, e
		}
		rs, e := backtest.ReadJSONL(path)
		if e != nil {
			return nil, nil, e
		}
		truth = append(truth, rs...)
	}
	for _, p := range in.Predictions {
		path, e := s.resolve(p)
		if e != nil {
			return nil, nil, e
		}
		rs, e := backtest.ReadJSONL(path)
		if e != nil {
			return nil, nil, e
		}
		preds = append(preds, rs...)
	}
	score := backtest.CompareWith(truth, preds, backtest.Options{MainnetFailRate: in.MainnetFailRate})
	return textResult("# Backtest\n\n" + score.Markdown()), score, nil
}

type shadowInput struct {
	Scoreboard string `json:"scoreboard,omitempty" jsonschema:"Repo-relative scoreboard path; defaults to data/shadow/scoreboard.jsonl."`
}

func (s *Server) shadowReport(_ context.Context, _ *mcp.CallToolRequest, in shadowInput) (*mcp.CallToolResult, any, error) {
	p := in.Scoreboard
	if strings.TrimSpace(p) == "" {
		p = "data/shadow/scoreboard.jsonl"
	}
	path, err := s.resolve(p)
	if err != nil {
		return nil, nil, err
	}
	rs, err := shadow.Read(path)
	if err != nil {
		return nil, nil, err
	}
	sum := shadow.Sum(rs)
	return textResult("# Shadow report\n\n" + sum.Markdown()), sum, nil
}

func (s *Server) shadowScore(ctx context.Context, _ *mcp.CallToolRequest, in shadowInput) (*mcp.CallToolResult, any, error) {
	outDir := ".cache/watch"
	scoreboard := in.Scoreboard
	if strings.TrimSpace(scoreboard) == "" {
		scoreboard = "data/shadow/scoreboard.jsonl"
	}
	outPath, err := s.resolve(outDir)
	if err != nil {
		return nil, nil, err
	}
	scorePath, err := s.resolve(scoreboard)
	if err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(filepath.Dir(scorePath), 0755); err != nil {
		return nil, nil, err
	}
	if _, err := os.Stat(scorePath); os.IsNotExist(err) {
		if err := os.WriteFile(scorePath, nil, 0644); err != nil {
			return nil, nil, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	client := rpc.New(s.rpcURL)
	records, err := shadow.ScoreNotes(ctx, shadow.ScoreOptions{Client: client, Executions: &shadow.ExecutionFinder{Indexer: watch.NewIndexer(s.indexerURL), Client: client}, OutDir: outPath, Scoreboard: scorePath})
	if err != nil {
		return nil, nil, err
	}
	all, err := shadow.Read(scorePath)
	if err != nil {
		return nil, nil, err
	}
	sum := shadow.Sum(all)
	return textResult(fmt.Sprintf("# Shadow score\n\nThis pass added or refreshed %d record(s).\n\n%s", len(records), sum.Markdown())), sum, nil
}

func (s *Server) publishNote(ctx context.Context, _ *mcp.CallToolRequest, in publishInput) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(in.NoteFile) == "" || in.ProposalID <= 0 {
		return nil, nil, fmt.Errorf("note_file and a positive proposal_id are required")
	}
	path, err := s.resolve(in.NoteFile)
	if err != nil {
		return nil, nil, fmt.Errorf("note file: %w", err)
	}
	bin := filepath.Join(s.root, "bin/foresight")
	if _, err := os.Stat(bin); err != nil {
		return nil, nil, fmt.Errorf("foresight binary missing at %s; build it with `go build -o bin/foresight ./cmd/foresight`", bin)
	}
	args := []string{"publish", "-note", path, "-proposal", fmt.Sprint(in.ProposalID), "-network", "gnoland-1", "-chainid", "onyx-1", "-remote", "https://rpc.onyx.testnets.gno.land:443", "-home", filepath.Join(s.root, "data/local/keys"), "-key", "fsuser"}
	mode := "simulation"
	if !in.Confirm {
		args = append(args, "-simulate")
	} else {
		mode = "Onyx testnet broadcast"
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = s.root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, nil, fmt.Errorf("publish %s failed: %s", mode, sanitizePublishOutput(string(out)))
	}
	return textResult(fmt.Sprintf("# Note publish %s\n\n%s", mode, sanitizePublishOutput(string(out)))), nil, nil
}

func sanitizePublishOutput(s string) string {
	lines := strings.Split(s, "\n")
	var safe []string
	for _, line := range lines {
		l := strings.ToLower(line)
		if strings.Contains(l, "password") || strings.Contains(l, "private key") || strings.Contains(l, "mnemonic") || strings.Contains(l, "seed") {
			continue
		}
		if strings.TrimSpace(line) != "" {
			safe = append(safe, line)
		}
	}
	if len(safe) == 0 {
		return "Publish command completed. Sensitive output was suppressed."
	}
	return strings.Join(safe, "\n")
}

func (s *Server) predictTx(ctx context.Context, req *mcp.CallToolRequest, in predictInput) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(in.TxFile) == "" {
		return nil, nil, fmt.Errorf("tx_file is required")
	}
	res, _, err := s.previewTx(ctx, req, previewTxInput{TxFile: in.TxFile, Signer: in.Signer, TimeoutSeconds: in.TimeoutSeconds})
	if err != nil {
		return nil, nil, err
	}
	var note string
	if len(res.Content) > 0 {
		if t, ok := res.Content[0].(*mcp.TextContent); ok {
			note = t.Text
		}
	}
	return textResult("# Transaction failure estimate\n\nThis transaction " + "was simulated on the local fork. This is not a reliable forecast: on the mainnet-like backtest, precision is 8.07% at mainnet's real 0.22% failure rate, with a 2.29% false-alarm rate. This still produces many false alarms, and the fork can drift. Do not treat this as transaction safety approval.\n\n" + note), nil, nil
}

func registerPrompts(s *mcp.Server) {
	s.AddPrompt(&mcp.Prompt{Name: "should_i_vote", Description: "Review a GovDAO proposal before voting.", Arguments: []*mcp.PromptArgument{{Name: "proposal_id", Description: "GovDAO proposal number", Required: true}}}, func(_ context.Context, r *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		id := r.Params.Arguments["proposal_id"]
		return &mcp.GetPromptResult{Description: "Review a proposal with a local simulation.", Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: "Should I vote yes on GovDAO proposal " + id + "? Call preview_proposal, then explain the note and its caveats in plain language. Do not make the vote for me."}}}}, nil
	})
	s.AddPrompt(&mcp.Prompt{Name: "is_transaction_safe", Description: "Inspect a transaction before signing.", Arguments: []*mcp.PromptArgument{{Name: "tx_file", Description: "Path to a transaction JSON file", Required: true}}}, func(_ context.Context, r *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		path := r.Params.Arguments["tx_file"]
		return &mcp.GetPromptResult{Description: "Inspect a transaction with Foresight.", Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: "Is this transaction safe? Preview the transaction file " + path + " with preview_tx. Explain failures, red flags, and what the local fork cannot prove."}}}}, nil
	})
}
