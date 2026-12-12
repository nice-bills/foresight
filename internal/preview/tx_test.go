package preview

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nice-bills/foresight/internal/fork"
	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/touch"
)

const (
	testSigner = "g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul" // fs1 in data/local/keys
	testRealm  = "gno.land/r/moul/x/reaper/v0"
)

var testRealmAddr = touch.RealmAddress(testRealm)

var testTx = `{
  "msg": [{"@type": "/vm.m_call", "caller": "g1manfred47kzduec920z88wfr64ylksmdcedlf5",
    "send": "500ugnot", "max_deposit": "", "pkg_path": "` + testRealm + `",
    "func": "Post", "args": ["hi", "0"]}],
  "fee": {"gas_wanted": "5000", "gas_fee": "42ugnot"},
  "signatures": null, "memo": ""
}`

func TestLoadTxRewritesSender(t *testing.T) {
	spec, err := LoadTx([]byte(testTx), testSigner)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Senders) != 1 || spec.Senders[0] != "g1manfred47kzduec920z88wfr64ylksmdcedlf5" {
		t.Fatalf("senders %v", spec.Senders)
	}
	if len(spec.Msgs) != 1 || spec.Msgs[0].Caller != testSigner || spec.Msgs[0].PkgPath != testRealm {
		t.Fatalf("msgs %+v", spec.Msgs)
	}
	var tx struct {
		Msg        []map[string]any `json:"msg"`
		Fee        map[string]any   `json:"fee"`
		Signatures any              `json:"signatures"`
	}
	if err := json.Unmarshal(spec.Raw, &tx); err != nil {
		t.Fatal(err)
	}
	if tx.Msg[0]["caller"] != testSigner {
		t.Fatalf("caller not rewritten: %v", tx.Msg[0]["caller"])
	}
	if tx.Signatures != nil {
		t.Fatalf("mainnet signature kept: %v", tx.Signatures)
	}
	// The fee and gas limit are the signer's real cost and the chain's real
	// limit: both stay exactly as the file had them.
	if tx.Fee["gas_wanted"] != "5000" || tx.Fee["gas_fee"] != "42ugnot" {
		t.Fatalf("fee %v", tx.Fee)
	}
}

func TestLoadTxFillsMissingFee(t *testing.T) {
	raw := `{"msg":[{"@type":"/bank.MsgSend","from_address":"g1x","to_address":"g1y","amount":"1ugnot"}],"fee":{}}`
	spec, err := LoadTx([]byte(raw), testSigner)
	if err != nil {
		t.Fatal(err)
	}
	var tx struct {
		Fee map[string]any `json:"fee"`
	}
	if err := json.Unmarshal(spec.Raw, &tx); err != nil {
		t.Fatal(err)
	}
	// 1 ugnot per 1000 gas: the block gas price the fork replays, so CheckTx
	// does not reject the fill-in as underpaid.
	if tx.Fee["gas_wanted"] != "20000000" || tx.Fee["gas_fee"] != "20000ugnot" {
		t.Fatalf("fee %v", tx.Fee)
	}
}

func TestLoadTxAcceptsExportsEnvelope(t *testing.T) {
	raw := `{"tx":` + testTx + `,"metadata":{"timestamp":"1"}}`
	spec, err := LoadTx([]byte(raw), testSigner)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Msgs) != 1 || spec.Senders[0] == "" {
		t.Fatalf("%+v", spec)
	}
}

func TestLoadTxRejectsUnsupported(t *testing.T) {
	msgs := []struct{ name, raw string }{
		{"addpkg", `{"msg":[{"@type":"/vm.m_addpkg","creator":"g1x"}],"fee":{}}`},
		{"empty", `{"msg":[],"fee":{}}`},
		{"no type", `{"msg":[{}],"fee":{}}`},
		{"not a tx", `"hello"`},
	}
	for _, m := range msgs {
		if _, err := LoadTx([]byte(m.raw), testSigner); err == nil {
			t.Errorf("%s: accepted", m.name)
		}
	}
}

// The shipped examples must be real transactions the loader can prepare.
func TestLoadTxExamples(t *testing.T) {
	files, err := os.ReadDir("../../testdata/txs")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile("../../testdata/txs/" + f.Name())
		if err != nil {
			t.Fatal(err)
		}
		spec, err := LoadTx(raw, testSigner)
		if err != nil {
			t.Fatalf("%s: %v", f.Name(), err)
		}
		if len(spec.Msgs) == 0 || len(spec.Senders) == 0 {
			t.Fatalf("%s: no messages or no original sender: %+v", f.Name(), spec)
		}
		n++
	}
	if n < 2 {
		t.Fatalf("only %d example txs", n)
	}
}

func TestCallTx(t *testing.T) {
	raw, err := CallTx("gno.land/r/moul/x/reaper/v0,Post,hello,0", "100ugnot", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := LoadTx(raw, testSigner)
	if err != nil {
		t.Fatal(err)
	}
	m := spec.Msgs[0]
	if m.Type != "call" || m.PkgPath != testRealm || m.Caller != testSigner {
		t.Fatalf("%+v", m)
	}
	if len(spec.Senders) != 0 {
		t.Fatalf("convenience call invented a sender: %v", spec.Senders)
	}
	var tx struct {
		Msg []struct {
			Send string   `json:"send"`
			Args []string `json:"args"`
		} `json:"msg"`
	}
	json.Unmarshal(spec.Raw, &tx)
	if tx.Msg[0].Send != "100ugnot" || len(tx.Msg[0].Args) != 2 || tx.Msg[0].Args[0] != "hello" {
		t.Fatalf("call not preserved: %+v", tx.Msg[0])
	}
	if _, err := CallTx("onlyapath", "", 0, ""); err == nil {
		t.Fatal("bad -msg-call accepted")
	}
}

// CallTxArgs keeps each argument whole, so an argument containing a comma is
// not split into two (the MCP server passes arguments as separate strings).
func TestCallTxArgsKeepsCommas(t *testing.T) {
	raw, err := CallTxArgs(testRealm, "Post", []string{"a,b", "0"}, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := LoadTx(raw, testSigner)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Msgs) != 1 || len(spec.Msgs[0].Args) != 2 || spec.Msgs[0].Args[0] != "a,b" {
		t.Fatalf("args = %+v, want [a,b 0]", spec.Msgs)
	}
	if _, err := CallTxArgs("", "Post", nil, "", 0, ""); err == nil {
		t.Fatal("empty realm accepted")
	}
}

// --- fakes: the whole flow, no node and no keybase ---

type txState struct {
	accountMissing bool
	pages          map[string]string
	balances       map[string]int64
	validators     string
	number         uint64
	sequence       uint64
}

func (s *txState) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Method string            `json:"method"`
		Params map[string]string `json:"params"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	var result any
	switch req.Method {
	case "status":
		result = map[string]any{
			"node_info": map[string]any{"network": "fork"},
			"sync_info": map[string]any{"latest_block_height": "10"},
		}
	case "validators":
		v := stateFields(s.validators)
		if v == nil {
			v = []map[string]any{}
		}
		result = map[string]any{"validators": v}
	case "abci_query":
		data, _ := base64.StdEncoding.DecodeString(req.Params["data"])
		var out string
		switch {
		case req.Params["path"] == "vm/qrender":
			out = s.pages[string(data)]
		case strings.HasPrefix(req.Params["path"], "bank/balances/"):
			addr := strings.TrimPrefix(req.Params["path"], "bank/balances/")
			out = strconv.FormatInt(s.balances[addr], 10) + "ugnot"
		case strings.HasPrefix(req.Params["path"], "auth/accounts/"):
			if s.accountMissing {
				out = ""
			} else {
				out = fmt.Sprintf(`{"BaseAccount":{"account_number":"%d","sequence":"%d"}}`, s.number, s.sequence)
			}
		}
		result = map[string]any{"response": map[string]any{
			"ResponseBase": map[string]any{"Data": []byte(out)},
		}}
	}
	json.NewEncoder(w).Encode(map[string]any{"result": result})
}

// stateFields turns "g1old 60" style lines into the RPC's validator objects.
func stateFields(spec string) []map[string]any {
	var out []map[string]any
	for _, l := range strings.Split(spec, "\n") {
		f := strings.Fields(l)
		if len(f) != 2 {
			continue
		}
		out = append(out, map[string]any{"address": f[0], "voting_power": f[1]})
	}
	return out
}

type fakeFork struct {
	url            string
	resets, starts int
	stopped        bool
	ownErr         error
	checkedSince   int64
}

func (f *fakeFork) Reset() error              { f.resets++; return nil }
func (f *fakeFork) Start(time.Duration) error { f.starts++; return nil }
func (f *fakeFork) Stop()                     { f.stopped = true }
func (f *fakeFork) RPCURL() string            { return f.url }
func (f *fakeFork) CheckOwn(since int64) error {
	f.checkedSince = since
	return f.ownErr
}

type fakeSigner struct {
	state            *txState
	addr             string
	fail             bool
	err              string
	effect           func(*txState) // what the tx does to the fake chain
	number, sequence uint64
	txs              [][]byte
}

func (f *fakeSigner) Address(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("no key")
	}
	return f.addr, nil
}

func (f *fakeSigner) SignAndBroadcast(name, file string, number, sequence uint64) (fork.TxResult, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return fork.TxResult{}, err
	}
	f.txs = append(f.txs, raw)
	f.number, f.sequence = number, sequence
	if f.fail {
		return fork.TxResult{OK: false, Error: f.err, GasUsed: 3}, nil
	}
	// Apply the effect the chain would: the sender pays the send and the fee,
	// the realm receives the send, its page grows a line.
	var tx struct {
		Msg []struct {
			Send string `json:"send"`
		} `json:"msg"`
		Fee struct {
			GasFee string `json:"gas_fee"`
		} `json:"fee"`
	}
	if err := json.Unmarshal(raw, &tx); err != nil {
		return fork.TxResult{}, err
	}
	if f.effect != nil {
		f.effect(f.state)
		// height 0: the scripted effect models the state change only, so the
		// next-block wait does not spin on this fake's fixed height.
		return fork.TxResult{OK: true, GasUsed: 42}, nil
	}
	send := ugnot(tx.Msg[0].Send)
	f.state.balances[f.addr] -= send + ugnot(tx.Fee.GasFee)
	f.state.balances[testRealmAddr] += send
	f.state.pages[testRealm+":"] += "- note 1 by " + f.addr + "\n"
	return fork.TxResult{OK: true, GasUsed: 42, Events: []fork.Event{{Type: "GnoEvent", PkgPath: testRealm}}}, nil
}

func ugnot(s string) int64 {
	i := strings.Index(s, "ugnot")
	if i < 0 {
		return 0
	}
	n, _ := strconv.ParseInt(s[:i], 10, 64)
	return n
}

func newTxRunner(t *testing.T, signer *fakeSigner) (*TxRunner, *fakeFork, *txState) {
	t.Helper()
	state := &txState{
		pages:      map[string]string{testRealm + ":": "# Reaper\n\nEmpty.\n"},
		balances:   map[string]int64{testSigner: 1000, testRealmAddr: 0},
		validators: "g1old 60\n",
		number:     7,
		sequence:   3,
	}
	srv := httptest.NewServer(state)
	t.Cleanup(srv.Close)
	signer.state, signer.addr = state, testSigner
	chain := &fakeFork{url: srv.URL}
	r := &TxRunner{Node: chain, Keys: signer, Signer: "fs1", Rules: report.DefaultRules(1_000_000_000), Settle: time.Millisecond}
	return r, chain, state
}

func TestTxRunnerEndToEnd(t *testing.T) {
	signer := &fakeSigner{}
	r, chain, state := newTxRunner(t, signer)
	n, tm, err := r.Tx("Post a note", []byte(testTx))
	if err != nil {
		t.Fatal(err)
	}
	if !n.Outcome.Success || n.Outcome.GasUsed != 42 {
		t.Fatalf("outcome %+v", n.Outcome)
	}
	if chain.resets != 1 || chain.starts != 1 || !chain.stopped {
		t.Fatalf("fork lifecycle %+v", chain)
	}
	if signer.number != 7 || signer.sequence != 3 {
		t.Fatalf("signed with account %d/%d", signer.number, signer.sequence)
	}
	if len(signer.txs) != 1 || !strings.Contains(string(signer.txs[0]), `"caller":"`+testSigner+`"`) {
		t.Fatalf("tx file not rewritten: %s", signer.txs)
	}
	if !strings.Contains(string(signer.txs[0]), `"gas_wanted":"5000"`) || !strings.Contains(string(signer.txs[0]), `"gas_fee":"42ugnot"`) {
		t.Fatalf("tx file fee changed: %s", signer.txs[0])
	}
	if got := len(n.Pages); got != 1 || n.Pages[0].Key != testRealm+":" {
		t.Fatalf("pages %+v", n.Pages)
	}
	var mine, realm bool
	for _, c := range n.Balances {
		switch c.Address {
		case testSigner:
			mine = c.Delta == -542 // 500 sent + 42 fee
		case testRealmAddr:
			realm = c.Delta == 500
		}
	}
	if !mine || !realm {
		t.Fatalf("balances %+v", n.Balances)
	}
	if state.balances[testSigner] != 458 {
		t.Fatalf("state not updated: %d", state.balances[testSigner])
	}
	md := n.Markdown()
	for _, want := range []string{"stand-in key fs1", testSigner, "Signed on the fork as a stand-in", "-542", "note 1 by " + testSigner} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
	if tm.Total <= 0 {
		t.Errorf("timings not recorded: %+v", tm)
	}
}

func TestTxRunnerReportsFailure(t *testing.T) {
	signer := &fakeSigner{fail: true, err: "out of gas"}
	r, _, _ := newTxRunner(t, signer)
	n, _, err := r.Tx("doomed", []byte(testTx))
	if err != nil {
		t.Fatal(err)
	}
	if n.Outcome.Success || !strings.Contains(n.Markdown(), "FAILS") || !strings.Contains(n.Markdown(), "out of gas") {
		t.Fatalf("failure not reported:\n%s", n.Markdown())
	}
	if len(n.Pages) != 0 || len(n.Balances) != 0 {
		t.Fatalf("a failed tx changed state: %+v %+v", n.Pages, n.Balances)
	}
}

// S6: the tx path re-checks node ownership before the after snapshot too.
func TestTxRunnerRechecksTheNodeBeforeAfter(t *testing.T) {
	signer := &fakeSigner{}
	r, chain, _ := newTxRunner(t, signer)
	chain.ownErr = errors.New("another node took the port")
	_, _, err := r.Tx("x", []byte(testTx))
	if err == nil || !strings.Contains(err.Error(), "another node took the port") {
		t.Fatalf("err = %v", err)
	}
	if chain.checkedSince == 0 {
		t.Fatal("CheckOwn was not called before the after snapshot")
	}
}

// The base may predate the stand-in key: say what to do, not "account not on
// this chain" with no context (B5).
func TestTxRunnerUnfundedStandIn(t *testing.T) {
	signer := &fakeSigner{}
	r, _, state := newTxRunner(t, signer)
	state.accountMissing = true
	_, _, err := r.Tx("x", []byte(testTx))
	if err == nil || !strings.Contains(err.Error(), "fund it in genesis") ||
		!strings.Contains(err.Error(), "standin_key.sh") {
		t.Fatalf("err = %v", err)
	}
}

func TestTxRunnerNoSigner(t *testing.T) {
	r := &TxRunner{Node: &fakeFork{}, Keys: &fakeSigner{}, Rules: nil}
	if _, _, err := r.Tx("x", []byte(testTx)); err == nil {
		t.Fatal("signed without a key")
	}
}

// S7: a -msg-call that executes a proposal must watch what a proposal preview
// watches (the consensus validator set and the member store) and must not call
// a "succeeded but GovDAO did nothing" transaction a clean success.
func TestTxRunnerExecuteProposalSeesValidatorsAndStatus(t *testing.T) {
	signer := &fakeSigner{}
	r, _, state := newTxRunner(t, signer)
	state.validators = "g1old 60\n"
	state.pages["gno.land/r/gov/dao:5"] = "### Stats\n\n- **Proposal is open for votes**\n"
	signer.effect = func(s *txState) {
		// ExecuteProposal returns false: the tx succeeds, the validator set is
		// untouched and the proposal stays open.
	}
	raw, err := CallTx("gno.land/r/gov/dao,ExecuteProposal,5", "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	n, _, err := r.Tx("execute #5", raw)
	if err != nil {
		t.Fatal(err)
	}
	if n.Outcome.Success {
		t.Fatalf("a no-op ExecuteProposal reported success: %+v", n.Outcome)
	}
	if !strings.Contains(n.Outcome.Error, "still open for votes") {
		t.Fatalf("outcome %+v", n.Outcome)
	}
	// S1: the correction must run before the rules, or the note prints
	// "FAILS" with no fails flag and the digest hashes the wrong outcome.
	var fails bool
	for _, f := range n.Flags {
		if f.Rule == "fails" {
			fails = true
		}
	}
	if !fails {
		t.Fatalf("no fails flag on an unexecuted proposal: %+v", n.Flags)
	}
	if strings.Contains(n.Markdown(), "Result: succeeds") {
		t.Fatalf("markdown still says the call succeeds:\n%s", n.Markdown())
	}
	// An unreadable page is "unknown", not success, as in the proposal path.
	state.pages["gno.land/r/gov/dao:5"] = "### Stats\n\n- a shape this code cannot read\n"
	n, _, err = r.Tx("execute #5", raw)
	if err != nil {
		t.Fatal(err)
	}
	if n.Outcome.Success || !strings.Contains(n.Outcome.Error, "cannot tell whether the proposal executed") {
		t.Fatalf("unreadable page reported as %+v", n.Outcome)
	}
	// A REPLACED page is an executed implementation swap: success, but the
	// swap itself is HIGH (S9), and it must not be read as an unknown failure.
	state.pages["gno.land/r/gov/dao:5"] = "# not available\n\nThis proposal was not created by the current govDAO implementation.\n"
	n, _, err = r.Tx("execute #5", raw)
	if err != nil {
		t.Fatal(err)
	}
	if !n.Outcome.Success || !hasFlag(n, "dao-impl-replaced") {
		t.Fatalf("implementation swap: %+v %+v", n.Outcome, n.Flags)
	}
	// A real execution changes the validator set, and the note shows it.
	state.pages["gno.land/r/gov/dao:5"] = "### Stats\n\n- **PROPOSAL HAS BEEN ACCEPTED**\n"
	signer.effect = func(s *txState) {
		s.validators = "g1old 1\n"
	}
	n, _, err = r.Tx("execute #5", raw)
	if err != nil {
		t.Fatal(err)
	}
	if !n.Outcome.Success {
		t.Fatalf("an executed proposal failed: %+v", n.Outcome)
	}
	var diff bool
	for _, p := range n.Pages {
		if p.Key == ValidatorsKey && strings.Contains(p.Unified, "+ g1old power 1") {
			diff = true
		}
	}
	if !diff {
		t.Fatalf("validator change missing from the note:\n%s", n.Markdown())
	}
}

// S7: the tx snapshot scope must be the proposal preview's: the consensus
// validator set, the member store's public page and the page of any proposal
// the transaction executes. These are not renders of the call target, so the
// touch plan alone never names them.
func TestTxPagesCoverProposalScope(t *testing.T) {
	msgs := []touch.Msg{{Type: "call", PkgPath: "gno.land/r/gov/dao", Func: "ExecuteProposal", Args: []string{"5"}}}
	pages := txPages(touch.For(msgs).Pages, msgs)
	want := map[string]bool{ValidatorsKey: false, memberStorePg: false, "gno.land/r/gov/dao:5": false}
	for _, p := range pages {
		if _, ok := want[p]; ok {
			want[p] = true
		}
	}
	for k, ok := range want {
		if !ok {
			t.Fatalf("scope misses %q: %v", k, pages)
		}
	}
	// A plain call does not get a proposal page invented for it.
	if got := txPages([]string{"x:"}, []touch.Msg{{Type: "call", PkgPath: testRealm, Func: "Post"}}); len(got) != 3 {
		t.Fatalf("plain call pages %v", got)
	}
}

// S7: -warm must work for -tx as it does for -proposal: the pre-started node is
// used as is, with no reset and no start.
func TestTxRunnerWarmSkipsNodeLifecycle(t *testing.T) {
	signer := &fakeSigner{}
	state := &txState{
		pages:      map[string]string{testRealm + ":": "# Reaper\n\nEmpty.\n"},
		balances:   map[string]int64{testSigner: 1000},
		validators: "g1old 60\n",
		number:     7,
		sequence:   3,
	}
	srv := httptest.NewServer(state)
	t.Cleanup(srv.Close)
	signer.state, signer.addr = state, testSigner
	r := &TxRunner{
		Node: nil, // any Reset/Start would panic
		Warm: fakeWarm{url: srv.URL, remote: strings.TrimPrefix(srv.URL, "http://")},
		Keys: signer, Signer: "fsuser", Settle: time.Millisecond,
	}
	_, tm, err := r.Tx("Post a note", []byte(testTx))
	if err != nil {
		t.Fatal(err)
	}
	if !tm.Warm || tm.Reset != 0 || tm.NodeUp != 0 {
		t.Fatalf("warm timings not reported: %+v", tm)
	}
	if !strings.Contains(tm.TxString(), "warm") {
		t.Fatalf("timings string does not say warm: %s", tm.TxString())
	}
}
