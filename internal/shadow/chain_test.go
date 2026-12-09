package shadow

import (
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
