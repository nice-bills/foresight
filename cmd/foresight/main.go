// Command foresight previews what a gno.land transaction would change.
//
//	foresight snapshot -rpc URL -page pkg:path ... -addr g1... > snap.json
//	foresight note -before b.json -after a.json -outcome o.json -title T [-json]
//	foresight preview -tx tx.json [-signer fsuser]   # any unsigned MsgCall/MsgRun/MsgSend
//	foresight preview -msg-call pkgpath,func,args... [-send 1000000ugnot]
//	foresight preview -proposal body.gno [-deploy dir=pkgpath ...]
//	foresight publish -note note.json -proposal N -network gnoland-1 [-simulate]
//	foresight predict -corpus data/corpus/failed.jsonl -out preds.jsonl -node 127.0.0.1:26657
//	foresight backtest -truth data/corpus/failed.jsonl -pred preds.jsonl [-skipped preds.jsonl.skipped.jsonl]
//	foresight mcp    # stdio MCP server for AI agents (see docs/mcp.md)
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
	"github.com/nice-bills/foresight/internal/shadow"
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
	case "publish":
		err = cmdPublish(os.Args[2:])
	case "warm":
		err = cmdWarm(os.Args[2:])
	case "backtest":
		err = cmdBacktest(os.Args[2:])
	case "predict":
		err = cmdPredict(os.Args[2:])
	case "watch":
		err = cmdWatch(os.Args[2:])
	case "shadow":
		err = cmdShadow(os.Args[2:])
	case "mcp":
		if len(os.Args) > 2 && os.Args[2] == "install" {
			err = cmdMCPInstall(os.Args[3:])
		} else {
			err = cmdMCP(os.Args[2:])
		}
	case "preview-note":
		err = cmdPreviewNote(os.Args[2:])
	case "setup":
		err = cmdSetup(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "foresight:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: foresight snapshot|note|preview|preview-note|publish|predict|backtest|warm|watch|shadow|mcp [flags]")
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
		return json.NewEncoder(os.Stdout).Encode(noteOutput{Note: n, Digest: n.Digest()})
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
	exactBase := fs.Bool("exact-base", false, "predictions came from the full-replay base-exact (labels missing state as drift)")
	failRate := fs.Float64("mainnet-fail-rate", 0, "mainnet's real failure rate (e.g. 0.0022157 for 778/351124); adds the at-rate precision")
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
	opts := backtest.Options{ExactBase: *exactBase, MainnetFailRate: *failRate}
	fmt.Print(backtest.CompareWith(truth, preds, opts).Markdown())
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

// previewModes are the three things `foresight preview` can run. Exactly one
// is chosen per run.
const (
	modeProposal = "proposal"
	modeTx       = "tx"
	modeCall     = "call"
)

// previewFlags is cmdPreview's parsed input. It is a struct so the decisions
// (which mode, which setup, whether a warm node is used) can be tested without
// a flag set, a node or a warm pool.
type previewFlags struct {
	proposal, txFile, msgCall, send, gasFee, signer, title, root string
	gasWanted                                                    int64
	fast, warm                                                   bool
	warmSize                                                     int
	warmWait                                                     time.Duration
	warmRefill, warmFallback                                     bool
	setup, setupProps                                            []string
	asJSON                                                       bool
}

// previewPlan is what one `foresight preview` run will do, decided before any
// node work: the mode, the prepared transaction (tx/call), the title and the
// keybase to sign with.
type previewPlan struct {
	mode       string
	title      string
	keys       fork.Keys
	raw        []byte // tx/call mode: the prepared transaction
	setup      []preview.Pkg
	setupProps []string
	warm       bool
	fast       bool
}

// planPreview validates the mode flags and prepares the run. It reads the
// transaction, so a bad file fails before a node is started or a warm lease is
// taken.
func planPreview(f previewFlags) (previewPlan, error) {
	modes := 0
	for _, m := range []string{f.proposal, f.txFile, f.msgCall} {
		if m != "" {
			modes++
		}
	}
	if modes != 1 {
		return previewPlan{}, fmt.Errorf("give exactly one of -proposal, -tx or -msg-call")
	}
	if (f.txFile != "" || f.msgCall != "") && (len(f.setup) > 0 || len(f.setupProps) > 0) {
		return previewPlan{}, fmt.Errorf("-deploy and -setup-proposal only apply to -proposal")
	}
	if f.fast && f.warm {
		return previewPlan{}, fmt.Errorf("-fast-blocks is for the cold path; warm nodes always use fast blocks")
	}
	abs, err := filepath.Abs(f.root)
	if err != nil {
		return previewPlan{}, err
	}
	p := previewPlan{
		title: f.title,
		keys: fork.Keys{
			Bin: filepath.Join(abs, "bin/gnokey"), Home: filepath.Join(abs, "data/local/keys"),
			ChainID: "gnoland-1", Remote: "127.0.0.1:26657",
		},
		warm: f.warm,
		fast: f.fast,
	}
	switch {
	case f.proposal != "":
		p.mode = modeProposal
		if p.title == "" {
			p.title = filepath.Base(f.proposal)
		}
		for _, d := range f.setup {
			dir, path, ok := strings.Cut(d, "=")
			if !ok {
				return previewPlan{}, fmt.Errorf("-deploy wants dir=pkgpath, got %q", d)
			}
			p.setup = append(p.setup, preview.Pkg{Dir: dir, Path: path})
		}
		p.setupProps = f.setupProps
	case f.msgCall != "":
		p.mode = modeCall
		raw, err := preview.CallTx(f.msgCall, f.send, f.gasWanted, f.gasFee)
		if err != nil {
			return previewPlan{}, err
		}
		p.raw = raw
		if p.title == "" {
			p.title = callTitle(f.msgCall)
		}
	default:
		p.mode = modeTx
		raw, err := readTx(f.txFile)
		if err != nil {
			return previewPlan{}, err
		}
		p.raw = raw
		if p.title == "" {
			p.title = txTitle(f.txFile)
		}
	}
	return p, nil
}

// useLease points the plan's keybase at the leased node: gnokey and the RPC
// client must both talk to the warm node, not the cold port.
func (p *previewPlan) useLease(l warmLease) { p.keys.Remote = l.Remote() }

// warmLease is the part of a warm.Lease a preview uses. Tests provide a fake.
type warmLease interface {
	URL() string    // JSON-RPC endpoint, e.g. http://127.0.0.1:26667
	Remote() string // host:port for gnokey
	Release(refill bool)
}

// warmPool is the part of warm.Pool a preview uses.
type warmPool interface {
	Acquire(ctx context.Context) (warmLease, error)
}

// takeWarm waits up to wait for a warm node. A pool that cannot be built, or a
// node that never becomes ready, is a fallback to the cold path when fallback
// is set, and a hard error otherwise. A nil lease with a nil error means "run
// cold".
func takeWarm(ctx context.Context, open func() (warmPool, error), wait time.Duration, fallback bool, logf func(string, ...any)) (warmLease, error) {
	pool, err := open()
	if err != nil {
		if !fallback {
			return nil, fmt.Errorf("warm pool: %w", err)
		}
		logf("warm pool unavailable (%v); running cold", err)
		return nil, nil
	}
	actx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	lease, err := pool.Acquire(actx)
	if err != nil {
		if !fallback {
			return nil, fmt.Errorf("warm pool: %w", err)
		}
		logf("no warm node (%v); running cold", err)
		return nil, nil
	}
	return lease, nil
}

func cmdPreview(args []string) error {
	fs := flag.NewFlagSet("preview", flag.ExitOnError)
	f := previewFlags{}
	fs.StringVar(&f.proposal, "proposal", "", "MsgRun body that creates a GovDAO proposal")
	fs.StringVar(&f.txFile, "tx", "", "unsigned transaction JSON (std.Tx) file, or - for stdin")
	fs.StringVar(&f.msgCall, "msg-call", "", "one call as pkgpath,func[,arg...]")
	fs.StringVar(&f.send, "send", "", "coins to send with -msg-call, e.g. 1000000ugnot")
	fs.Int64Var(&f.gasWanted, "gas-wanted", preview.DefaultGasWanted, "gas limit for -msg-call")
	fs.StringVar(&f.gasFee, "gas-fee", preview.DefaultGasFee, "fee for -msg-call; it must cover the chain's gas price")
	fs.StringVar(&f.signer, "signer", preview.DefaultSigner, "ordinary local test key standing in for the transaction's sender")
	fs.StringVar(&f.title, "title", "", "note title (default: the file or the call)")
	fs.StringVar(&f.root, "root", ".", "repo root (holds .cache/fork and bin/)")
	fs.BoolVar(&f.asJSON, "json", false, "print JSON")
	fs.BoolVar(&f.fast, "fast-blocks", false, "cold path only: make blocks back to back (skip_timeout_commit) so a tx confirms faster")
	fs.BoolVar(&f.warm, "warm", false, "use a node pre-started by the warm pool instead of starting one (see docs/fast-preview.md)")
	fs.IntVar(&f.warmSize, "warm-size", 1, "warm pool slots; each ready slot costs a node (~2GB peak)")
	fs.DurationVar(&f.warmWait, "warm-wait", 5*time.Minute, "how long -warm may wait for a node to become ready")
	fs.BoolVar(&f.warmRefill, "warm-refill", true, "queue a background refill after a warm preview so the next one is warm too")
	fs.BoolVar(&f.warmFallback, "warm-fallback", true, "run cold if the warm pool cannot provide a node")
	var setup, setupProps multi
	fs.Var(&setup, "deploy", "dir=pkgpath to deploy before creating the proposal (repeatable)")
	fs.Var(&setupProps, "setup-proposal", "MsgRun body to create+vote+execute before the target proposal (repeatable)")
	fs.Parse(args)
	f.setup, f.setupProps = setup, setupProps

	p, err := planPreview(f)
	if err != nil {
		return err
	}
	logf := func(format string, a ...any) { fmt.Fprintf(os.Stderr, format+"\n", a...) }
	abs, _ := filepath.Abs(f.root)

	// Ctrl-C/SIGTERM cancels the run, and the run stops the node it started
	// (S12): the deferred cleanup runs on a caught signal, not a process kill.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var lease warmLease
	if p.warm {
		t0 := time.Now()
		lease, err = takeWarm(ctx, func() (warmPool, error) {
			pool, err := warm.NewDefault(abs, f.warmSize, true, logf)
			if err != nil {
				return nil, err
			}
			return poolAdapter{pool}, nil
		}, f.warmWait, f.warmFallback, logf)
		if err != nil {
			return err
		}
		if lease != nil {
			logf("warm: slot %s ready in %.2fs", lease.Remote(), time.Since(t0).Seconds())
			defer lease.Release(f.warmRefill)
			p.useLease(lease)
		}
	}

	var n *report.Note
	var tm preview.Timings
	switch p.mode {
	case modeProposal:
		r := &preview.Runner{
			Node:           fork.Default(abs),
			Warm:           lease,
			Keys:           p.keys,
			Voters:         []string{"fs1", "fs2", "fs3"},
			Rules:          report.DefaultRules(1_000_000_000),
			Log:            logf,
			Setup:          p.setup,
			SetupProposals: p.setupProps,
		}
		if lease == nil && p.fast {
			r.NodeConfig = &fork.NodeConfig{FastBlocks: true}
		}
		n, tm, err = r.ProposalCtx(ctx, p.title, f.proposal)
	default:
		r := &preview.TxRunner{
			Node:   fork.Default(abs),
			Warm:   lease,
			Keys:   p.keys,
			Signer: f.signer,
			Rules:  report.DefaultRules(1_000_000_000),
			Log:    logf,
		}
		if lease == nil && p.fast {
			r.NodeConfig = &fork.NodeConfig{FastBlocks: true}
		}
		n, tm, err = r.TxCtx(ctx, p.title, p.raw)
	}
	if err != nil {
		return err
	}
	if p.mode == modeProposal {
		fmt.Fprintln(os.Stderr, "timings:", tm)
	} else {
		fmt.Fprintln(os.Stderr, "timings:", tm.TxString())
	}
	if f.asJSON {
		// A note from a preview knows which base it ran on. The digest is
		// cached next to the base, so a warm run does not re-read the db.
		forkDigest := ""
		if d, err := fork.StateDigest(filepath.Join(abs, ".cache/fork/base")); err != nil {
			logf("fork digest unavailable (%v); pass -fork-digest to `foresight publish`", err)
		} else {
			forkDigest = d
		}
		return json.NewEncoder(os.Stdout).Encode(noteOutput{Note: n, Digest: n.Digest(), ForkDigest: forkDigest})
	}
	fmt.Print(n.Markdown())
	fmt.Printf("\n_Report digest: `%s`_\n", n.Digest())
	return nil
}

// poolAdapter exposes *warm.Pool through the small warmPool interface.
type poolAdapter struct{ p *warm.Pool }

func (a poolAdapter) Acquire(ctx context.Context) (warmLease, error) {
	l, err := a.p.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	return l, nil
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

// watchOnceContext is the context for a single watch pass: SIGINT/SIGTERM
// cancels it (so the run's deferred node cleanup runs), with the hour as a
// backstop. stop must be called; it cancels and unregisters the signal.
func watchOnceContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	return ctx, func() {
		cancel()
		stop()
	}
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
	backfill := fs.Int("backfill", 0, "first run only: also preview the newest N proposals; closed ones are otherwise seeded as seen, open ones always previewed (0 previews no extra closed ones)")
	shadowPath := fs.String("shadow", "", "append shadow scores for executed proposals to this scoreboard JSONL (empty disables)")
	fs.Parse(args)
	if *backfill < 0 {
		return fmt.Errorf("watch: -backfill must be >= 0")
	}

	if *statePath == "" {
		*statePath = filepath.Join(*out, "state.json")
	}
	st, err := watch.LoadState(*statePath)
	if err != nil {
		return err
	}
	client := rpc.New(*rpcURL)
	ix := watch.NewIndexer(*indexerURL)
	o := &watch.Options{
		Renderer:  client,
		State:     st,
		StatePath: *statePath,
		OutDir:    *out,
		Dry:       *dry,
		MaxPages:  *pages,
		Backfill:  *backfill,
		Log:       watchLogf,
		MainnetHeight: func() (int64, error) {
			h, _, err := client.Height()
			return h, err
		},
		Finder: &watch.Finder{
			Indexer:   ix,
			Chain:     client,
			MaxBlocks: *maxBlocks,
			Log:       watchLogf,
		},
	}
	if *shadowPath != "" {
		o.Score = func(ctx context.Context) error {
			_, err := shadow.ScoreNotes(ctx, shadow.ScoreOptions{
				Client:     client,
				Executions: &shadow.ExecutionFinder{Indexer: ix, Client: client, Log: watchLogf},
				OutDir:     *out,
				Scoreboard: *shadowPath,
				Log:        watchLogf,
			})
			return err
		}
	}
	if !*dry {
		abs, _ := filepath.Abs(*root)
		o.Previewer = watch.RunnerPreviewer{Root: abs, Log: watchLogf}
	}

	if *once {
		// A single pass is still long (one cold preview per proposal): Ctrl-C
		// must cancel it so the deferred node cleanup runs. Without a signal
		// context Go exits on the default handler and leaves the 2 GB node
		// running until the next Reset.
		ctx, stop := watchOnceContext(time.Hour)
		defer stop()
		sum, err := watch.RunOnce(ctx, o)
		watchLogf("checked %d: %d seeded, %d new, %d extracted, %d previewed, %d failed, %d skipped",
			sum.Seen, sum.Seeded, sum.New, sum.Extracted, sum.Previewed, sum.Failed, sum.Skipped)
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return watch.Run(ctx, o, *interval)
}
