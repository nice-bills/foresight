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

// cmdPreviewNote computes and caches one public GovDAO proposal note. It is
// the heavy worker behind the hosted Modal heavy preview function.
func cmdPreviewNote(args []string) error {
	fs := flag.NewFlagSet("preview-note", flag.ContinueOnError)
	root := fs.String("root", ".", "repo root (holds the fork cache and toolchain)")
	rpcURL := fs.String("rpc", "https://rpc.gno.land", "mainnet RPC")
	indexerURL := fs.String("indexer", "https://indexer.gno.land/graphql/query", "tx-indexer GraphQL URL")
	notesDir := fs.String("notes-dir", "", "directory for cached proposal notes (default <root>/.cache/notes)")
	proposalID := fs.Int("proposal", 0, "GovDAO proposal id (positive)")
	timeout := fs.Duration("timeout", mcpserver.PublicPreviewTimeout, "maximum time for this preview")
	force := fs.Bool("force", false, "recompute even when an older cached note exists")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *proposalID <= 0 {
		return fmt.Errorf("preview-note needs a positive -proposal id")
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		return err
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
	out, err := srv.PreviewNoteWorkerForce(ctx, *proposalID, *force)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
