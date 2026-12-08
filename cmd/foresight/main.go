// Command foresight previews what a gno.land transaction would change.
//
//	foresight snapshot -rpc URL -page pkg:path ... -addr g1... > snap.json
//	foresight note -before b.json -after a.json -outcome o.json -title T [-json]
//	foresight preview -tx tx.json [-signer fs1]   # any unsigned MsgCall/MsgRun/MsgSend
//	foresight preview -msg-call pkgpath,func,args... [-send 1000000ugnot]
//	foresight preview -proposal body.gno [-deploy dir=pkgpath ...]
//	foresight predict -corpus data/corpus/failed.jsonl -out preds.jsonl -node 127.0.0.1:26657
//	foresight backtest -truth data/corpus/failed.jsonl -pred preds.jsonl [-skipped preds.jsonl.skipped.jsonl]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/nice-bills/foresight/internal/backtest"
	"github.com/nice-bills/foresight/internal/fork"
	"github.com/nice-bills/foresight/internal/predict"
	"github.com/nice-bills/foresight/internal/preview"
	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/warm"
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
	case "warm":
		err = cmdWarm(os.Args[2:])
	case "backtest":
		err = cmdBacktest(os.Args[2:])
	case "predict":
		err = cmdPredict(os.Args[2:])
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
	fmt.Fprintln(os.Stderr, "usage: foresight snapshot|note|preview|predict|backtest|warm|watch [flags]")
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
	var tru, prd multi
	fs.Var(&tru, "truth", "what mainnet said (JSONL; repeatable, e.g. failed and succeeded corpora)")
	fs.Var(&prd, "pred", "Foresight's predictions (JSONL: hash, success, error; repeatable)")
	skf := fs.String("skipped", "", "skip log from `foresight predict -skips` (optional)")
	fs.Parse(args)
	if len(tru) == 0 {
		tru = append(tru, "data/corpus/failed.jsonl")
	}
	var truth, preds []backtest.Result
	for _, p := range tru {
		rs, err := backtest.ReadJSONL(p)
		if err != nil {
			return err
		}
		truth = append(truth, rs...)
	}
	for _, p := range prd {
		rs, err := backtest.ReadJSONL(p)
		if err != nil {
			return err
		}
		preds = append(preds, rs...)
	}
	fmt.Print(backtest.Compare(truth, preds).Markdown())
	if *skf != "" {
		skips, err := predict.LoadSkips(*skf)
		if err != nil {
			return err
		}
		fmt.Print(predict.SkipMarkdown(truth, preds, skips))
	}
	return nil
}

// cmdPredict simulates a corpus of real transactions against a running fork and
// writes predictions for `foresight backtest`.
func cmdPredict(args []string) error {
	fs := flag.NewFlagSet("predict", flag.ExitOnError)
	corpus := fs.String("corpus", "data/corpus/failed.jsonl", "corpus JSONL (failed.jsonl or govdao.jsonl)")
	out := fs.String("out", "predictions.jsonl", "predictions JSONL (resumed if it exists)")
	skips := fs.String("skips", "", "skip log (default: <out>.skipped.jsonl)")
	node := fs.String("node", "127.0.0.1:26657", "fork node RPC (host:port)")
	exports := fs.String("exports", "data/tx-exports", "tx-exports root (holds mainnet.gno.land/)")
	heights := fs.String("heights", "data/heights.jsonl", "heights.jsonl aligned with the export, for failed.jsonl")
	gnokey := fs.String("gnokey", "bin/gnokey", "gnokey binary")
	timeout := fs.Duration("timeout", 45*time.Second, "timeout per transaction")
	conc := fs.Int("concurrency", 1, "simulations to run in parallel (the node is shared: keep this at 1)")
	limit := fs.Int("limit", 0, "only predict the first N pending transactions")
	restart := fs.Bool("restart", false, "delete the output and start over")
	verbose := fs.Bool("v", false, "log every transaction")
	fs.Parse(args)

	if *skips == "" {
		*skips = *out + ".skipped.jsonl"
	}
	entries, err := predict.Load(*corpus)
	if err != nil {
		return err
	}
	need := map[int64]bool{}
	for _, e := range entries {
		if e.File == "" && e.Height > 0 {
			need[e.Height] = true
		}
	}
	loc, err := predict.NewLocator(*exports, *heights, need)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Fail before simulating anything if the fork is not answering.
	hctx, hcancel := context.WithTimeout(ctx, 10*time.Second)
	height, err := predict.NodeHeight(hctx, *node)
	hcancel()
	if err != nil {
		return fmt.Errorf("fork node %s: %w", *node, err)
	}

	sink, err := predict.OpenSink(*out, *skips, *restart)
	if err != nil {
		return err
	}
	defer sink.Close()

	remote := strings.TrimPrefix(strings.TrimPrefix(*node, "http://"), "https://")
	r := &predict.Runner{
		Loc:         loc,
		Sim:         predict.Gnokey{Bin: *gnokey, Remote: remote},
		Sink:        sink,
		Timeout:     *timeout,
		Concurrency: *conc,
		Limit:       *limit,
		ForkHeight:  height,
		Log:         func(f string, a ...any) {},
	}
	if *verbose {
		r.Log = func(f string, a ...any) { fmt.Fprintf(os.Stderr, f+"\n", a...) }
	}
	sum, err := r.Run(ctx, entries)
	fmt.Fprintln(os.Stderr, sum.String())
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "fork height %d; predictions in %s (skips in %s)\n", height, *out, *skips)
	return nil
}

func cmdPreview(args []string) error {
	fs := flag.NewFlagSet("preview", flag.ExitOnError)
	prop := fs.String("proposal", "", "MsgRun body that creates a GovDAO proposal")
	txFile := fs.String("tx", "", "unsigned transaction JSON (std.Tx) file, or - for stdin")
	msgCall := fs.String("msg-call", "", "one call as pkgpath,func[,arg...]")
	send := fs.String("send", "", "coins to send with -msg-call, e.g. 1000000ugnot")
	gasWanted := fs.Int64("gas-wanted", preview.DefaultGasWanted, "gas limit for -msg-call")
	gasFee := fs.String("gas-fee", preview.DefaultGasFee, "fee for -msg-call; it must cover the chain's gas price")
	signer := fs.String("signer", "fs1", "local test key standing in for the transaction's sender")
	title := fs.String("title", "", "note title (default: the file or the call)")
	root := fs.String("root", ".", "repo root (holds .cache/fork and bin/)")
	asJSON := fs.Bool("json", false, "print JSON")
	fast := fs.Bool("fast-blocks", false, "cold path only: make blocks back to back (skip_timeout_commit) so a tx confirms faster")
	warmMode := fs.Bool("warm", false, "use a node pre-started by the warm pool instead of starting one (see docs/fast-preview.md)")
	warmSize := fs.Int("warm-size", 1, "warm pool slots; each ready slot costs a node (~2GB peak)")
	warmWait := fs.Duration("warm-wait", 5*time.Minute, "how long -warm may wait for a node to become ready")
	warmRefill := fs.Bool("warm-refill", true, "queue a background refill after a warm preview so the next one is warm too")
	warmFallback := fs.Bool("warm-fallback", true, "run cold if the warm pool cannot provide a node")
	var setup multi
	fs.Var(&setup, "deploy", "dir=pkgpath to deploy before creating the proposal (repeatable)")
	var setupProps multi
	fs.Var(&setupProps, "setup-proposal", "MsgRun body to create+vote+execute before the target proposal (repeatable)")
	fs.Parse(args)

	modes := 0
	for _, m := range []string{*prop, *txFile, *msgCall} {
		if m != "" {
			modes++
		}
	}
	if modes != 1 {
		return fmt.Errorf("give exactly one of -proposal, -tx or -msg-call")
	}
	if (*txFile != "" || *msgCall != "") && (len(setup) > 0 || len(setupProps) > 0) {
		return fmt.Errorf("-deploy and -setup-proposal only apply to -proposal")
	}

	abs, _ := filepath.Abs(*root)
	keys := fork.Keys{Bin: filepath.Join(abs, "bin/gnokey"), Home: filepath.Join(abs, "data/local/keys"), ChainID: "gnoland-1", Remote: "127.0.0.1:26657"}
	logf := func(f string, a ...any) { fmt.Fprintf(os.Stderr, f+"\n", a...) }

	var n *report.Note
	var tm preview.Timings
	var err error
	txMode := false
	switch {
	case *prop != "":
		if *title == "" {
			*title = filepath.Base(*prop)
		}
		r := &preview.Runner{
			Node:   fork.Default(abs),
			Voters: []string{"fs1", "fs2", "fs3"},
			Rules:  report.DefaultRules(1_000_000_000),
			Log:    logf,
		}
		if *fast && *warmMode {
			return fmt.Errorf("-fast-blocks is for the cold path; warm nodes always use fast blocks")
		}
		// A warm lease is taken before the run so the wait for a node is
		// reported where its cost belongs, and released after the note prints.
		var lease *warm.Lease
		if *warmMode {
			pool, perr := warm.NewDefault(abs, *warmSize, true, logf)
			if perr != nil {
				if !*warmFallback {
					return fmt.Errorf("warm pool: %w", perr)
				}
				logf("warm pool unavailable (%v); running cold", perr)
			} else {
				ctx, cancel := context.WithTimeout(context.Background(), *warmWait)
				t0 := time.Now()
				lease, perr = pool.Acquire(ctx)
				cancel()
				if perr != nil {
					if !*warmFallback {
						return fmt.Errorf("warm pool: %w", perr)
					}
					logf("no warm node (%v); running cold", perr)
					lease = nil
				} else {
					logf("warm: slot %d ready in %.2fs", lease.Slot.ID, time.Since(t0).Seconds())
					defer lease.Release(*warmRefill)
					r.Warm = lease
					keys.Remote = lease.Remote()
				}
			}
		}
		if lease == nil && *fast {
			r.NodeConfig = &fork.NodeConfig{FastBlocks: true}
		}
		r.Keys = keys
		for _, d := range setup {
			dir, path, ok := strings.Cut(d, "=")
			if !ok {
				return fmt.Errorf("-deploy wants dir=pkgpath, got %q", d)
			}
			r.Setup = append(r.Setup, preview.Pkg{Dir: dir, Path: path})
		}
		r.SetupProposals = setupProps
		n, tm, err = r.Proposal(*title, *prop)

	case *msgCall != "":
		txMode = true
		var raw []byte
		if raw, err = preview.CallTx(*msgCall, *send, *gasWanted, *gasFee); err == nil {
			if *title == "" {
				*title = callTitle(*msgCall)
			}
			n, tm, err = previewTx(abs, keys, *signer, logf, *title, raw)
		}

	case *txFile != "":
		txMode = true
		var raw []byte
		if raw, err = readTx(*txFile); err == nil {
			if *title == "" {
				*title = txTitle(*txFile)
			}
			n, tm, err = previewTx(abs, keys, *signer, logf, *title, raw)
		}
	}
	if err != nil {
		return err
	}
	if txMode {
		fmt.Fprintln(os.Stderr, "timings:", tm.TxString())
	} else {
		fmt.Fprintln(os.Stderr, "timings:", tm)
	}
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

// previewTx is the shared tail of -tx and -msg-call.
func previewTx(root string, keys fork.Keys, signer string, logf func(string, ...any), title string, raw []byte) (*report.Note, preview.Timings, error) {
	r := &preview.TxRunner{
		Node:   fork.Default(root),
		Keys:   keys,
		Signer: signer,
		Rules:  report.DefaultRules(1_000_000_000),
		Log:    logf,
	}
	return r.Tx(title, raw)
}

func readTx(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(path)
}

func txTitle(path string) string {
	if path == "-" {
		return "transaction from stdin"
	}
	return filepath.Base(path)
}

// callTitle names a -msg-call by its target, since it has no file name.
func callTitle(spec string) string {
	parts := strings.Split(spec, ",")
	if len(parts) >= 2 {
		return parts[0] + "." + parts[1]
	}
	return "call"
}

// cmdWarm operates the warm pool that keeps nodes pre-started on fresh copies
// of the fork base, so a preview does not pay 21-24s of node startup.
//
//	foresight warm status                 # what is ready, starting or leased
//	foresight warm up [-size N]           # fill every slot now (blocking)
//	foresight warm refill -slot N         # fill one slot (what a released lease queues)
//	foresight warm down                   # stop every slot and drop its copy
func cmdWarm(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: foresight warm status|up|refill|down [flags]")
	}
	action := args[0]
	fs := flag.NewFlagSet("warm", flag.ExitOnError)
	root := fs.String("root", ".", "repo root (holds .cache/fork and bin/)")
	size := fs.Int("size", 1, "pool slots")
	slot := fs.Int("slot", -1, "slot for refill")
	fs.Parse(args[1:])
	abs, _ := filepath.Abs(*root)
	logf := func(f string, a ...any) { fmt.Fprintf(os.Stderr, f+"\n", a...) }

	if action == "status" {
		// Status must not need a starter: read the files only.
		l := warm.DefaultLayout(abs)
		p, err := warm.New(warm.Options{
			Root: l.Root, Base: l.Base, Size: *size,
			Starter: warm.NodeStarter{Layout: l}, Copier: warm.CopierFunc(warm.ReflinkCopy),
			Log: func(string, ...any) {},
		})
		if err != nil {
			return err
		}
		ms, err := p.Status()
		if err != nil {
			return err
		}
		for i, m := range ms {
			fmt.Printf("slot %d: %-8s rpc=%s height=%d since=%s\n", i, m.State, m.RPC, m.Height, m.Since)
		}
		return nil
	}

	pool, err := warm.NewDefault(abs, *size, true, logf)
	if err != nil {
		return err
	}
	ctx := context.Background()
	switch action {
	case "up":
		for i := 0; i < *size; i++ {
			if err := pool.Refill(ctx, i); err != nil {
				return fmt.Errorf("slot %d: %w", i, err)
			}
			logf("warm: slot %d ready", i)
		}
		return nil
	case "refill":
		if *slot < 0 {
			return fmt.Errorf("warm refill wants -slot N")
		}
		return pool.Refill(ctx, *slot)
	case "down":
		return pool.Down()
	default:
		return fmt.Errorf("warm: unknown action %q (status|up|refill|down)", action)
	}
}

func watchLogf(format string, a ...any) {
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
		Log:       watchLogf,
		MainnetHeight: func() (int64, error) {
			h, _, err := client.Height()
			return h, err
		},
		Finder: &watch.Finder{
			Indexer:   watch.NewIndexer(*indexerURL),
			Chain:     client,
			MaxBlocks: *maxBlocks,
			Log:       watchLogf,
		},
	}
	if !*dry {
		abs, _ := filepath.Abs(*root)
		o.Previewer = watch.RunnerPreviewer{Root: abs, Log: watchLogf}
	}

	if *once {
		ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
		defer cancel()
		sum, err := watch.RunOnce(ctx, o)
		watchLogf("checked %d: %d new, %d extracted, %d previewed, %d failed, %d skipped",
			sum.Seen, sum.New, sum.Extracted, sum.Previewed, sum.Failed, sum.Skipped)
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return watch.Run(ctx, o, *interval)
}
