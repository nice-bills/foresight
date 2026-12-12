package preview

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nice-bills/foresight/internal/fork"
	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/touch"
)

// ForkNode is the part of fork.Node an ordinary-transaction preview drives:
// a throw-away chain copy, and the RPC address it answers on.
type ForkNode = Node

// ForkSigner is the local keybase. The key stands in for the transaction's
// original sender: on a chain copy there is no way to hold that person's key.
type ForkSigner interface {
	Address(name string) (string, error)
	SignAndBroadcast(name, txFile string, accountNumber, sequence uint64) (fork.TxResult, error)
}

// TxRunner previews an arbitrary transaction (not only a GovDAO proposal) on a
// fresh fork copy and writes the same fiscal note a proposal gets.
type TxRunner struct {
	Node   ForkNode
	Warm   WarmNode // optional pre-started node; replaces Reset+Start
	Keys   ForkSigner
	Signer string // local key name; "fsuser" in the CLI
	Rules  []report.Rule
	Log    func(format string, a ...any)
	// Settle is the wait between broadcast and the "after" snapshot, for
	// end-of-block work that a read at the next height must see. Default 2.5s.
	Settle time.Duration
	// LockWait is how long a cold run waits for the shared cold-node lock.
	// Zero means ColdLockWait.
	LockWait time.Duration
	// NodeConfig is applied to the fresh copy after Reset (cold path only).
	NodeConfig *fork.NodeConfig
}

const (
	// DefaultGasWanted and DefaultGasFee are the ceiling used when a
	// transaction carries no fee and for -msg-call. 20M gas covers an
	// ordinary realm call (the real examples need 1-9M); the fee is the
	// chain's block gas price, 1 ugnot per 1000 gas, so CheckTx accepts it.
	DefaultGasWanted = 20_000_000
	DefaultGasFee    = "20000ugnot"

	// DefaultSigner is an ordinary local test account: not a GovDAO member and
	// not a run submitter on the fork, so a membership- or permission-gated step
	// fails here the way it would for a stranger, not the way it would for fs1
	// (a swapped-in T1 member with 1M GNOT). See docs/tx-preview.md.
	DefaultSigner = "fsuser"
)

// TxSpec is one transaction prepared to run on the fork: the original sender
// is recorded, then replaced by signer, and the signatures are dropped because
// the preview signs again with the local key.
type TxSpec struct {
	Raw     []byte      // the rewritten std.Tx, ready for gnokey sign
	Msgs    []touch.Msg // the messages, for the touch plan
	Senders []string    // original senders, in message order, deduplicated
}

// LoadTx parses an unsigned std.Tx JSON (or a tx-exports line that wraps one in
// {"tx":...}), rejects messages a preview cannot run, and rewrites every
// message's sender field to signer.
//
// MsgCall and MsgRun carry the sender in "caller", MsgSend in "from_address".
// Rewriting is the whole substitution: on the fork the local key is the
// account that pays, so the balances in the note are its balances.
func LoadTx(raw []byte, signer string) (*TxSpec, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty transaction")
	}
	if signer == "" {
		return nil, fmt.Errorf("no signer address")
	}
	var wrap struct {
		Tx json.RawMessage `json:"tx"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return nil, fmt.Errorf("parse transaction: %w", err)
	}
	body := raw
	if len(wrap.Tx) > 0 {
		body = wrap.Tx // a tx-exports line: keep the tx, drop the envelope
	}
	var tx map[string]any
	if err := json.Unmarshal(body, &tx); err != nil {
		return nil, fmt.Errorf("parse transaction: %w", err)
	}
	msgs, ok := tx["msg"].([]any)
	if !ok || len(msgs) == 0 {
		return nil, fmt.Errorf("transaction has no messages")
	}

	spec := &TxSpec{}
	seen := map[string]bool{}
	for i, item := range msgs {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("message %d: not a JSON object", i+1)
		}
		typ, _ := m["@type"].(string)
		var field string
		switch typ {
		case "/vm.m_call", "/vm.m_run":
			field = "caller"
		case "/bank.MsgSend":
			field = "from_address"
		default:
			return nil, fmt.Errorf("message %d: %s is not supported (MsgCall, MsgRun and MsgSend are)", i+1, typeName(typ))
		}
		from, _ := m[field].(string)
		if from != "" && !seen[from] {
			seen[from] = true
			spec.Senders = append(spec.Senders, from)
		}
		m[field] = signer
	}

	// The local key signs again; a signature copied from mainnet would be
	// invalid here and is not part of the preview.
	tx["signatures"] = nil
	prepareFee(tx)
	out, err := json.Marshal(tx)
	if err != nil {
		return nil, fmt.Errorf("encode transaction: %w", err)
	}
	spec.Raw = out
	if spec.Msgs, err = MsgsFromTx(out); err != nil {
		return nil, err
	}
	return spec, nil
}

func typeName(typ string) string {
	if typ == "" {
		return "a message without @type"
	}
	return typ
}

// prepareFee fills in a fee only when the transaction has none. A fee and gas
// limit that are present are kept exactly: the chain charges a block gas price
// (1 ugnot per 1000 gas when the fork's genesis was built, and every real fee in
// the examples confirms it), and CheckTx compares the fee against gas_wanted.
// Raising gas_wanted alone would be underpaid, raising the fee would overstate
// what the signer loses.
func prepareFee(tx map[string]any) {
	fee, ok := tx["fee"].(map[string]any)
	if !ok {
		fee = map[string]any{}
		tx["fee"] = fee
	}
	gasFee, _ := fee["gas_fee"].(string)
	if gasWanted(fee["gas_wanted"]) == 0 || gasFee == "" || gasFee == "0ugnot" {
		fee["gas_wanted"] = strconv.Itoa(DefaultGasWanted)
		fee["gas_fee"] = DefaultGasFee
	}
}

func gasWanted(v any) uint64 {
	switch x := v.(type) {
	case string:
		n, _ := strconv.ParseUint(x, 10, 64)
		return n
	case float64:
		return uint64(x)
	}
	return 0
}

// CallTx builds an unsigned std.Tx holding one MsgCall described as
// "pkgpath,func[,arg...]". Commas separate the fields, so an argument cannot
// contain one; such a transaction goes through -tx instead. gasWanted and
// gasFee of zero mean DefaultGasWanted and DefaultGasFee.
func CallTx(spec, send string, gasWanted int64, gasFee string) ([]byte, error) {
	parts := strings.Split(spec, ",")
	if len(parts) < 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return nil, fmt.Errorf("-msg-call wants pkgpath,func[,arg...], got %q", spec)
	}
	var args []string
	if len(parts) > 2 {
		args = parts[2:]
	}
	return CallTxArgs(strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), args, send, gasWanted, gasFee)
}

// CallTxArgs is CallTx with the arguments already split, so a caller that has
// them as separate strings (the MCP server) can pass an argument containing a
// comma without it being read as the next field.
func CallTxArgs(pkgPath, fn string, args []string, send string, gasWanted int64, gasFee string) ([]byte, error) {
	if strings.TrimSpace(pkgPath) == "" || strings.TrimSpace(fn) == "" {
		return nil, fmt.Errorf("a call wants a realm path and a function, got %q.%q", pkgPath, fn)
	}
	call := map[string]any{
		"@type":       "/vm.m_call",
		"caller":      "",
		"send":        send,
		"max_deposit": "",
		"pkg_path":    pkgPath,
		"func":        fn,
	}
	if len(args) > 0 {
		call["args"] = args
	}
	if gasWanted == 0 {
		gasWanted = DefaultGasWanted
	}
	if gasFee == "" {
		gasFee = DefaultGasFee
	}
	return json.Marshal(map[string]any{
		"msg": []any{call},
		"fee": map[string]any{
			"gas_wanted": strconv.FormatInt(gasWanted, 10),
			"gas_fee":    gasFee,
		},
		"signatures": nil,
		"memo":       "",
	})
}

// Tx previews raw and returns the note. It is TxCtx without cancellation.
func (r *TxRunner) Tx(title string, raw []byte) (*report.Note, Timings, error) {
	return r.TxCtx(context.Background(), title, raw)
}

// TxCtx is Tx with cancellation: SIGINT/SIGTERM cancels ctx and the node this
// run started is stopped instead of being left behind. It runs the same cold
// path a proposal preview does (shared lock, own-node check) and, optionally,
// a pre-started warm node.
func (r *TxRunner) TxCtx(ctx context.Context, title string, raw []byte) (*report.Note, Timings, error) {
	var tm Timings
	tm.start()
	lap := tm.lap

	if r.Signer == "" {
		return nil, tm, fmt.Errorf("no signer key")
	}
	signer, err := r.Keys.Address(r.Signer)
	if err != nil {
		return nil, tm, fmt.Errorf("signer %s: %w", r.Signer, err)
	}
	// Parse before resetting the fork: a bad file should not cost a node start.
	spec, err := LoadTx(raw, signer)
	if err != nil {
		return nil, tm, err
	}
	r.logf("preview: %d message(s) from %s, signed on the fork as %s (%s)",
		len(spec.Msgs), sendersText(spec.Senders), r.Signer, signer)

	var c *rpc.Client
	if r.Warm != nil {
		// The lease owner stops the node after we return.
		tm.Warm = true
		c = rpc.New(r.Warm.URL())
	} else {
		var cleanup func()
		c, cleanup, err = setupCold(ctx, r.Node, r.NodeConfig, r.LockWait, 90*time.Second, &tm)
		if err != nil {
			return nil, tm, err
		}
		defer cleanup()
	}
	if err := ctx.Err(); err != nil {
		return nil, tm, err
	}

	number, sequence, err := c.Account(signer)
	if err != nil {
		if strings.Contains(err.Error(), "is not on this chain") {
			// The key exists in the keybase but the base's genesis predates
			// it. Say what to do instead of failing with a bare account error.
			return nil, tm, fmt.Errorf("the stand-in key %s (%s) has no account on this fork: fund it in genesis "+
				"(scripts/standin_key.sh, then scripts/fork.sh --refresh; see docs/tx-preview.md)", r.Signer, signer)
		}
		return nil, tm, fmt.Errorf("account %s on the fork: %w", signer, err)
	}
	file, cleanupTx, err := tempTx(spec.Raw)
	if err != nil {
		return nil, tm, err
	}
	defer cleanupTx()

	plan := touch.For(spec.Msgs)
	// The same governance scope a proposal preview watches. A plain realm call
	// pays one extra query; an ExecuteProposal needs it, because the validator
	// set and the member store are not renders of the call target.
	pages := txPages(plan.Pages, spec.Msgs)
	before, err := Snapshot(c, pages, plan.Addrs)
	if err != nil {
		return nil, tm, fmt.Errorf("before: %w", err)
	}
	RecordPackages(&before, c, plan.Pkgs)
	res, err := r.Keys.SignAndBroadcast(r.Signer, file, number, sequence)
	if err != nil {
		return nil, tm, err
	}
	r.logf("broadcast as %s: ok=%v gas=%d", r.Signer, res.OK, res.GasUsed)
	lap(&tm.Setup)
	// The validator set is updated at the end of the block: a snapshot taken in
	// the transaction's own block would miss it.
	waitCommitted(c, res.Height, r.Settle)
	if r.Warm == nil {
		if err := checkStillOwned(r.Node, before.Height); err != nil {
			return nil, tm, err
		}
	}
	after, err := Snapshot(c, pages, plan.Addrs)
	if err != nil {
		return nil, tm, fmt.Errorf("after: %w", err)
	}
	RecordPackages(&after, c, plan.Pkgs)
	lap(&tm.Run)

	out := report.Outcome{
		Success: res.OK, Error: res.Error, GasUsed: res.GasUsed,
		Touched: touched(res.Events, plan.Realms),
	}
	for _, e := range res.Events {
		out.Events = append(out.Events, report.Event{Type: e.Type, PkgPath: e.PkgPath, Attrs: attrsOf(e)})
	}
	// A call that executes a proposal can "succeed" while GovDAO does nothing
	// (ExecuteProposal returns false). Correct the outcome BEFORE the rules run,
	// so the fails flag and the digest describe the outcome the note prints.
	for _, id := range executeProposalIDs(spec.Msgs) {
		if !out.Success {
			break
		}
		key := "gno.land/r/gov/dao:" + id
		if proposalStatusOutcome(&out, key, after.Pages[key]) == "REPLACED" {
			out.Events = append(out.Events, report.Event{Type: report.ImplReplacedEvent})
		}
	}
	n := report.Build(title, before, after, out, r.Rules)

	// The key is a stand-in, not the reader's account: say what it is.
	n.Labels = map[string]string{signer: "stand-in key " + r.Signer}
	n.StandIn = true
	n.StandInBalance = before.Balances[signer]["ugnot"]
	lap(&tm.Total)
	return n, tm, nil
}

// txPages is the snapshot scope for an ordinary transaction: the touch plan
// plus the two governance pages that are not realm renders (the consensus
// validator set, the member store's public page) and the page of any proposal
// the transaction executes.
func txPages(plan []string, msgs []touch.Msg) []string {
	pages := append(append([]string{}, plan...), ValidatorsKey, memberStorePg)
	for _, id := range executeProposalIDs(msgs) {
		pages = append(pages, "gno.land/r/gov/dao:"+id)
	}
	return dedup(pages)
}

// executeProposalIDs returns the proposal ids a MsgCall executes.
func executeProposalIDs(msgs []touch.Msg) []string {
	var out []string
	for _, m := range msgs {
		if m.PkgPath == daoPkgPath && m.Func == "ExecuteProposal" && len(m.Args) > 0 && m.Args[0] != "" {
			out = append(out, m.Args[0])
		}
	}
	return out
}

func (r *TxRunner) logf(f string, a ...any) {
	if r.Log != nil {
		r.Log(f, a...)
	}
}

// sendersText names the original senders, or says there were none because a
// convenience call built the transaction.
func sendersText(s []string) string {
	if len(s) == 0 {
		return "a call you typed"
	}
	return strings.Join(s, ", ")
}

// tempTx writes the transaction to a short-lived file with a short name, the
// shape gnokey expects from -tx-path.
func tempTx(raw []byte) (string, func(), error) {
	dir, err := os.MkdirTemp("", "foresight-tx-")
	if err != nil {
		return "", nil, err
	}
	f := filepath.Join(dir, "tx.json")
	if err := os.WriteFile(f, raw, 0o644); err != nil {
		os.RemoveAll(dir)
		return "", nil, err
	}
	return f, func() { os.RemoveAll(dir) }, nil
}
