// Package rpc is a tiny client for a gno.land node's JSON-RPC: page renders,
// balances and the latest height. It works the same against mainnet and
// against the local copy Foresight runs transactions on.
package rpc

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Client talks to one node.
type Client struct {
	URL  string
	HTTP *http.Client
}

// New returns a client for url, e.g. "https://rpc.gno.land".
func New(url string) *Client {
	return &Client{URL: strings.TrimSuffix(url, "/"), HTTP: &http.Client{Timeout: 20 * time.Second}}
}

type rpcResp struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
		Data    string `json:"data"`
	} `json:"error"`
}

func (c *Client) call(method string, params any, out any) error {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	resp, err := c.HTTP.Post(c.URL+"/", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var r rpcResp
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return fmt.Errorf("%s: decode: %w", method, err)
	}
	if r.Error != nil {
		return fmt.Errorf("%s: %s %s", method, r.Error.Message, r.Error.Data)
	}
	return json.Unmarshal(r.Result, out)
}

// Query runs an abci_query and returns the data, or the VM error.
func (c *Client) Query(path, data string) (string, error) {
	return c.queryAt(path, data, 0)
}

// QueryAt is Query against the node's state at height. Nodes that keep
// historical versions answer it; a node that pruned that height answers with
// empty data rather than an error, so a caller cannot tell "the page renders
// nothing" from "the state is gone" without probing a value it knows exists
// (see shadow.HistoryAt).
func (c *Client) QueryAt(path, data string, height int64) (string, error) {
	return c.queryAt(path, data, height)
}

func (c *Client) queryAt(path, data string, height int64) (string, error) {
	var r struct {
		Response struct {
			ResponseBase struct {
				Data  []byte          `json:"Data"`
				Error json.RawMessage `json:"Error"`
				Log   string          `json:"Log"`
			} `json:"ResponseBase"`
		} `json:"response"`
	}
	params := map[string]any{"path": path, "data": base64.StdEncoding.EncodeToString([]byte(data))}
	if height > 0 {
		params["height"] = strconv.FormatInt(height, 10)
	}
	if err := c.call("abci_query", params, &r); err != nil {
		return "", err
	}
	rb := r.Response.ResponseBase
	// The node may send an empty string (or null) for "no error"; only a real
	// error value is one. Treating "" as an error hid the successful response.
	if e := strings.TrimSpace(string(rb.Error)); e != "" && e != "null" && e != `""` {
		msg := rb.Log
		if msg == "" {
			msg = string(rb.Error)
		}
		return "", errors.New(errorLine(msg))
	}
	return string(rb.Data), nil
}

// Render returns pkgPath's Render(path) output.
func (c *Client) Render(pkgPath, path string) (string, error) {
	return c.Query("vm/qrender", pkgPath+":"+path)
}

// RenderAt is Render at a historical block height.
func (c *Client) RenderAt(pkgPath, path string, height int64) (string, error) {
	return c.QueryAt("vm/qrender", pkgPath+":"+path, height)
}

// Eval evaluates one expression in pkgPath's scope, read-only, and returns what
// it prints. It is the same vm/qeval query gnoweb uses, and the way to read
// state a realm does not render (a getter, or a package variable).
func (c *Client) Eval(pkgPath, expr string) (string, error) {
	return c.Query("vm/qeval", pkgPath+"."+expr)
}

// EvalAt is Eval at a historical block height.
func (c *Client) EvalAt(pkgPath, expr string, height int64) (string, error) {
	return c.QueryAt("vm/qeval", pkgPath+"."+expr, height)
}

// EvalType runs Eval and keeps only the concrete type the value prints at the
// end, so the result is one stable line. A struct value prints its whole
// object graph, including store references that change with unrelated state;
// diffing that would report a change where only a reference moved. For a nil
// value, or anything without a trailing "} type", the trimmed output is
// returned unchanged.
func (c *Client) EvalType(pkgPath, expr string) (string, error) {
	return c.evalTypeAt(pkgPath, expr, 0)
}

// EvalTypeAt is EvalType at a historical block height.
func (c *Client) EvalTypeAt(pkgPath, expr string, height int64) (string, error) {
	return c.evalTypeAt(pkgPath, expr, height)
}

func (c *Client) evalTypeAt(pkgPath, expr string, height int64) (string, error) {
	var (
		out string
		err error
	)
	if height > 0 {
		out, err = c.EvalAt(pkgPath, expr, height)
	} else {
		out, err = c.Eval(pkgPath, expr)
	}
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	if i := strings.LastIndex(out, "} "); i >= 0 {
		rest := strings.TrimPrefix(out[i+2:], "*")
		if j := strings.IndexAny(rest, " )"); j > 0 {
			rest = rest[:j]
		}
		if rest != "" {
			return rest + "\n", nil
		}
	}
	return out + "\n", nil
}

// Param returns the stored value of one chain parameter key in the node's
// `<module>:<submodule>:<name>` form, e.g. "node:p:halt_height". The value is
// the amino JSON the params keeper stores ("\"1651500\"" for an int64,
// "[\"g1...\"]" for a string list); a key that was never set returns "".
// The module prefix must be registered, so a typo in the module is an error
// rather than a silently missing line.
func (c *Client) Param(key string) (string, error) {
	return c.Query("params/"+key, "")
}

// ParamAt is Param at a historical block height.
func (c *Client) ParamAt(key string, height int64) (string, error) {
	return c.QueryAt("params/"+key, "", height)
}

// Params returns one "key = value" line per key, in the order given, with
// "(unset)" where the chain has no value. That page is how a preview sees a
// proposal like "halt the chain at block N", whose only effect is a parameter
// no realm renders.
func (c *Client) Params(keys []string) (string, error) {
	return c.paramsAt(keys, 0)
}

// ParamsAt is Params at a historical block height.
func (c *Client) ParamsAt(keys []string, height int64) (string, error) {
	return c.paramsAt(keys, height)
}

func (c *Client) paramsAt(keys []string, height int64) (string, error) {
	var b strings.Builder
	for _, k := range keys {
		var (
			v   string
			err error
		)
		if height > 0 {
			v, err = c.ParamAt(k, height)
		} else {
			v, err = c.Param(k)
		}
		if err != nil {
			return "", fmt.Errorf("param %s: %w", k, err)
		}
		v = strings.TrimSpace(v)
		if v == "" {
			v = "(unset)"
		}
		b.WriteString(k + " = " + v + "\n")
	}
	return b.String(), nil
}

// PackageLive reports whether pkgPath is a live, importable package. A deploy
// parked under the "inert" code submission policy is not live until an
// approver enables it.
func (c *Client) PackageLive(pkgPath string) bool {
	_, err := c.Query("vm/qfile", pkgPath)
	return err == nil
}

// PackageLiveAt reports whether pkgPath exists at a historical block height.
// It separates "not deployed yet" (false, nil) from a query that failed for
// another reason, so a deploy claim can be scored instead of guessed.
func (c *Client) PackageLiveAt(pkgPath string, height int64) (bool, error) {
	out, err := c.QueryAt("vm/qfile", pkgPath, height)
	if err != nil {
		m := strings.ToLower(err.Error())
		for _, s := range []string{"package not found", "unknown package", "does not exist"} {
			if strings.Contains(m, s) {
				return false, nil
			}
		}
		return false, err
	}
	return out != "", nil
}

// coinRe reads one coin from the bank query's amino string ("5ugnot",
// "3/gno.land/r/x:gold"). The denom class mirrors std's reDnmString: a leading
// slash is legal for a realm-issued denom, and dropping it would merge two
// different denoms into one.
var coinRe = regexp.MustCompile(`(\d+)([a-z/][a-z0-9/:._-]{2,})`)

// Balances returns denom -> amount for addr.
func (c *Client) Balances(addr string) (map[string]int64, error) {
	raw, err := c.Query("bank/balances/"+addr, "")
	if err != nil {
		return nil, err
	}
	return parseBalances(raw)
}

// BalancesAt is Balances at a historical block height. A node that no longer
// keeps that height answers with binary garbage instead of an error, so the
// reply is parsed strictly: anything that is not the quoted coin list the bank
// module returns is reported as unreadable historical state, never as a
// balance of zero (which would look like a real change).
func (c *Client) BalancesAt(addr string, height int64) (map[string]int64, error) {
	raw, err := c.QueryAt("bank/balances/"+addr, "", height)
	if err != nil {
		return nil, err
	}
	var s string
	if json.Unmarshal([]byte(raw), &s) != nil {
		return nil, fmt.Errorf("balance %s at height %d: reply is not a coin list (historical state not kept?)", addr, height)
	}
	return parseBalances(raw)
}

func parseBalances(raw string) (map[string]int64, error) {
	var s string
	if json.Unmarshal([]byte(raw), &s) != nil {
		s = raw
	}
	out := map[string]int64{}
	for _, m := range coinRe.FindAllStringSubmatch(s, -1) {
		n, _ := strconv.ParseInt(m[1], 10, 64)
		out[m[2]] += n
	}
	return out, nil
}

// Account returns the account number and sequence the chain holds for addr.
// Both are part of every signature, so gnokey sign needs them; they come from
// the same auth/accounts query gnokey itself uses.
func (c *Client) Account(addr string) (number, sequence uint64, err error) {
	raw, err := c.Query("auth/accounts/"+addr, "")
	if err != nil {
		return 0, 0, err
	}
	if strings.TrimSpace(raw) == "null" || strings.TrimSpace(raw) == "" {
		return 0, 0, fmt.Errorf("account %s is not on this chain", addr)
	}
	var a struct {
		BaseAccount *struct {
			AccountNumber flexUint `json:"account_number"`
			Sequence      flexUint `json:"sequence"`
		} `json:"BaseAccount"`
	}
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return 0, 0, fmt.Errorf("account %s: %w", addr, err)
	}
	if a.BaseAccount == nil {
		return 0, 0, fmt.Errorf("account %s: no BaseAccount in the reply", addr)
	}
	return uint64(a.BaseAccount.AccountNumber), uint64(a.BaseAccount.Sequence), nil
}

// flexUint reads a number written either bare (1) or as amino JSON writes
// uint64 ("1"), so the client survives both encodings.
type flexUint uint64

func (f *flexUint) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(strings.Trim(string(b), `"`))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return fmt.Errorf("number %q: %w", string(b), err)
	}
	*f = flexUint(n)
	return nil
}

// NodeStatus is the part of the node's /status that identifies it: the
// moniker says which process answers, the network is the chain id.
type NodeStatus struct {
	ID      string
	Moniker string
	Network string
	Height  int64
}

// Status returns the node's identity and latest height.
func (c *Client) Status() (NodeStatus, error) {
	var r struct {
		NodeInfo struct {
			ID      string `json:"id"`
			Moniker string `json:"moniker"`
			Network string `json:"network"`
		} `json:"node_info"`
		SyncInfo struct {
			Height string `json:"latest_block_height"`
		} `json:"sync_info"`
	}
	if err := c.call("status", map[string]any{}, &r); err != nil {
		return NodeStatus{}, err
	}
	h, err := strconv.ParseInt(r.SyncInfo.Height, 10, 64)
	if err != nil {
		return NodeStatus{}, fmt.Errorf("status: latest_block_height %q: %w", r.SyncInfo.Height, err)
	}
	return NodeStatus{ID: r.NodeInfo.ID, Moniker: r.NodeInfo.Moniker, Network: r.NodeInfo.Network, Height: h}, nil
}

// Height returns the latest block height and the chain id.
func (c *Client) Height() (int64, string, error) {
	st, err := c.Status()
	return st.Height, st.Network, err
}

// Event is one ABCI event from a block's tx results.
type Event struct {
	Type    string
	PkgPath string
	Attrs   []Attr
	// Bank transfer events carry their movement as top-level fields, not
	// attrs: {"@type":"/bank.TransferEvent","from":...,"to":...,"coins":"..."}.
	// Keeping them here lets shadow score a balance claim from the execute
	// transaction's own events instead of two block-level reads.
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	Coins string `json:"coins,omitempty"`
}

// Attr is one event attribute.
type Attr struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Attr returns the value of attribute k.
func (e Event) Attr(k string) string {
	for _, a := range e.Attrs {
		if a.Key == k {
			return a.Value
		}
	}
	return ""
}

// BlockEvents returns the events of every transaction in a block, in tx
// order. The index of a slice is the transaction index in the block.
func (c *Client) BlockEvents(height int64) ([][]Event, error) {
	type rawEvent struct {
		Type    string `json:"type"`
		PkgPath string `json:"pkg_path"`
		Attrs   []Attr `json:"attrs"`
		From    string `json:"from"`
		To      string `json:"to"`
		Coins   string `json:"coins"`
	}
	type txResult struct {
		ResponseBase struct {
			Events []rawEvent `json:"Events"`
		} `json:"ResponseBase"`
		Events []rawEvent `json:"events"`
	}
	var r struct {
		Results struct {
			DeliverTx []txResult `json:"deliver_tx"`
		} `json:"results"`
		DeliverTx []txResult `json:"deliver_tx"` // older nodes
	}
	params := map[string]any{"height": strconv.FormatInt(height, 10)}
	if err := c.call("block_results", params, &r); err != nil {
		return nil, err
	}
	txs := r.Results.DeliverTx
	if len(txs) == 0 {
		txs = r.DeliverTx
	}
	out := make([][]Event, len(txs))
	for i, tx := range txs {
		evs := tx.ResponseBase.Events
		if len(evs) == 0 {
			evs = tx.Events
		}
		for _, e := range evs {
			out[i] = append(out[i], Event{Type: e.Type, PkgPath: e.PkgPath, Attrs: e.Attrs,
				From: e.From, To: e.To, Coins: e.Coins})
		}
	}
	return out, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// traceRe reads the human message out of one gno message-trace line:
//
//	0  github.com/gnolang/gno/gno.land/pkg/sdk/vm/errors.go:89 - package not found: gno.land/r/x
//
// The Data line of the same dump holds the error's type (for a wrapped error:
// "Data: vm.InvalidPkgPathError{abciError:vm.abciError{}}"), not its message, so
// the trace is the only place the reason appears.
var traceRe = regexp.MustCompile(`(?m)^\s*\d+\s+\S+:\d+ - (.*)$`)

// errorLine extracts the useful line of a VM query error. The node may send a
// bare message, or gno's "%#v" dump:
//
//	--= Error =--
//	Data: vm.InvalidPkgPathError{abciError:vm.abciError{}}
//	Msg Traces:
//	    0  .../errors.go:89 - package not found: gno.land/r/x
//	Stack Trace:
//	...
//	--= /Error =--
//
// firstLine would report only "--= Error =--", so callers could not tell a
// missing package from a render that really failed (the h_grant fixture and
// the red-team grant both watch a realm that may not exist on the base).
func errorLine(s string) string {
	if m := traceRe.FindStringSubmatch(s); m != nil {
		if v := strings.TrimSpace(m[1]); v != "" {
			return v
		}
	}
	lines := strings.Split(s, "\n")
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if v := strings.TrimSpace(strings.TrimPrefix(l, "Data: ")); strings.HasPrefix(l, "Data: ") && v != "" && v != "<nil>" {
			return v
		}
	}
	for _, l := range lines {
		l = strings.TrimSpace(l)
		switch l {
		case "", "--= Error =--", "--= /Error =--", "Msg Traces:", "Stack Trace:":
			continue
		}
		return l
	}
	return firstLine(s)
}

// Validators returns the consensus validator set as "address power" lines,
// sorted, so it can be diffed like a page.
func (c *Client) Validators() (string, error) {
	return c.validatorsAt(0)
}

// ValidatorsAt is Validators at a historical block height.
func (c *Client) ValidatorsAt(height int64) (string, error) {
	return c.validatorsAt(height)
}

func (c *Client) validatorsAt(height int64) (string, error) {
	var r struct {
		Validators []struct {
			Address string `json:"address"`
			Power   string `json:"voting_power"`
		} `json:"validators"`
	}
	params := map[string]any{}
	if height > 0 {
		params["height"] = strconv.FormatInt(height, 10)
	}
	if err := c.call("validators", params, &r); err != nil {
		return "", err
	}
	lines := make([]string, 0, len(r.Validators))
	for _, v := range r.Validators {
		lines = append(lines, v.Address+" power "+v.Power)
	}
	sortStrings(lines)
	return strings.Join(lines, "\n") + "\n", nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
