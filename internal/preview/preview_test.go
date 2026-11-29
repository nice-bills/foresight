package preview

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/touch"
)

const line = `{"tx":{"msg":[{"@type":"/vm.m_run","caller":"g1manfred47kzduec920z88wfr64ylksmdcedlf5","package":{"name":"main","path":"","files":[{"name":"x.gno","body":"package main\nimport valset \"gno.land/r/sys/validators/v0\"\nfunc main(cur realm){}"}]}}]}}`

func TestMsgsFromTx(t *testing.T) {
	ms, err := MsgsFromTx([]byte(line))
	if err != nil || len(ms) != 1 || ms[0].Type != "run" || len(ms[0].Files) != 1 {
		t.Fatalf("%v %+v", err, ms)
	}
	if ms[0].Caller != "g1manfred47kzduec920z88wfr64ylksmdcedlf5" {
		t.Fatal(ms[0].Caller)
	}
}

// fakeNode serves status, qrender and balances from a mutable state.
type fakeNode struct{ pages map[string]string }

func (f *fakeNode) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Method string            `json:"method"`
		Params map[string]string `json:"params"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	var result any
	switch req.Method {
	case "status":
		result = map[string]any{"node_info": map[string]any{"network": "fork"}, "sync_info": map[string]any{"latest_block_height": "10"}}
	case "abci_query":
		data, _ := base64.StdEncoding.DecodeString(req.Params["data"])
		out := ""
		if req.Params["path"] == "vm/qrender" {
			out = f.pages[string(data)]
		} else {
			out = `"5ugnot"`
		}
		result = map[string]any{"response": map[string]any{"ResponseBase": map[string]any{"Data": []byte(out)}}}
	}
	json.NewEncoder(w).Encode(map[string]any{"result": result})
}

type fakeExec struct{ node *fakeNode }

func (e fakeExec) Execute(ms []touch.Msg) (report.Outcome, error) {
	e.node.pages["gno.land/r/sys/validators/v2:"] = "- g1x power 60\n"
	return report.Outcome{Success: true, GasUsed: 7}, nil
}

func TestRunEndToEnd(t *testing.T) {
	node := &fakeNode{pages: map[string]string{"gno.land/r/sys/validators/v2:": "- g1x power 1\n"}}
	srv := httptest.NewServer(node)
	defer srv.Close()
	ms, _ := MsgsFromTx([]byte(line))
	p := &Preview{Node: rpc.New(srv.URL), Exec: fakeExec{node}, Rules: report.DefaultRules(1_000_000)}
	n, err := p.Run("Set power", ms)
	if err != nil {
		t.Fatal(err)
	}
	md := n.Markdown()
	if !strings.Contains(md, "power 60") || !strings.Contains(md, "validator set") {
		t.Fatal(md)
	}
}
