// Command foresight previews what a gno.land transaction would change.
//
//	foresight snapshot -rpc URL -page pkg:path ... -addr g1... > snap.json
//	foresight note -before b.json -after a.json -outcome o.json -title T [-json]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/nice-bills/foresight/internal/backtest"
	"github.com/nice-bills/foresight/internal/preview"
	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/watch"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "snapshot":
		err = cmdSnapshot(os.Args[2:])
	case "note":
		err = cmdNote(os.Args[2:])
	case "preview":
		err = cmdPreview(os.Args[2:])
	case "backtest":
		err = cmdBacktest(os.Args[2:])
	case "watch":
		err = cmdWatch(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "foresight:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: foresight snapshot|note|preview|backtest|watch [flags]")
	os.Exit(2)
}

func cmdSnapshot(args []string) error {
	fs := flag.NewFlagSet("snapshot", flag.ExitOnError)
	url := fs.String("rpc", "https://rpc.gno.land", "node RPC URL")
	var pages, addrs multi
	fs.Var(&pages, "page", "pkgpath:renderpath (repeatable)")
	fs.Var(&addrs, "addr", "address to record balances of (repeatable)")
	fs.Parse(args)
	s, err := preview.Snapshot(rpc.New(*url), pages, addrs)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(s)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func cmdNote(args []string) error {
	fs := flag.NewFlagSet("note", flag.ExitOnError)
	bf := fs.String("before", "", "before snapshot JSON")
	af := fs.String("after", "", "after snapshot JSON")
	of := fs.String("outcome", "", "outcome JSON (optional; default success)")
	title := fs.String("title", "transaction", "note title")
	asJSON := fs.Bool("json", false, "print JSON instead of markdown")
	large := fs.Int64("large", 1_000_000_000, "ugnot outflow that counts as large")
	fs.Parse(args)
	var before, after report.Snapshot
	if err := readJSON(*bf, &before); err != nil {
		return err
	}
	if err := readJSON(*af, &after); err != nil {
		return err
	}
	out := report.Outcome{Success: true}
	if *of != "" {
		if err := readJSON(*of, &out); err != nil {
			return err
		}
	}
	n := report.Build(*title, before, after, out, report.DefaultRules(*large))
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(struct {
			*report.Note
			Digest string `json:"digest"`
		}{n, n.Digest()})
	}
	fmt.Print(n.Markdown())
	fmt.Printf("\n_Report digest: `%s`_\n", n.Digest())
	return nil
}

func cmdBacktest(args []string) error {
	fs := flag.NewFlagSet("backtest", flag.ExitOnError)
	tf := fs.String("truth", "data/corpus/failed.jsonl", "what mainnet said (JSONL)")
	pf := fs.String("pred", "", "Foresight's predictions (JSONL: hash, success, error)")
	fs.Parse(args)
	truth, err := backtest.ReadJSONL(*tf)
	if err != nil {
		return err
	}
	var preds []backtest.Result
	if *pf != "" {
		if preds, err = backtest.ReadJSONL(*pf); err != nil {
			return err
		}
	}
	fmt.Print(backtest.Compare(truth, preds).Markdown())
	return nil
}

func cmdPreview(args []string) error {
	fs := flag.NewFlagSet("preview", flag.ExitOnError)
	prop := fs.String("proposal", "", "MsgRun body that creates a GovDAO proposal")
	title := fs.String("title", "", "note title (default: file name)")
	root := fs.String("root", ".", "repo root (holds .cache/fork and bin/)")
	asJSON := fs.Bool("json", false, "print JSON")
	var setup multi
	fs.Var(&setup, "deploy", "dir=pkgpath to deploy before creating the proposal (repeatable)")
	fs.Parse(args)
	if *prop == "" {
		return fmt.Errorf("-proposal is required")
	}
	if *title == "" {
		*title = filepath.Base(*prop)
	}
	abs, _ := filepath.Abs(*root)
	r := preview.DefaultRunner(abs, func(f string, a ...any) { fmt.Fprintf(os.Stderr, f+"\n", a...) })
	for _, d := range setup {
		dir, path, ok := strings.Cut(d, "=")
		if !ok {
			return fmt.Errorf("-deploy wants dir=pkgpath, got %q", d)
		}
		r.Setup = append(r.Setup, preview.Pkg{Dir: dir, Path: path})
	}
	n, tm, err := r.Proposal(*title, *prop)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "timings:", tm)
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(struct {
			*report.Note
			Digest string `json:"digest"`
		}{n, n.Digest()})
	}
	fmt.Print(n.Markdown())
	fmt.Printf("\n_Report digest: `%s`_\n", n.Digest())
	return nil
}

func logf(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "foresight watch "+time.Now().Format("15:04:05")+" "+format+"\n", a...)
}

// cmdWatch auto-previews new mainnet GovDAO proposals. It only reads
// mainnet (vm/qrender, block_results, the tx-indexer); the preview itself
// runs on the local fork owned by the preview tooling.
func cmdWatch(args []string) error {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	rpcURL := fs.String("rpc", "https://rpc.gno.land", "mainnet RPC to read proposals and events from")
	indexerURL := fs.String("indexer", "https://indexer.gno.land/graphql/query", "tx-indexer GraphQL URL (decoded tx bodies)")
	out := fs.String("out", ".cache/watch", "output directory for reports, bodies and state")
	statePath := fs.String("state", "", "state file (default <out>/state.json)")
	interval := fs.Duration("interval", 60*time.Second, "poll interval")
	once := fs.Bool("once", false, "one pass, then exit")
	dry := fs.Bool("dry", false, "detect and extract only; never start the fork or preview")
	root := fs.String("root", ".", "repo root (holds .cache/fork, bin/ and data/local/keys)")
	maxBlocks := fs.Int("max-blocks", 120, "how far back to scan blocks when the indexer misses a creation")
	pages := fs.Int("pages", 5, "GovDAO list pages to read")
	fs.Parse(args)

	if *statePath == "" {
		*statePath = filepath.Join(*out, "state.json")
	}
	st, err := watch.LoadState(*statePath)
	if err != nil {
		return err
	}
	client := rpc.New(*rpcURL)
	o := &watch.Options{
		Renderer:  client,
		State:     st,
		StatePath: *statePath,
		OutDir:    *out,
		Dry:       *dry,
		MaxPages:  *pages,
		Log:       logf,
		Finder: &watch.Finder{
			Indexer:   watch.NewIndexer(*indexerURL),
			Chain:     client,
			MaxBlocks: *maxBlocks,
			Log:       logf,
		},
	}
	if !*dry {
		abs, _ := filepath.Abs(*root)
		o.Previewer = watch.RunnerPreviewer{Root: abs, Log: logf}
	}

	if *once {
		ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
		defer cancel()
		sum, err := watch.RunOnce(ctx, o)
		logf("checked %d: %d new, %d extracted, %d previewed, %d failed, %d skipped",
			sum.Seen, sum.New, sum.Extracted, sum.Previewed, sum.Failed, sum.Skipped)
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return watch.Run(ctx, o, *interval)
}
