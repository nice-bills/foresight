// Package predict builds Foresight's side of the backtest: for every
// transaction in a corpus it produces a prediction (pass or fail, with the
// error) by simulating the real, already-signed transaction against a running
// fork node. The predictions are written as JSONL in the shape
// internal/backtest reads, so `foresight backtest -truth ... -pred ...` scores
// them without any conversion.
//
// Nothing here starts, stops or writes to a node: simulation is a read-only
// ABCI query, so the predictor can share a fork someone else is running.
package predict

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nice-bills/foresight/internal/backtest"
)

// Entry is one line of data/corpus/failed.jsonl or data/corpus/govdao.jsonl.
// failed.jsonl carries hash/height/index and the indexer's decoded messages;
// govdao.jsonl carries tx_hash and the export file/line the body sits at.
type Entry struct {
	Hash     string         `json:"hash"`
	TxHash   string         `json:"tx_hash"`
	Height   int64          `json:"height"`
	Index    int            `json:"index"`
	File     string         `json:"file"`
	Line     int            `json:"line"`
	MsgType  string         `json:"msg_type"`
	Messages []EntryMessage `json:"messages"`
}

// EntryMessage is the part of a corpus message the predictor needs.
type EntryMessage struct {
	Type    string `json:"type"`
	TypeURL string `json:"type_url"`
}

// ID is the transaction hash as the corpus records it (base64 for both
// corpora), which is also the key backtest compares on.
func (e Entry) ID() string {
	if e.Hash != "" {
		return e.Hash
	}
	return e.TxHash
}

// Types lists the message types of the transaction. failed.jsonl has decoded
// messages; govdao.jsonl has a single msg_type. Either may be empty.
func (e Entry) Types() []string {
	out := make([]string, 0, len(e.Messages))
	for _, m := range e.Messages {
		if m.Type != "" {
			out = append(out, m.Type)
		} else if m.TypeURL != "" {
			out = append(out, m.TypeURL)
		}
	}
	if len(out) == 0 && e.MsgType != "" {
		out = append(out, e.MsgType)
	}
	return out
}

// Load reads a corpus JSONL file. Blank lines are ignored. Heights may be null
// (govdao.jsonl without enrichment) but such entries are skipped later.
func Load(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, n, err)
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

// Result is one prediction. The first five fields are the format
// internal/backtest reads; the rest are provenance for the report.
type Result struct {
	Hash       string `json:"hash"`
	Height     int64  `json:"height"`
	Success    bool   `json:"success"`
	Error      string `json:"error"`
	GasUsed    int64  `json:"gas_used"`
	GasWanted  int64  `json:"gas_wanted,omitempty"`
	Class      string `json:"class,omitempty"`
	ForkHeight int64  `json:"fork_height,omitempty"`
	TxIndex    int    `json:"tx_index,omitempty"`
}

// Skip records a transaction the predictor refused to judge. A skip is never a
// prediction: it is left out of the output file so backtest counts it as
// missing instead of a lucky hit.
type Skip struct {
	Hash     string   `json:"hash"`
	Height   int64    `json:"height"`
	Reason   string   `json:"reason"`
	Detail   string   `json:"detail,omitempty"`
	MsgTypes []string `json:"msg_types,omitempty"`
}

// Reasons a transaction can be skipped. These are stable strings because the
// backtest report groups on them.
const (
	ReasonNoHash      = "no-hash"       // corpus line has no tx hash
	ReasonNoHeight    = "no-height"     // corpus line has no height
	ReasonNotFound    = "tx-not-found"  // body missing from the export
	ReasonCode        = "code-bearing"  // MsgRun/MsgAddPackage: simulate verifies the signature
	ReasonSession     = "session"       // session creation/use depends on state the fork already replayed
	ReasonSignature   = "signature"     // simulation rejected the historical signature
	ReasonPreExec     = "pre-execution" // rejected before the message ran (fee, account, sequence)
	ReasonTimeout     = "timeout"       // per-transaction deadline
	ReasonBadBody     = "bad-body"      // gnokey could not decode the export body
	ReasonNoResult    = "no-result"     // gnokey produced no verdict: harness error, aborts the run
	ReasonUnreachable = "unreachable"   // node refused the query: harness error, aborts the run
)

// LoadSkips reads a skip log written by Sink. Missing files are an error so a
// typo cannot silently turn into "everything was predicted".
func LoadSkips(path string) ([]Skip, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Skip
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var s Skip
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, n, err)
		}
		out = append(out, s)
	}
	return out, sc.Err()
}

// ---------------------------------------------------------------------------
// Locating the signed transaction body
// ---------------------------------------------------------------------------

// Locator resolves a corpus entry to the signed std.Tx JSON. The node needs
// the signed body, and the only source that carries one (signature, fee, gas
// wanted included) is the tx-exports JSONL: the indexer omits the signature,
// and the RPC /tx route returns Amino binary, which this module has no decoder
// for (it deliberately keeps gno out of its dependency graph).
//
// failed.jsonl has no file/line, so entries are placed with
// data/heights.jsonl, which is one row per export line in export order. The
// k-th transaction at a height is export line k of that height, matching the
// indexer's per-block index.
type Locator struct {
	root  string
	byKey map[txKey][]byte
}

type txKey struct {
	height int64
	index  int
}

var backupName = regexp.MustCompile(`^backup_(\d+)-(\d+)\.jsonl$`)

// NewLocator builds a locator over the tx-exports root (the directory that
// holds mainnet.gno.land/). need is the set of heights that must be resolved
// through heightsPath; entries with file/line do not need it. When need is
// empty heightsPath may be empty.
func NewLocator(root, heightsPath string, need map[int64]bool) (*Locator, error) {
	l := &Locator{root: root, byKey: map[txKey][]byte{}}
	if len(need) == 0 {
		return l, nil
	}
	if heightsPath == "" {
		return nil, fmt.Errorf("corpus entries have no file/line, so -heights is required")
	}
	heights, err := readHeights(heightsPath)
	if err != nil {
		return nil, err
	}

	dir := root
	if st, err := os.Stat(filepath.Join(root, "mainnet.gno.land")); err == nil && st.IsDir() {
		dir = filepath.Join(root, "mainnet.gno.land")
	}
	files, err := filepath.Glob(filepath.Join(dir, "backup_*.jsonl"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no backup_*.jsonl under %s", dir)
	}
	sort.Strings(files)

	seen := map[int64]int{}
	i := 0 // global export line, aligned with heights
	for _, path := range files {
		m := backupName.FindStringSubmatch(filepath.Base(path))
		if m == nil {
			continue
		}
		from, _ := strconv.ParseInt(m[1], 10, 64)
		to, _ := strconv.ParseInt(m[2], 10, 64)
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 64<<20)
		for n := 1; sc.Scan(); n++ {
			if i >= len(heights) {
				f.Close()
				return nil, fmt.Errorf("%s has more transactions than %s rows; rerun scripts/fetch_heights.py", path, heightsPath)
			}
			h := heights[i]
			i++
			if h < from || h > to {
				f.Close()
				return nil, fmt.Errorf("%s line %d maps to height %d, outside the file's %d-%d range; heights.jsonl is out of sync with the export", path, n, h, from, to)
			}
			if need[h] {
				k := txKey{h, seen[h]}
				seen[h]++
				line := strings.TrimSpace(sc.Text())
				if line == "" {
					f.Close()
					return nil, fmt.Errorf("%s line %d is empty", path, n)
				}
				l.byKey[k] = append([]byte(nil), line...)
			}
		}
		err = sc.Err()
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	for h := range need {
		if seen[h] == 0 {
			return nil, fmt.Errorf("no transaction at height %d in %s", h, dir)
		}
	}
	return l, nil
}

func readHeights(path string) ([]int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []int64
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		// Each row is [block_height, ok, gas_used, gas_wanted].
		var row []json.RawMessage
		if err := json.Unmarshal([]byte(line), &row); err != nil || len(row) == 0 {
			return nil, fmt.Errorf("%s line %d: expected a JSON array", path, n)
		}
		var h int64
		if err := json.Unmarshal(row[0], &h); err != nil {
			return nil, fmt.Errorf("%s line %d: height: %w", path, n, err)
		}
		out = append(out, h)
	}
	return out, sc.Err()
}

// Tx returns the std.Tx JSON for one entry.
func (l *Locator) Tx(e Entry) ([]byte, error) {
	if e.File != "" {
		return readLine(filepath.Join(l.root, e.File), e.Line)
	}
	if e.Height <= 0 {
		return nil, fmt.Errorf("entry has no height and no file/line")
	}
	b, ok := l.byKey[txKey{e.Height, e.Index}]
	if !ok {
		return nil, fmt.Errorf("no transaction at height %d index %d", e.Height, e.Index)
	}
	return b, nil
}

func readLine(path string, line int) ([]byte, error) {
	if line < 1 {
		return nil, fmt.Errorf("%s: bad line number %d", path, line)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for n := 1; sc.Scan(); n++ {
		if n == line {
			return append([]byte(nil), sc.Bytes()...), nil
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("%s has no line %d", path, line)
}

// TxBody returns the std.Tx object of an export line, ready to write to a file
// for gnokey. The export line is {"tx": {...}, "metadata": {...}}.
func TxBody(exportLine []byte) ([]byte, []string, error) {
	var doc struct {
		Tx struct {
			Msg []struct {
				Type string `json:"@type"`
			} `json:"msg"`
		} `json:"tx"`
	}
	if err := json.Unmarshal(exportLine, &doc); err != nil {
		return nil, nil, fmt.Errorf("export line is not JSON: %w", err)
	}
	if len(doc.Tx.Msg) == 0 {
		return nil, nil, fmt.Errorf("export line has no tx.msg")
	}
	var types []string
	for _, m := range doc.Tx.Msg {
		types = append(types, m.Type)
	}
	// Slice the original bytes so unknown message fields survive byte-for-byte.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(exportLine, &raw); err != nil {
		return nil, nil, err
	}
	tx, ok := raw["tx"]
	if !ok {
		return nil, nil, fmt.Errorf("export line has no tx field")
	}
	return tx, types, nil
}

// ---------------------------------------------------------------------------
// Preflight
// ---------------------------------------------------------------------------

func kindOf(t string) string {
	s := strings.ToLower(strings.TrimSpace(t))
	switch {
	case strings.Contains(s, "m_run") || strings.HasSuffix(s, "msgrun"):
		return "run"
	case strings.Contains(s, "m_addpkg") || strings.Contains(s, "addpackage") || strings.HasSuffix(s, "msgaddpackage"):
		return "addpkg"
	case strings.Contains(s, "m_enable_pkg") || strings.Contains(s, "enablepackage") || strings.HasSuffix(s, "msgenablepackage"):
		return "enable"
	case strings.Contains(s, "m_create_session") || strings.Contains(s, "createsession"):
		return "session"
	}
	return ""
}

// preflightSkip reports a reason not to simulate at all. Code-bearing messages
// make the node verify the signature even in simulate mode (the message is
// authorized from the caller it carries), and a historical signature is over
// the account's sequence at that height, which the fork no longer has. Session
// transactions are skipped because the fork has already replayed the session
// creation, so running it again hits "session key already exists" regardless
// of what the original transaction did.
func preflightSkip(types []string) string {
	for _, t := range types {
		switch kindOf(t) {
		case "run", "addpkg", "enable":
			return ReasonCode
		case "session":
			return ReasonSession
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// Sink: resumable JSONL output
// ---------------------------------------------------------------------------

// Sink appends predictions and skips, and knows which hashes are already
// decided so an interrupted run resumes where it stopped.
type Sink struct {
	mu      sync.Mutex
	out     *os.File
	skip    *os.File
	done    map[string]bool
	skipped map[string]bool
}

// OpenSink opens (creating if needed) the prediction and skip files. Without
// restart it reads what is already there. A truncated final line, as left by a
// kill, is cut off so the next append starts on a line boundary.
func OpenSink(outPath, skipPath string, restart bool) (*Sink, error) {
	for _, p := range []string{outPath, skipPath} {
		if p == "" {
			continue
		}
		if dir := filepath.Dir(p); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
		}
	}
	if restart {
		for _, p := range []string{outPath, skipPath} {
			if p == "" {
				continue
			}
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
		}
	}
	out, done, err := openJSONL[Result](outPath, true)
	if err != nil {
		return nil, err
	}
	skipped := map[string]bool{}
	var skip *os.File
	if skipPath != "" {
		var sk []Skip
		skip, sk, err = openJSONL[Skip](skipPath, true)
		if err != nil {
			out.Close()
			return nil, err
		}
		for _, s := range sk {
			skipped[s.Hash] = true
		}
	}
	dmap := map[string]bool{}
	for _, r := range done {
		dmap[r.Hash] = true
	}
	return &Sink{out: out, skip: skip, done: dmap, skipped: skipped}, nil
}

// openJSONL opens path for append and returns the records already in it. The
// generic read is small; corpora are a few hundred lines.
func openJSONL[T any](path string, truncatePartial bool) (*os.File, []T, error) {
	var none []T
	if path == "" {
		return nil, none, nil
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, none, err
	}
	data, err := ioReadAll(f)
	if err != nil {
		f.Close()
		return nil, none, err
	}
	var out []T
	off := 0
	for off < len(data) {
		end := bytes.IndexByte(data[off:], '\n')
		last := false
		if end < 0 {
			end = len(data) - off
			last = true
		}
		line := bytes.TrimSpace(data[off : off+end])
		if len(line) > 0 {
			var v T
			if err := json.Unmarshal(line, &v); err != nil {
				if last && truncatePartial {
					// Partial write from a killed process: drop it.
					if err := f.Truncate(int64(off)); err != nil {
						f.Close()
						return nil, none, err
					}
					if _, err := f.Seek(int64(off), 0); err != nil {
						f.Close()
						return nil, none, err
					}
					return f, out, nil
				}
				f.Close()
				return nil, none, fmt.Errorf("%s: %w", path, err)
			}
			out = append(out, v)
		}
		if last {
			break
		}
		off += end + 1
	}
	if _, err := f.Seek(0, 2); err != nil {
		f.Close()
		return nil, none, err
	}
	return f, out, nil
}

func ioReadAll(f *os.File) ([]byte, error) {
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(f); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Decided reports whether a hash already has a prediction or a skip.
func (s *Sink) Decided(hash string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.done[hash] || s.skipped[hash]
}

// WriteResult appends one prediction.
func (s *Sink) WriteResult(r Result) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err := s.out.Write(append(b, '\n')); err != nil {
		return err
	}
	s.done[r.Hash] = true
	return nil
}

// WriteSkip appends one skip.
func (s *Sink) WriteSkip(sk Skip) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.skip == nil {
		return nil
	}
	b, err := json.Marshal(sk)
	if err != nil {
		return err
	}
	if _, err := s.skip.Write(append(b, '\n')); err != nil {
		return err
	}
	s.skipped[sk.Hash] = true
	return nil
}

// Close closes both files.
func (s *Sink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var first error
	if s.out != nil {
		first = s.out.Close()
	}
	if s.skip != nil {
		if err := s.skip.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// ---------------------------------------------------------------------------
// Runner
// ---------------------------------------------------------------------------

// Runner simulates pending entries and writes one prediction or skip each.
type Runner struct {
	Loc         *Locator
	Sim         Simulator
	Sink        *Sink
	Timeout     time.Duration
	Concurrency int
	Limit       int
	ForkHeight  int64
	Log         func(format string, args ...any)
}

// Summary is what one run did.
type Summary struct {
	Total     int
	Predicted int
	Skipped   int
	ByReason  map[string]int
	Elapsed   time.Duration
}

func (s Summary) String() string {
	keys := make([]string, 0, len(s.ByReason))
	for k := range s.ByReason {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if s.ByReason[keys[i]] != s.ByReason[keys[j]] {
			return s.ByReason[keys[i]] > s.ByReason[keys[j]]
		}
		return keys[i] < keys[j]
	})
	var b strings.Builder
	fmt.Fprintf(&b, "predicted %d/%d, skipped %d in %s", s.Predicted, s.Total, s.Skipped, s.Elapsed.Round(time.Millisecond))
	if len(keys) > 0 {
		b.WriteString("\nskips:")
		for _, k := range keys {
			fmt.Fprintf(&b, " %s=%d", k, s.ByReason[k])
		}
	}
	return b.String()
}

type outcome struct {
	res  *Result
	skip *Skip
	err  error
}

// Run predicts every pending entry. It stops at the first harness error (a
// missing gnokey, an unreachable node) because continuing would burn the whole
// corpus on the same failure.
func (r *Runner) Run(ctx context.Context, entries []Entry) (Summary, error) {
	start := time.Now()
	sum := Summary{ByReason: map[string]int{}}
	if r.Timeout <= 0 {
		r.Timeout = 45 * time.Second
	}
	if r.Concurrency < 1 {
		r.Concurrency = 1
	}
	var pending []Entry
	for _, e := range entries {
		h := e.ID()
		if h != "" && r.Sink != nil && r.Sink.Decided(h) {
			continue
		}
		if h == "" {
			// No hash means no way to match a prediction later; record it.
			if r.Sink != nil {
				if err := r.Sink.WriteSkip(Skip{Height: e.Height, Reason: ReasonNoHash, Detail: "corpus line has no hash/tx_hash"}); err != nil {
					return sum, err
				}
			}
			sum.Skipped++
			sum.ByReason[ReasonNoHash]++
			continue
		}
		if e.Height <= 0 && e.File == "" {
			if r.Sink != nil {
				if err := r.Sink.WriteSkip(Skip{Hash: h, Reason: ReasonNoHeight}); err != nil {
					return sum, err
				}
			}
			sum.Skipped++
			sum.ByReason[ReasonNoHeight]++
			continue
		}
		pending = append(pending, e)
	}
	if r.Limit > 0 && len(pending) > r.Limit {
		pending = pending[:r.Limit]
	}
	total := sum.Predicted + sum.Skipped + len(pending)
	n := 0

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan Entry)
	outs := make(chan outcome)
	var wg sync.WaitGroup
	for i := 0; i < r.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for e := range jobs {
				outs <- r.one(runCtx, e)
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, e := range pending {
			select {
			case jobs <- e:
			case <-runCtx.Done():
				return
			}
		}
	}()
	go func() {
		wg.Wait()
		close(outs)
	}()

	var firstErr error
	for o := range outs {
		n++
		switch {
		case o.err != nil:
			if firstErr == nil {
				firstErr = o.err
				cancel()
			}
		case o.res != nil:
			if err := r.Sink.WriteResult(*o.res); err != nil {
				if firstErr == nil {
					firstErr = err
					cancel()
				}
				continue
			}
			sum.Predicted++
			if r.Log != nil {
				status := "pass"
				if !o.res.Success {
					status = "fail " + o.res.Class
				}
				r.Log("[%d/%d] %s %s (gas %d)", n, total, shortHash(o.res.Hash), status, o.res.GasUsed)
			}
		case o.skip != nil:
			if err := r.Sink.WriteSkip(*o.skip); err != nil {
				if firstErr == nil {
					firstErr = err
					cancel()
				}
				continue
			}
			sum.Skipped++
			sum.ByReason[o.skip.Reason]++
			if r.Log != nil {
				r.Log("[%d/%d] %s skipped: %s", n, total, shortHash(o.skip.Hash), o.skip.Reason)
			}
		}
	}
	sum.Total = total
	sum.Elapsed = time.Since(start)
	return sum, firstErr
}

func (r *Runner) one(ctx context.Context, e Entry) outcome {
	h := e.ID()
	line, err := r.Loc.Tx(e)
	if err != nil {
		return outcome{skip: &Skip{Hash: h, Height: e.Height, Reason: ReasonNotFound, Detail: err.Error()}}
	}
	body, types, err := TxBody(line)
	if err != nil {
		return outcome{skip: &Skip{Hash: h, Height: e.Height, Reason: ReasonNotFound, Detail: err.Error()}}
	}
	allTypes := types
	if len(allTypes) == 0 {
		allTypes = e.Types()
	}
	if reason := preflightSkip(allTypes); reason != "" {
		return outcome{skip: &Skip{Hash: h, Height: e.Height, Reason: reason, MsgTypes: allTypes}}
	}

	tctx, cancel := context.WithTimeout(ctx, r.Timeout)
	v, err := r.Sim.Simulate(tctx, body)
	timedOut := tctx.Err() == context.DeadlineExceeded
	cancel()
	if err != nil {
		return outcome{err: fmt.Errorf("%s: %w", shortHash(h), err)}
	}
	if timedOut {
		return outcome{skip: &Skip{Hash: h, Height: e.Height, Reason: ReasonTimeout, Detail: v.Detail, MsgTypes: allTypes}}
	}
	if v.Skip == ReasonUnreachable || v.Skip == ReasonNoResult {
		// The harness, not the transaction. Do not write a skip: the hash must
		// stay pending so a resume after the node is back retries it.
		return outcome{err: fmt.Errorf("simulate %s: %s: %s", shortHash(h), v.Skip, v.Detail)}
	}
	if v.Skip != "" {
		return outcome{skip: &Skip{Hash: h, Height: e.Height, Reason: v.Skip, Detail: v.Detail, MsgTypes: allTypes}}
	}
	// Every transaction in the failed corpus executed on mainnet (gas_used >
	// 0). A simulation that used no gas never reached the message: the fork
	// rejected it in the ante handler, usually for a balance, account or
	// sequence that has moved since the transaction's height. That is a
	// harness limit, not a prediction.
	if !v.OK && v.GasUsed == 0 {
		return outcome{skip: &Skip{Hash: h, Height: e.Height, Reason: ReasonPreExec, Detail: v.Error, MsgTypes: allTypes}}
	}
	res := &Result{
		Hash:       h,
		Height:     e.Height,
		Success:    v.OK,
		Error:      v.Error,
		GasUsed:    v.GasUsed,
		GasWanted:  v.GasWanted,
		Class:      backtest.Class(v.Error),
		ForkHeight: r.ForkHeight,
		TxIndex:    e.Index,
	}
	return outcome{res: res}
}

func shortHash(h string) string {
	if len(h) > 10 {
		return h[:10]
	}
	return h
}
