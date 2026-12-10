package shadow

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/watch"
)

// probeServer answers abci_query with the data map for path at height. A nil
// value means the node pruned that height (empty Data, no error).
func probeServer(t *testing.T, data map[string]string) *rpc.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		path, _ := req.Params["path"].(string)
		json.NewEncoder(w).Encode(map[string]any{
			"result": map[string]any{"response": map[string]any{
				"ResponseBase": map[string]any{"Data": []byte(data[path])},
			}},
		})
	}))
	t.Cleanup(srv.Close)
	return rpc.New(srv.URL)
}

// A pruned height answers empty data, not an error; the probe must not believe
// it just because the query "succeeded".
func TestHasHistory(t *testing.T) {
	pruned := NewRPCChain(probeServer(t, map[string]string{}))
	if ok, err := pruned.HasHistory(1000); err != nil || ok {
		t.Fatalf("pruned height claimed available: %v %v", ok, err)
	}
	// One of the probes being unset is normal (a key can be absent); a valid
	// JSON value on any probe proves the height is served.
	live := NewRPCChain(probeServer(t, map[string]string{
		"params/node:p:halt_height":  "",
		"params/vm:p:run_submitters": `["g1aeddlftlfk27ret5rf750d7w5dume3kcsm8r8m"]`,
	}))
	if ok, err := live.HasHistory(1700000); err != nil || !ok {
		t.Fatalf("served height called pruned: %v %v", ok, err)
	}
	// A JSON string is the other shape the params module stores.
	str := NewRPCChain(probeServer(t, map[string]string{"params/node:p:halt_height": `"1651500"`}))
	if ok, _ := str.HasHistory(1500000); !ok {
		t.Fatal("quoted param value not recognised")
	}
}

// StatusAt reads the proposal page through the same parser a preview uses.
func TestStatusAt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := "## Prop #7\n\n### Stats\n\n- **PROPOSAL HAS BEEN ACCEPTED**\n"
		json.NewEncoder(w).Encode(map[string]any{
			"result": map[string]any{"response": map[string]any{
				"ResponseBase": map[string]any{"Data": []byte(page)},
			}},
		})
	}))
	defer srv.Close()
	if got := StatusAt(rpc.New(srv.URL), 7, 0); got != "ACCEPTED" {
		t.Fatalf("status %q", got)
	}
}

// mainnetPageKey maps only the numeric GovDAO proposal page; render paths and
// other realms are left alone.
func TestMainnetPageKey(t *testing.T) {
	cases := map[string]string{
		"gno.land/r/gov/dao:31":              "gno.land/r/gov/dao:16",
		"gno.land/r/gov/dao:31/votes":        "gno.land/r/gov/dao:31/votes",
		"gno.land/r/gov/dao:":                "gno.land/r/gov/dao:",
		"gno.land/r/gov/dao/memberstore/v0:": "gno.land/r/gov/dao/memberstore/v0:",
	}
	for in, want := range cases {
		if got := mainnetPageKey(in, 16); got != want {
			t.Fatalf("%s -> %s, want %s", in, got, want)
		}
	}
	if !strings.Contains(realmHistoryReason, "vm/qrender") {
		t.Fatal("the unverifiable reason must say why")
	}
}

// Proposals #1 and #2 create, vote and execute inside one MsgRun: the execute
// is not a separate MsgCall, so the events of that transaction are the only way
// to name the proposal it executed.
func TestCreatedAndExecuted(t *testing.T) {
	run := watch.Tx{Messages: []watch.Message{{Value: watch.MessageValue{Package: &watch.Package{
		Files: []watch.File{{Body: "pid := dao.MustCreateProposal(cross(cur), r)\ndao.ExecuteProposal(cross(cur), pid)"}},
	}}}}}
	if !createdAndExecuted(run) {
		t.Fatal("create+execute run not recognised")
	}
	voteOnly := watch.Tx{Messages: []watch.Message{{Value: watch.MessageValue{Package: &watch.Package{
		Files: []watch.File{{Body: "pid := dao.MustCreateProposal(cross(cur), r)\ndao.MustVoteOnProposalSimple(cross(cur), pid, \"YES\")"}},
	}}}}}
	if createdAndExecuted(voteOnly) {
		t.Fatal("create+vote run called an execute")
	}
	evs := [][]rpc.Event{
		{},
		{{Type: "ProposalCreated", Attrs: []rpc.Attr{{Key: "id", Value: "1"}}}},
	}
	if got := proposalIDAt(evs, 1); got != 1 {
		t.Fatalf("id %d", got)
	}
	if got := proposalIDAt(evs, 5); got != -1 {
		t.Fatalf("out of range id %d", got)
	}
}

// A proposal can have a failed execute and a later successful retry. The
// success is the execution to score; a still-later failed retry must not
// replace it. An execute-only MsgRun is found from its ProposalExecuted event.
func TestExecutionsPrefersSuccessAndFindsExecuteOnlyRun(t *testing.T) {
	indexer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"getTransactions": []any{
			map[string]any{"block_height": 10, "index": 0, "hash": "failed", "success": false,
				"messages": []any{map[string]any{"typeUrl": "/vm.m_call", "value": map[string]any{
					"__typename": "MsgCall", "pkg_path": "gno.land/r/gov/dao", "func": "ExecuteProposal", "args": []string{"5"}}}}},
			map[string]any{"block_height": 12, "index": 0, "hash": "ok", "success": true,
				"messages": []any{map[string]any{"typeUrl": "/vm.m_call", "value": map[string]any{
					"__typename": "MsgCall", "pkg_path": "gno.land/r/gov/dao", "func": "ExecuteProposal", "args": []string{"5"}}}}},
			map[string]any{"block_height": 12, "index": 1, "hash": "failed-again", "success": false,
				"messages": []any{map[string]any{"typeUrl": "/vm.m_call", "value": map[string]any{
					"__typename": "MsgCall", "pkg_path": "gno.land/r/gov/dao", "func": "ExecuteProposal", "args": []string{"5"}}}}},
			map[string]any{"block_height": 15, "index": 2, "hash": "run", "success": true,
				"messages": []any{map[string]any{"typeUrl": "/vm.m_run", "value": map[string]any{
					"__typename": "MsgRun", "package": map[string]any{
						"files": []any{map[string]any{"body": "dao.ExecuteProposal(cur, 6)"}}}}}}},
		}}})
	}))
	defer indexer.Close()
	rpcsrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"jsonrpc":"2.0","result":{"results":{"deliver_tx":[
		 {"ResponseBase":{"Events":[]}},
		 {"ResponseBase":{"Events":[]}},
		 {"ResponseBase":{"Events":[{"type":"ProposalExecuted","attrs":[{"key":"id","value":"6"}]}]}}
		]}}}`))
	}))
	defer rpcsrv.Close()

	f := &ExecutionFinder{Indexer: watch.NewIndexer(indexer.URL), Client: rpc.New(rpcsrv.URL)}
	out, err := f.Executions(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if ex := out[5]; ex == nil || !ex.Success || ex.Hash != "ok" || ex.Height != 12 {
		t.Fatalf("#5: %+v", out[5])
	}
	if ex := out[6]; ex == nil || ex.Index != 2 || ex.Height != 15 {
		t.Fatalf("execute-only run: %+v", out[6])
	}
}

// Balance claims use the execute tx's own transfer events, including a coins
// string with more than one denom.
func TestLoadTransfers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"jsonrpc":"2.0","result":{"results":{"deliver_tx":[
		 {"ResponseBase":{"Events":[]}},
		 {"ResponseBase":{"Events":[{"type":"/bank.TransferEvent","from":"g1a","to":"g1b",
		   "coins":"1000ugnot,7gno.land/r/x.Token"}]}}
		]}}}`))
	}))
	defer srv.Close()
	f := &ExecutionFinder{Client: rpc.New(srv.URL)}
	ex := &Execution{ID: 9, Height: 20, Index: 1}
	if err := f.LoadTransfers(ex); err != nil {
		t.Fatal(err)
	}
	if !ex.TransfersKnown || len(ex.Transfers) != 2 {
		t.Fatalf("%+v", ex)
	}
	want := map[string]int64{"ugnot": 1000, "gno.land/r/x.Token": 7}
	for _, tr := range ex.Transfers {
		if tr.From != "g1a" || tr.To != "g1b" || want[tr.Denom] != tr.Amount {
			t.Fatalf("transfer %+v", tr)
		}
		delete(want, tr.Denom)
	}
}

// vm/qrender ignores the height, so StatusAt must not send one: a height that
// looks historical would be a lie about what was read (N3).
func TestStatusAtSendsNoHeight(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params map[string]any `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		got = req.Params
		page := "### Stats\n\n- **PROPOSAL HAS BEEN ACCEPTED**\n"
		json.NewEncoder(w).Encode(map[string]any{
			"result": map[string]any{"response": map[string]any{
				"ResponseBase": map[string]any{"Data": []byte(page)},
			}},
		})
	}))
	defer srv.Close()
	if st := StatusAt(rpc.New(srv.URL), 7, 123456); st != "ACCEPTED" {
		t.Fatalf("status %q", st)
	}
	if _, ok := got["height"]; ok {
		t.Fatalf("StatusAt sent a historical height: %v", got)
	}
}

// Older proposals live on later list pages; five pages left their status ""
// and made a creation-failure claim unverifiable (N4).
func TestHeadStatusesReadsLaterPages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params map[string]any `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		raw, _ := req.Params["data"].(string)
		decoded, _ := base64.StdEncoding.DecodeString(raw)
		text := ""
		switch string(decoded) {
		case watch.DAOPath + ":":
			text = listPage(20)
		case watch.DAOPath + ":?page=2":
			text = listPage(3)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"result": map[string]any{"response": map[string]any{
				"ResponseBase": map[string]any{"Data": []byte(text)},
			}},
		})
	}))
	defer srv.Close()
	st, _, err := HeadStatuses(rpc.New(srv.URL), maxStatusPages)
	if err != nil {
		t.Fatal(err)
	}
	if st[3] != "ACCEPTED" || st[20] != "ACCEPTED" {
		t.Fatalf("statuses: %v", st)
	}
}
