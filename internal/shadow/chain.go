package shadow

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/nice-bills/foresight/internal/preview"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/watch"
)

// RPCChain is mainnet as a Chain: historical page renders, balances, package
// existence and a history probe. It is read-only; it never signs a transaction.
type RPCChain struct {
	C       *rpc.Client
	history map[int64]bool
	head    int64
	headErr error
	headSet bool
}

// NewRPCChain returns a Chain reading mainnet through c.
func NewRPCChain(c *rpc.Client) *RPCChain {
	return &RPCChain{C: c, history: map[int64]bool{}}
}

// PageAt implements Chain.
func (r *RPCChain) PageAt(key string, height int64) (string, bool, error) {
	if r == nil || r.C == nil {
		return "", false, fmt.Errorf("no mainnet RPC client")
	}
	return preview.PageAt(r.C, key, height)
}

// BalancesAt implements Chain.
func (r *RPCChain) BalancesAt(addr string, height int64) (map[string]int64, error) {
	return r.C.BalancesAt(addr, height)
}

// HasHistory implements Chain by asking for a parameter that has existed since
// the chain launched. A node that pruned the height returns empty data for it
// (no error), so a valid JSON value is the only proof the state is really
// there.
func (r *RPCChain) HasHistory(height int64) (bool, error) {
	if height <= 0 {
		return false, nil
	}
	if ok, seen := r.history[height]; seen {
		return ok, nil
	}
	for _, key := range []string{"node:p:halt_height", "vm:p:run_submitters", "auth:p:fee_collector"} {
		raw, err := r.C.ParamAt(key, height)
		if err != nil {
			continue
		}
		s := strings.TrimSpace(raw)
		if s != "" && s != "null" && json.Valid([]byte(s)) {
			r.history[height] = true
			return true, nil
		}
	}
	r.history[height] = false
	return false, nil
}

// Head reports the node's latest height (cached). The scorer clamps a
// validator-change comparison to it.
func (r *RPCChain) Head() (int64, error) {
	if !r.headSet {
		r.head, _, r.headErr = r.C.Height()
		r.headSet = true
	}
	return r.head, r.headErr
}

// StatusAt reads mainnet's GovDAO proposal status. Empty when the page cannot
// be read or shows no status.
//
// The height argument is accepted for call-site compatibility and ignored:
// vm/qrender answers from the node's latest VM state, not from a historical
// version (measured 2026-12-09; see docs/shadow.md). Passing the execute height
// here used to suggest a historical read that never happened.
func StatusAt(c *rpc.Client, id int, _ int64) string {
	page, err := c.Render(watch.DAOPath, strconv.Itoa(id))
	if err != nil {
		return ""
	}
	st, _ := preview.ProposalStatus(page)
	return st
}

// ExecutionFinder finds the transaction that executed a proposal. The GovDAO
// page cannot say when a proposal ran, and the block scan would need the whole
// history; the tx-indexer already indexes the decoded MsgCall.
type ExecutionFinder struct {
	Indexer *watch.Indexer
	Client  *rpc.Client
	Log     func(format string, a ...any)
}

// maxExecPages caps one execute-transaction scan. A cap is logged, never
// silent: a missed execute would quietly shrink coverage.
const maxExecPages = 20

// Executions returns every execute transaction after afterHeight, keyed by
// proposal id. A proposal can appear more than once (a failed execute and a
// retry): the successful transaction wins, because a failed attempt is not the
// execution and its block is not the before/after pair to score against. Among
// successful transactions the first is kept.
func (f *ExecutionFinder) Executions(ctx context.Context, afterHeight int64) (map[int]*Execution, error) {
	out := map[int]*Execution{}
	if f == nil || f.Indexer == nil {
		return out, nil
	}
	// The indexer's cursor is inclusive so the txs of the boundary height are
	// not dropped when a page ends mid-block; processed rows are skipped here.
	cursor := afterHeight + 1
	seen := map[[2]int64]bool{}
	events := map[int64][][]rpc.Event{}
	pages := 0
	for ; pages < maxExecPages; pages++ {
		txs, err := f.Indexer.SinceAtOrAfter(ctx, cursor, 1000)
		if err != nil {
			return out, fmt.Errorf("indexer: %w", err)
		}
		for _, tx := range txs {
			key := [2]int64{tx.Height, int64(tx.Index)}
			if seen[key] {
				continue
			}
			seen[key] = true
			for _, m := range tx.Messages {
				if !isExecute(m) || len(m.Value.Args) == 0 {
					continue
				}
				id, err := strconv.Atoi(m.Value.Args[0])
				if err != nil || id < 0 {
					continue
				}
				putExecution(out, id, tx)
			}
			// Proposals #1 and #2 were created, voted and executed inside one
			// MsgRun: there is no MsgCall(ExecuteProposal) to find. The
			// ProposalCreated event of the same transaction names the proposal.
			needsEvents := createdAndExecuted(tx) || executesOnly(tx)
			if needsEvents {
				evs, fetched := events[tx.Height]
				if !fetched {
					evs, err = f.Client.BlockEvents(tx.Height)
					if err != nil {
						// A transient RPC failure must not silently drop the
						// proposal from the retro run; it is logged, and the
						// proposal is still scored on the rest of the evidence.
						f.logf("shadow: block %d events for a MsgRun: %v", tx.Height, err)
						continue
					}
					events[tx.Height] = evs
				}
				if created := proposalIDAt(evs, tx.Index); created >= 0 {
					putExecution(out, created, tx)
				}
				// An execute-only MsgRun (vote+execute, no create) leaves no
				// separate execute MsgCall either. The event names the id.
				for _, id := range executedIDsAt(evs, tx.Index) {
					putExecution(out, id, tx)
				}
			}
		}
		if len(txs) < 1000 {
			return out, nil
		}
		last := txs[len(txs)-1].Height
		if last <= cursor {
			f.logf("shadow: execute scan cannot advance past block %d (page full of already-seen rows); later proposals may be missing", cursor)
			return out, nil
		}
		cursor = last
	}
	f.logf("shadow: execute scan stopped at the %d-page cap; later proposals may be missing", maxExecPages)
	return out, nil
}

// putExecution records one execute answer, preferring a successful
// transaction over a failed attempt for the same proposal.
func putExecution(out map[int]*Execution, id int, tx watch.Tx) {
	if id < 0 {
		return
	}
	if prev, ok := out[id]; ok && (prev.Success || !tx.Success) {
		return
	}
	out[id] = &Execution{ID: id, Index: tx.Index, Height: tx.Height, Hash: tx.Hash, Success: tx.Success}
}

// executesOnly reports whether a MsgRun calls ExecuteProposal without also
// creating the proposal. Such a run executes an existing proposal and is
// otherwise invisible to the finder.
func executesOnly(tx watch.Tx) bool {
	for _, m := range tx.Messages {
		if m.Value.Package == nil {
			continue
		}
		creates, executes := false, false
		for _, f := range m.Value.Package.Files {
			if strings.Contains(f.Body, "CreateProposal(") {
				creates = true
			}
			if strings.Contains(f.Body, "ExecuteProposal(") {
				executes = true
			}
		}
		if executes && !creates {
			return true
		}
	}
	return false
}

// createdAndExecuted reports whether a MsgRun both creates a proposal and
// calls ExecuteProposal in the same transaction. Such a run leaves no separate
// execute transaction to find.
func createdAndExecuted(tx watch.Tx) bool {
	for _, m := range tx.Messages {
		if m.Value.Package == nil {
			continue
		}
		creates, executes := false, false
		for _, f := range m.Value.Package.Files {
			if strings.Contains(f.Body, "CreateProposal(") {
				creates = true
			}
			if strings.Contains(f.Body, "ExecuteProposal(") {
				executes = true
			}
		}
		if creates && executes {
			return true
		}
	}
	return false
}

// proposalIDAt reads the ProposalCreated id from a block's event list at a
// transaction index, or -1.
func proposalIDAt(evs [][]rpc.Event, txIndex int) int {
	ids := idsForEvent(evs, txIndex, "ProposalCreated")
	if len(ids) == 0 {
		return -1
	}
	return ids[0]
}

// executedIDsAt reads every ProposalExecuted id at a transaction index. A
// single MsgRun can execute one proposal; reading a list keeps the caller from
// assuming an event shape it has not checked.
func executedIDsAt(evs [][]rpc.Event, txIndex int) []int {
	return idsForEvent(evs, txIndex, "ProposalExecuted")
}

// idsForEvent reads proposal ids from events of one type. It accepts both the
// GovDAO event key ("id") and the dao package's "proposal-id", so a change in
// the event renderer cannot silently make a proposal unverifiable.
func idsForEvent(evs [][]rpc.Event, txIndex int, typ string) []int {
	if txIndex < 0 || txIndex >= len(evs) {
		return nil
	}
	var out []int
	for _, e := range evs[txIndex] {
		if e.Type != typ {
			continue
		}
		raw := e.Attr("id")
		if raw == "" {
			raw = e.Attr("proposal-id")
		}
		if id, err := strconv.Atoi(raw); err == nil && id >= 0 {
			out = append(out, id)
		}
	}
	return out
}

func (f *ExecutionFinder) logf(format string, a ...any) {
	if f != nil && f.Log != nil {
		f.Log(format, a...)
	}
}

// isExecute reports whether a message is GovDAO's ExecuteProposal call.
func isExecute(m watch.Message) bool {
	return m.Value.PkgPath == watch.DAOPath && m.Value.Func == "ExecuteProposal"
}

// LoadTransfers reads the execute transaction's own bank transfer events from
// block_results. The scorer uses them for balance claims instead of two
// block-level balance reads, so another transaction in the same block cannot
// change the verdict. A failed read leaves TransfersKnown false and the scorer
// falls back to the historical balance reads.
func (f *ExecutionFinder) LoadTransfers(ex *Execution) error {
	if f == nil || f.Client == nil || ex == nil || ex.Height <= 0 || ex.Index < 0 {
		return fmt.Errorf("shadow: no execute transaction to read transfers from")
	}
	evs, err := f.Client.BlockEvents(ex.Height)
	if err != nil {
		return err
	}
	if ex.Index >= len(evs) {
		return fmt.Errorf("shadow: block %d has %d transactions, execute index %d", ex.Height, len(evs), ex.Index)
	}
	ex.Transfers = parseTransfers(evs[ex.Index])
	ex.TransfersKnown = true
	return nil
}

// parseTransfers turns bank.TransferEvent rows into denom-tagged movements.
func parseTransfers(evs []rpc.Event) []Transfer {
	var out []Transfer
	for _, e := range evs {
		if !strings.HasSuffix(e.Type, "TransferEvent") || e.From == "" || e.To == "" {
			continue
		}
		for denom, amount := range parseCoins(e.Coins) {
			out = append(out, Transfer{From: e.From, To: e.To, Denom: denom, Amount: amount})
		}
	}
	return out
}

// parseCoins parses std.Coins.String(), e.g. "1000ugnot,5gno.land/r/x.Token".
func parseCoins(s string) map[string]int64 {
	out := map[string]int64{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		i := 0
		for i < len(part) && part[i] >= '0' && part[i] <= '9' {
			i++
		}
		if i == 0 || i == len(part) {
			continue
		}
		n, err := strconv.ParseInt(part[:i], 10, 64)
		if err != nil {
			continue
		}
		out[part[i:]] += n
	}
	return out
}

// Resolve fills each execution's status and Executed flag. It asks mainnet for
// the proposal page at the execute height; for heights the node pruned it
// falls back to the status the head shows now (the caller passes what its list
// read said), which still answers "did this proposal ever run".
func (f *ExecutionFinder) Resolve(exs map[int]*Execution, headStatus map[int]string) {
	for id, ex := range exs {
		st := StatusAt(f.Client, id, ex.Height)
		if st == "" {
			st = headStatus[id]
		}
		ex.Status = st
		ex.Executed = ex.Success && executedStatus(st)
	}
}

// executedStatus says whether a status means the proposal ran.
func executedStatus(s string) bool {
	switch strings.ToUpper(s) {
	case "ACCEPTED", "EXECUTED", "REPLACED":
		return true
	}
	return false
}

// maxStatusPages is enough list pages to reach the oldest GovDAO proposal
// while the list grows. The list call stops at the first empty page, so this is
// a cap, not a fixed read: five pages left older proposals with status "" and
// turned a creation-failure claim into an unverifiable one (N4).
const maxStatusPages = 50

// HeadStatuses reads the status of every proposal on the GovDAO list pages.
func HeadStatuses(c *rpc.Client, pages int) (map[int]string, []watch.Proposal, error) {
	ps, err := watch.List(c, pages)
	if err != nil {
		return nil, nil, err
	}
	out := map[int]string{}
	for _, p := range ps {
		out[p.ID] = p.Status
	}
	return out, ps, nil
}

// sortedIDs is for deterministic logs and reports.
func sortedIDs(m map[int]*Execution) []int {
	ids := make([]int, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}
