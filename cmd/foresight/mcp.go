// Command support for `foresight mcp`, the MCP server over stdio or
// streamable HTTP. See docs/mcp.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/nice-bills/foresight/internal/mcpserver"
)

// cmdMCP serves Foresight's preview tools to an AI agent over stdin/stdout.
// stdout carries the MCP protocol, so every log line goes to stderr.
func cmdMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	root := fs.String("root", ".", "repo root (holds .cache/fork, bin/ and data/local/keys)")
	rpcURL := fs.String("rpc", "https://rpc.gno.land", "mainnet RPC to read GovDAO proposals and published notes from")
	indexerURL := fs.String("indexer", "https://indexer.gno.land/graphql/query", "tx-indexer GraphQL URL (fetches a live proposal's creation body)")
	httpAddr := fs.String("http", "", "serve MCP over streamable HTTP at this address instead of stdio, for example :8080")
	publicMode := fs.Bool("public", false, "hosted public mode: safe tools only, real mainnet proposal ids only, cached notes")
	notesDir := fs.String("notes-dir", "", "directory for cached proposal notes (default <root>/.cache/notes)")
	corsOrigin := fs.String("cors-origin", "", "browser origin allowed by the JSON API (default https://foresight-gno.onrender.com)")
	previewBridge := fs.String("preview-bridge", "", "local HTTP bridge URL for cold public previews (hosted Modal light mode)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	logf := func(format string, a ...any) {
		fmt.Fprintf(os.Stderr, "foresight mcp "+format+"\n", a...)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := mcpserver.New(mcpserver.Options{
		Root:             abs,
		RPCURL:           *rpcURL,
		IndexerURL:       *indexerURL,
		Log:              logf,
		Public:           *publicMode,
		NotesDir:         *notesDir,
		CORSOrigin:       *corsOrigin,
		PreviewBridgeURL: *previewBridge,
	})
	if *httpAddr == "" {
		return srv.Run(ctx)
	}
	writeTimeout := 15 * time.Minute
	if *publicMode {
		writeTimeout = mcpserver.PublicPreviewTimeout + 15*time.Second
	}
	httpSrv := &http.Server{
		Addr:              *httpAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	errc := make(chan error, 1)
	go func() {
		logf("http listening on %s (public=%v)", *httpAddr, *publicMode)
		errc <- httpSrv.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
		return nil
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
