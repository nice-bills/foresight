// Command support for `foresight mcp`, the stdio MCP server. See docs/mcp.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/nice-bills/foresight/internal/mcpserver"
)

// cmdMCP serves Foresight's preview tools to an AI agent over stdin/stdout.
// stdout carries the MCP protocol, so every log line goes to stderr.
func cmdMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	root := fs.String("root", ".", "repo root (holds .cache/fork, bin/ and data/local/keys)")
	rpcURL := fs.String("rpc", "https://rpc.gno.land", "mainnet RPC to read GovDAO proposals and published notes from")
	indexerURL := fs.String("indexer", "https://indexer.gno.land/graphql/query", "tx-indexer GraphQL URL (fetches a live proposal's creation body)")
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
		Root:       abs,
		RPCURL:     *rpcURL,
		IndexerURL: *indexerURL,
		Log:        logf,
	})
	return srv.Run(ctx)
}
