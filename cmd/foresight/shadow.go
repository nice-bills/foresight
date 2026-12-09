package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/shadow"
	"github.com/nice-bills/foresight/internal/watch"
)

// cmdShadow is the umbrella for shadow mode:
//
//	foresight shadow retro  score every already-executed proposal
//	foresight shadow score  score notes the watcher wrote, once they execute
//	foresight shadow report print the scoreboard summary
//
// Everything here is read-only towards mainnet. Retro previews run on the local
// fork, so they must be wrapped in flock .cache/fork/heavy.lock like every
// other node-heavy step.
func cmdShadow(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: foresight shadow retro|score|report [flags]")
	}
	switch args[0] {
	case "retro":
		return cmdShadowRetro(args[1:])
	case "score":
		return cmdShadowScore(args[1:])
	case "report":
		return cmdShadowReport(args[1:])
	}
	return fmt.Errorf("shadow: unknown subcommand %q (retro, score, report)", args[0])
}

func cmdShadowRetro(args []string) error {
	fs := flag.NewFlagSet("shadow retro", flag.ExitOnError)
	rpcURL := fs.String("rpc", "https://rpc.gno.land", "mainnet RPC (read-only)")
	indexerURL := fs.String("indexer", "https://indexer.gno.land/graphql/query", "tx-indexer GraphQL URL")
	out := fs.String("out", ".cache/shadow", "directory for notes and extracted bodies")
	scoreboard := fs.String("scoreboard", "data/shadow/scoreboard.jsonl", "scoreboard JSONL to append to")
	root := fs.String("root", ".", "repo root (holds .cache/fork, bin/ and data/local/keys)")
	ids := fs.String("ids", "", "comma-separated proposal ids (default: every executed proposal)")
	pages := fs.Int("pages", 5, "GovDAO list pages to read")
	reuse := fs.Bool("reuse", false, "score notes already in -out instead of previewing again (no node needed)")
	timeout := fs.Duration("timeout", 3*time.Hour, "hard limit on the whole run")
	maxBlocks := fs.Int("max-blocks", 120, "block-scan fallback depth for proposal creation")
	fs.Parse(args)

	var wanted []int
	if *ids != "" {
		for _, s := range strings.Split(*ids, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(s))
			if err != nil {
				return fmt.Errorf("shadow retro: -ids: %w", err)
			}
			wanted = append(wanted, n)
		}
	}
	client := rpc.New(*rpcURL)
	ix := watch.NewIndexer(*indexerURL)
	o := shadow.RetroOptions{
		Client:     client,
		Executions: &shadow.ExecutionFinder{Indexer: ix, Client: client, Log: watchLogf},
		OutDir:     *out,
		Scoreboard: *scoreboard,
		IDs:        wanted,
		Pages:      *pages,
		Reuse:      *reuse,
		Log:        watchLogf,
	}
	if !*reuse {
		abs, _ := filepath.Abs(*root)
		o.Finder = &watch.Finder{Indexer: ix, Chain: client, MaxBlocks: *maxBlocks, Log: watchLogf}
		o.Previewer = watch.RunnerPreviewer{Root: abs, Log: watchLogf}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()

	recs, err := shadow.Retro(ctx, o)
	if err != nil {
		return err
	}
	watchLogf("shadow retro: %d proposal(s) scored; scoreboard %s", len(recs), *scoreboard)
	return printScoreboard(*scoreboard)
}

func cmdShadowScore(args []string) error {
	fs := flag.NewFlagSet("shadow score", flag.ExitOnError)
	rpcURL := fs.String("rpc", "https://rpc.gno.land", "mainnet RPC (read-only)")
	indexerURL := fs.String("indexer", "https://indexer.gno.land/graphql/query", "tx-indexer GraphQL URL")
	out := fs.String("out", ".cache/watch", "watch output directory holding proposal-*.json notes")
	scoreboard := fs.String("scoreboard", "data/shadow/scoreboard.jsonl", "scoreboard JSONL to append to")
	fs.Parse(args)

	client := rpc.New(*rpcURL)
	_, err := shadow.ScoreNotes(context.Background(), shadow.ScoreOptions{
		Client:     client,
		Executions: &shadow.ExecutionFinder{Indexer: watch.NewIndexer(*indexerURL), Client: client, Log: watchLogf},
		OutDir:     *out,
		Scoreboard: *scoreboard,
		Log:        watchLogf,
	})
	if err != nil {
		return err
	}
	return printScoreboard(*scoreboard)
}

func cmdShadowReport(args []string) error {
	fs := flag.NewFlagSet("shadow report", flag.ExitOnError)
	scoreboard := fs.String("scoreboard", "data/shadow/scoreboard.jsonl", "scoreboard JSONL to read")
	fs.Parse(args)
	return printScoreboard(*scoreboard)
}

// printScoreboard renders the aggregate and the wrong claims to stdout. The
// same Markdown is what docs/shadow.md quotes, so the document is generated
// from the JSONL rather than retyped.
func printScoreboard(path string) error {
	rs, err := shadow.Read(path)
	if err != nil {
		return err
	}
	s := shadow.Sum(rs)
	fmt.Print(s.Markdown())
	wrong := shadow.WrongClaims(rs)
	if len(wrong) > 0 {
		fmt.Println("\n### Wrong claims and misses")
		for _, w := range wrong {
			fmt.Println("- " + w)
		}
	}
	return nil
}
