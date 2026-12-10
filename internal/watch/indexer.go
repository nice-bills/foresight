package watch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Indexer is a client for the public Gno tx-indexer GraphQL API. It is the
// only place that has a transaction's decoded messages, which is what the
// preview needs: the GovDAO proposal page shows only title and executor.
type Indexer struct {
	URL  string
	HTTP *http.Client
}

// NewIndexer returns a client for url, e.g.
// "https://indexer.gno.land/graphql/query".
func NewIndexer(url string) *Indexer {
	return &Indexer{URL: url, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Tx is one indexed transaction.
type Tx struct {
	Height   int64     `json:"block_height"`
	Index    int       `json:"index"`
	Hash     string    `json:"hash"`
	Success  bool      `json:"success"`
	Messages []Message `json:"messages"`
}

// Message is one message of an indexed transaction.
type Message struct {
	TypeURL string       `json:"typeUrl"`
	Value   MessageValue `json:"value"`
}

// MessageValue holds the fields of MsgRun, MsgCall and MsgAddPackage. Which
// ones are set is told by Typename.
type MessageValue struct {
	Typename string   `json:"__typename"`
	Caller   string   `json:"caller"`
	Creator  string   `json:"creator"`
	PkgPath  string   `json:"pkg_path"`
	Func     string   `json:"func"`
	Args     []string `json:"args"`
	Package  *Package `json:"package"`
}

// Package is a MsgRun or MsgAddPackage package.
type Package struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Files []File `json:"files"`
}

// File is one file of a package.
type File struct {
	Name string `json:"name"`
	Body string `json:"body"`
}

const txFields = `
 block_height index hash success
 messages { typeUrl value { __typename
   ... on MsgCall { caller pkg_path func args }
   ... on MsgRun { caller package { name path files { name body } } }
   ... on MsgAddPackage { creator package { name path files { name body } } }
 } }`

// govdaoFilter selects transactions that could create a GovDAO proposal.
const govdaoFilter = `_or: [
 {messages:{value:{MsgRun:{package:{files:{body:{like:"gno.land/r/gov/dao"}}}}}}},
 {messages:{value:{MsgCall:{pkg_path:{eq:"gno.land/r/gov/dao"}}}}}
]`

// query runs one GraphQL query and decodes data.getTransactions.
func (ix *Indexer) query(ctx context.Context, q string) ([]Tx, error) {
	body, err := json.Marshal(map[string]string{"query": q})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", ix.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := ix.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("indexer: %s: %s", resp.Status, firstN(string(raw), 300))
	}
	var out struct {
		Data struct {
			GetTransactions []Tx `json:"getTransactions"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("indexer: decode: %w", err)
	}
	if len(out.Errors) > 0 {
		return nil, fmt.Errorf("indexer: %s", out.Errors[0].Message)
	}
	return out.Data.GetTransactions, nil
}

// Since returns transactions that touch GovDAO after block afterHeight,
// oldest first. limit caps one page (default and maximum 1000).
func (ix *Indexer) Since(ctx context.Context, afterHeight int64, limit int) ([]Tx, error) {
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	where := govdaoFilter
	if afterHeight > 0 {
		where += fmt.Sprintf(`, block_height:{gt: %d}`, afterHeight)
	}
	q := fmt.Sprintf("{ getTransactions(where:{%s}, order:{heightAndIndex:ASC}, limit:%d){%s } }",
		where, limit, txFields)
	return ix.query(ctx, q)
}

// SinceAtOrAfter returns transactions that touch GovDAO at or after fromHeight,
// oldest first. Paging by "strictly after the last height" drops the txs of
// that height past the page boundary; an inclusive cursor lets the caller
// re-read the boundary height and skip the rows it already saw.
func (ix *Indexer) SinceAtOrAfter(ctx context.Context, fromHeight int64, limit int) ([]Tx, error) {
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	where := govdaoFilter
	if fromHeight > 0 {
		where += fmt.Sprintf(`, block_height:{ge: %d}`, fromHeight)
	}
	q := fmt.Sprintf("{ getTransactions(where:{%s}, order:{heightAndIndex:ASC}, limit:%d){%s } }",
		where, limit, txFields)
	return ix.query(ctx, q)
}

// ByHeight returns the indexed transactions of one block, in tx order.
func (ix *Indexer) ByHeight(ctx context.Context, height int64) ([]Tx, error) {
	q := fmt.Sprintf("{ getTransactions(where:{block_height:{eq: %d}}, order:{heightAndIndex:ASC}, limit:200){%s } }",
		height, txFields)
	return ix.query(ctx, q)
}

func firstN(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
