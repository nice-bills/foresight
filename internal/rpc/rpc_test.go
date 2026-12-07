package rpc

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBlockEvents(t *testing.T) {
	const body = `{"jsonrpc":"2.0","result":{"height":"10","results":{"deliver_tx":[
	 {"ResponseBase":{"Error":null,"Data":"","Events":[
	   {"@type":"/tm.Event","type":"ProposalCreated","attrs":[{"key":"id","value":"21"}],"pkg_path":"gno.land/r/gov/dao"},
	   {"@type":"/tm.StorageDepositEvent","attrs":[]}
	 ]}},
	 {"ResponseBase":{"Events":[]}}
	]}}}`
	var gotPath string
	var gotParams map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		gotPath, gotParams = req.Method, req.Params
		w.Write([]byte(body))
	}))
	defer srv.Close()

	evs, err := New(srv.URL).BlockEvents(10)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "block_results" || gotParams["height"] != "10" {
		t.Fatalf("%s %v", gotPath, gotParams)
	}
	if len(evs) != 2 || len(evs[0]) != 2 || len(evs[1]) != 0 {
		t.Fatalf("%+v", evs)
	}
	if evs[0][0].Type != "ProposalCreated" || evs[0][0].Attr("id") != "21" || evs[0][0].PkgPath != "gno.land/r/gov/dao" {
		t.Fatalf("%+v", evs[0][0])
	}
	if evs[0][0].Attr("missing") != "" {
		t.Fatal("Attr should return empty for a missing key")
	}
}

func TestBlockEventsOldShape(t *testing.T) {
	const body = `{"jsonrpc":"2.0","result":{"deliver_tx":[{"events":[{"type":"ProposalCreated","attrs":[{"key":"id","value":"4"}]}]}]}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body))
	}))
	defer srv.Close()
	evs, err := New(srv.URL).BlockEvents(1)
	if err != nil || len(evs) != 1 || len(evs[0]) != 1 || evs[0][0].Attr("id") != "4" {
		t.Fatalf("%v %+v", err, evs)
	}
}

func TestBlockEventsRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"jsonrpc":"2.0","error":{"message":"height too high","data":"x"}}`))
	}))
	defer srv.Close()
	_, err := New(srv.URL).BlockEvents(1)
	if err == nil || !strings.Contains(err.Error(), "height too high") {
		t.Fatalf("%v", err)
	}
}
