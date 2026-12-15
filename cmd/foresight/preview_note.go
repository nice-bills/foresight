package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/nice-bills/foresight/internal/mcpserver"
)

// cmdPreviewNote computes and caches one public GovDAO proposal note or one
// allowlisted red-team test proposal note. It is the heavy worker behind the
// hosted Modal heavy preview function.
func cmdPreviewNote(args []string) error {
	fs := flag.NewFlagSet("preview-note", flag.ContinueOnError)
	root := fs.String("root", ".", "repo root (holds the fork cache, testdata/redteam and toolchain)")
	rpcURL := fs.String("rpc", "https://rpc.gno.land", "mainnet RPC")
	indexerURL := fs.String("indexer", "https://indexer.gno.land/graphql/query", "tx-indexer GraphQL URL")
	notesDir := fs.String("notes-dir", "", "directory for cached proposal notes (default <root>/.cache/notes)")
	proposalID := fs.Int("proposal", 0, "GovDAO proposal id (positive)")
	testProposal := fs.String("test-proposal", "", "allowlisted red-team test proposal bare name")
	listTest := fs.Bool("list-test-proposals", false, "print the allowlisted test proposals as JSON")
	timeout := fs.Duration("timeout", mcpserver.PublicPreviewTimeout, "maximum time for this preview")
	force := fs.Bool("force", false, "recompute even when an older cached note exists")
	if err := fs.Parse(args); err != nil {
		return err
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	if *listTest {
		srv := mcpserver.New(mcpserver.Options{Root: abs, Public: true, NotesDir: *notesDir})
		return json.NewEncoder(os.Stdout).Encode(srv.TestProposals())
	}
	hasID := *proposalID > 0
	hasTest := *testProposal != ""
	if hasID == hasTest {
		return fmt.Errorf("preview-note needs exactly one of a positive -proposal id or -test-proposal name")
	}
	logf := func(format string, a ...any) {
		fmt.Fprintf(os.Stderr, "foresight preview-note "+format+"\n", a...)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *timeout > 0 && *timeout != mcpserver.PublicPreviewTimeout {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *timeout)
		defer cancel()
	}
	srv := mcpserver.New(mcpserver.Options{
		Root:       abs,
		RPCURL:     *rpcURL,
		IndexerURL: *indexerURL,
		Log:        logf,
		Public:     true,
		NotesDir:   *notesDir,
	})
	var out mcpserver.PublicPreviewOutcome
	if hasTest {
		out, err = srv.PreviewTestNoteWorkerForce(ctx, *testProposal, *force)
	} else {
		out, err = srv.PreviewNoteWorkerForce(ctx, *proposalID, *force)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
