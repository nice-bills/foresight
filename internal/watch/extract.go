package watch

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/nice-bills/foresight/internal/rpc"
)

// Chain is the read-only chain access the finder needs: block event logs and
// the head height. *rpc.Client implements it.
type Chain interface {
	BlockEvents(height int64) ([][]rpc.Event, error)
	Height() (int64, string, error)
}

// Creation is the transaction that created a proposal, plus the MsgRun body
// that the preview runner can execute.
type Creation struct {
	Height  int64    `json:"height"`
	TxIndex int      `json:"tx_index"`
	TxHash  string   `json:"tx_hash"`
	Caller  string   `json:"caller"`
	File    string   `json:"file,omitempty"`  // name of the chosen body file
	Files   []string `json:"files,omitempty"` // all MsgRun file names, in order
	Body    string   `json:"-"`               // the chosen body
}

// CreationFinder locates the transaction that created a proposal.
type CreationFinder interface {
	FindFrom(ctx context.Context, id int, afterHeight int64) (*Creation, error)
}

// Finder locates the transaction that created a proposal. The proposal page
// only shows the executor's String(); the transaction carries the actual
// MsgRun/MsgCall, so it is the source of truth.
type Finder struct {
	Indexer   *Indexer // may be nil: then only known heights can be resolved
	Chain     Chain
	MaxBlocks int // fallback block scan depth, default 120
	Log       func(format string, a ...any)
}

// Find returns the creation transaction of proposal id.
func (f *Finder) Find(ctx context.Context, id int) (*Creation, error) {
	return f.FindFrom(ctx, id, 0)
}

// FindFrom is Find with a hint: the indexer scan starts at block afterHeight
// (0 for the whole history). Proposals get sequential ids, so a watcher that
// has already seen #N only needs the history from #N's block.
//
// The finder asks the tx-indexer for GovDAO transactions, keeps the ones that
// look like proposal creations, and confirms each candidate against the
// block's ProposalCreated event. If nothing matches (for example when the
// indexer is a few blocks behind), it walks back from the head looking for
// the event and resolves the body by height.
func (f *Finder) FindFrom(ctx context.Context, id int, afterHeight int64) (*Creation, error) {
	if f.Chain == nil {
		return nil, fmt.Errorf("proposal #%d: no chain access", id)
	}
	var indexerErr error
	if f.Indexer != nil {
		cursor := afterHeight
		if cursor > 0 {
			cursor-- // include the hint block: two proposals can share one
		}
		for page := 0; page < 10; page++ {
			txs, err := f.Indexer.Since(ctx, cursor, 1000)
			if err != nil {
				indexerErr = err
				f.logf("indexer: %v; falling back to a block scan", err)
				break
			}
			if c, err := f.match(id, txs); err != nil {
				return nil, err
			} else if c != nil {
				return c, nil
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
	}
	c, err := f.scan(ctx, id)
	if err == nil {
		return c, nil
	}
	if indexerErr != nil {
		return nil, fmt.Errorf("%w; block scan: %v", indexerErr, err)
	}
	return nil, err
}

// match confirms indexer candidates against on-chain events. Bodies come
// from the indexer.
func (f *Finder) match(id int, txs []Tx) (*Creation, error) {
	byHeight := map[int64][]Tx{}
	var heights []int64
	for _, tx := range txs {
		if !creationCandidate(tx) {
			continue
		}
		if _, ok := byHeight[tx.Height]; !ok {
			heights = append(heights, tx.Height)
		}
		byHeight[tx.Height] = append(byHeight[tx.Height], tx)
	}
	for _, h := range heights {
		evs, err := f.Chain.BlockEvents(h)
		if err != nil {
			f.logf("block %d events: %v", h, err)
			continue
		}
		for _, tx := range byHeight[h] {
			if tx.Index < 0 || tx.Index >= len(evs) || proposalID(evs[tx.Index]) != id {
				continue
			}
			return creationOf(&tx)
		}
	}
	return nil, nil
}

// creationCandidate is a cheap filter: a proposal can only be created by a
// message that calls CreateProposal. Events still decide.
func creationCandidate(tx Tx) bool {
	for _, m := range tx.Messages {
		switch m.Value.Typename {
		case "MsgRun":
			if m.Value.Package == nil {
				continue
			}
			for _, file := range m.Value.Package.Files {
				if strings.Contains(file.Body, "CreateProposal") {
					return true
				}
			}
		case "MsgCall":
			if strings.HasPrefix(m.Value.PkgPath, DAOPath) && strings.Contains(m.Value.Func, "CreateProposal") {
				return true
			}
		}
	}
	return false
}

// scan walks blocks backwards from the head until it sees the event.
func (f *Finder) scan(ctx context.Context, id int) (*Creation, error) {
	head, _, err := f.Chain.Height()
	if err != nil {
		return nil, fmt.Errorf("head height: %w", err)
	}
	max := f.MaxBlocks
	if max <= 0 {
		max = 120
	}
	errs := 0
	var lastErr error
	for n := int64(0); n < int64(max); n++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		h := head - n
		if h <= 0 {
			break
		}
		evs, err := f.Chain.BlockEvents(h)
		if err != nil {
			errs++
			lastErr = err
			continue
		}
		for i, ev := range evs {
			if proposalID(ev) != id {
				continue
			}
			if f.Indexer == nil {
				return nil, fmt.Errorf("proposal #%d created in block %d tx %d; no indexer to fetch the body", id, h, i)
			}
			txs, err := f.Indexer.ByHeight(ctx, h)
			if err != nil {
				return nil, fmt.Errorf("proposal #%d created in block %d tx %d; indexer: %w", id, h, i, err)
			}
			for _, tx := range txs {
				if tx.Index == i {
					return creationOf(&tx)
				}
			}
			return nil, fmt.Errorf("proposal #%d created in block %d tx %d; indexer has no body for it yet", id, h, i)
		}
	}
	if errs == max {
		return nil, fmt.Errorf("proposal #%d: all %d block event requests failed (%v)", id, max, lastErr)
	}
	return nil, fmt.Errorf("proposal #%d: no ProposalCreated event in the last %d blocks", id, max)
}

// creationOf extracts the MsgRun body from a transaction. If a tx has
// several MsgRun messages, the one that calls CreateProposal wins.
func creationOf(tx *Tx) (*Creation, error) {
	var fallback *Creation
	for _, m := range tx.Messages {
		switch m.Value.Typename {
		case "MsgRun":
			file, files, ok := runFiles(m.Value)
			if !ok {
				continue
			}
			caller := m.Value.Caller
			if caller == "" {
				caller = txCaller(tx)
			}
			names := make([]string, len(files))
			for i, f := range files {
				names[i] = f.Name
			}
			c := &Creation{
				Height: tx.Height, TxIndex: tx.Index, TxHash: tx.Hash,
				Caller: caller, File: file.Name, Files: names, Body: file.Body,
			}
			if strings.Contains(file.Body, "CreateProposal") {
				return c, nil
			}
			if fallback == nil {
				fallback = c
			}
		case "MsgCall":
			return nil, fmt.Errorf("created by MsgCall %s.%s(%s); a MsgCall cannot be replayed as a proposal body",
				m.Value.PkgPath, m.Value.Func, strings.Join(m.Value.Args, ", "))
		}
	}
	if fallback != nil {
		return fallback, nil
	}
	return nil, fmt.Errorf("transaction %s at block %d has no MsgRun to replay", tx.Hash, tx.Height)
}

// runFiles picks the file that defines main; a MsgRun is one package but can
// have several files.
func runFiles(v MessageValue) (File, []File, bool) {
	if v.Package == nil || len(v.Package.Files) == 0 {
		return File{}, nil, false
	}
	files := v.Package.Files
	for _, f := range files {
		if strings.Contains(f.Body, "func main(") {
			return f, files, true
		}
	}
	return files[0], files, true
}

func txCaller(tx *Tx) string {
	for _, m := range tx.Messages {
		if m.Value.Caller != "" {
			return m.Value.Caller
		}
		if m.Value.Creator != "" {
			return m.Value.Creator
		}
	}
	return ""
}

// proposalID returns the proposal id in a tx's events, or -1.
func proposalID(evs []rpc.Event) int {
	for _, e := range evs {
		if e.Type != "ProposalCreated" {
			continue
		}
		if n, err := strconv.Atoi(e.Attr("id")); err == nil {
			return n
		}
	}
	return -1
}

func (f *Finder) logf(format string, a ...any) {
	if f.Log != nil {
		f.Log(format, a...)
	}
}
