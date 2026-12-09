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

// StatusAt reads mainnet's GovDAO proposal status at a height (0 means the
// head). Empty when the page cannot be read or shows no status.
func StatusAt(c *rpc.Client, id int, height int64) string {
	var (
		page string
		err  error
	)
	if height > 0 {
		page, err = c.RenderAt(watch.DAOPath, strconv.Itoa(id), height)
	} else {
		page, err = c.Render(watch.DAOPath, strconv.Itoa(id))
	}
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

// Executions returns every execute transaction after afterHeight, keyed by
// proposal id. A proposal executed twice (should not happen) keeps the first.
func (f *ExecutionFinder) Executions(ctx context.Context, afterHeight int64) (map[int]*Execution, error) {
	out := map[int]*Execution{}
	if f == nil || f.Indexer == nil {
		return out, nil
	}
	cursor := afterHeight
	events := map[int64][][]rpc.Event{}
	for page := 0; page < 20; page++ {
		txs, err := f.Indexer.Since(ctx, cursor, 1000)
		if err != nil {
			return out, fmt.Errorf("indexer: %w", err)
		}
		for _, tx := range txs {
			for _, m := range tx.Messages {
				if !isExecute(m) || len(m.Value.Args) == 0 {
					continue
				}
				id, err := strconv.Atoi(m.Value.Args[0])
				if err != nil || id < 0 {
					continue
				}
				if _, ok := out[id]; ok {
					continue
				}
				out[id] = &Execution{ID: id, Height: tx.Height, Hash: tx.Hash, Success: tx.Success}
			}
			// Proposals #1 and #2 were created, voted and executed inside one
			// MsgRun: there is no MsgCall(ExecuteProposal) to find. The
			// ProposalCreated event of the same transaction names the proposal
			// the run executed.
			if createdAndExecuted(tx) {
				evs, seen := events[tx.Height]
				if !seen {
					evs, err = f.Client.BlockEvents(tx.Height)
					if err != nil {
						// A transient RPC failure must not silently drop the
						// proposal from the retro run; it is logged, and the
						// proposal is still scored on the rest of the evidence.
						f.logf("shadow: block %d events for a create+execute run: %v", tx.Height, err)
						continue
					}
					events[tx.Height] = evs
				}
				created := proposalIDAt(evs, tx.Index)
				if created < 0 {
					continue
				}
				if _, ok := out[created]; !ok {
					out[created] = &Execution{ID: created, Height: tx.Height, Hash: tx.Hash, Success: tx.Success}
				}
			}
		}
		if len(txs) < 1000 {
			break
		}
		last := txs[len(txs)-1].Height
		if last <= cursor {
			break
		}
		cursor = last
	}
	return out, nil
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
	if txIndex < 0 || txIndex >= len(evs) {
		return -1
	}
	for _, e := range evs[txIndex] {
		if e.Type != "ProposalCreated" {
			continue
		}
		if id, err := strconv.Atoi(e.Attr("id")); err == nil {
			return id
		}
	}
	return -1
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
