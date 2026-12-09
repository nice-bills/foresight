package rpc

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// captureNode returns a client whose server records the params of every call.
func captureNode(t *testing.T, reply func(method string, params map[string]any) any) (*Client, *[]map[string]any) {
	t.Helper()
	var calls []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		calls = append(calls, req.Params)
		json.NewEncoder(w).Encode(map[string]any{"result": reply(req.Method, req.Params), "error": nil})
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL), &calls
}

func TestQueryAtSendsHeight(t *testing.T) {
	c, calls := captureNode(t, func(string, map[string]any) any { return queryResult("page", "") })
	out, err := c.RenderAt("gno.land/r/x", "1", 1500000)
	if err != nil || out != "page" {
		t.Fatalf("%q %v", out, err)
	}
	if len(*calls) != 1 || (*calls)[0]["height"] != "1500000" {
		t.Fatalf("params: %+v", (*calls)[0])
	}
	// The head call must not grow a height: a node without history would then
	// answer the everyday query with an error.
	if _, err := c.Render("gno.land/r/x", "1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := (*calls)[1]["height"]; ok {
		t.Fatalf("head query sent a height: %+v", (*calls)[1])
	}
}

// Pruned history is answered with binary garbage, not an error. Treating that
// as a coin list would invent a balance (and then a balance change).
func TestBalancesAtRejectsGarbage(t *testing.T) {
	c, calls := captureNode(t, func(string, map[string]any) any {
		return queryResult(string([]byte{0xff, 0x00, 0x7f}), "")
	})
	if _, err := c.BalancesAt("g1x", 500000); err == nil {
		t.Fatal("garbage accepted as balances")
	}
	if (*calls)[0]["height"] != "500000" {
		t.Fatalf("params: %+v", (*calls)[0])
	}
	// A real empty answer is still empty, not an error.
	c2, _ := captureNode(t, func(string, map[string]any) any { return queryResult(`""`, "") })
	b, err := c2.BalancesAt("g1x", 1500000)
	if err != nil || len(b) != 0 {
		t.Fatalf("%v %v", b, err)
	}
}

func TestValidatorsAtSendsHeight(t *testing.T) {
	c, calls := captureNode(t, func(method string, _ map[string]any) any {
		if method != "validators" {
			t.Fatalf("method %s", method)
		}
		return map[string]any{"validators": []map[string]any{
			{"address": "g1b", "voting_power": "2"},
			{"address": "g1a", "voting_power": "1"},
		}}
	})
	out, err := c.ValidatorsAt(1700000)
	if err != nil {
		t.Fatal(err)
	}
	if out != "g1a power 1\ng1b power 2\n" {
		t.Fatalf("%q", out)
	}
	if (*calls)[0]["height"] != "1700000" {
		t.Fatalf("params: %+v", (*calls)[0])
	}
}

func TestParamsAt(t *testing.T) {
	c, calls := captureNode(t, func(_ string, p map[string]any) any {
		if p["path"] == "params/node:p:halt_height" {
			return queryResult(`"1651500"`, "")
		}
		return queryResult("", "")
	})
	out, err := c.ParamsAt([]string{"node:p:halt_height", "vm:p:run_submitters"}, 1500000)
	if err != nil {
		t.Fatal(err)
	}
	want := "node:p:halt_height = \"1651500\"\nvm:p:run_submitters = (unset)\n"
	if out != want {
		t.Fatalf("%q", out)
	}
	if (*calls)[0]["height"] != "1500000" {
		t.Fatalf("params: %+v", (*calls)[0])
	}
}

func TestPackageLiveAt(t *testing.T) {
	c, _ := captureNode(t, func(_ string, p map[string]any) any {
		switch p["path"] {
		case "vm/qfile":
			return queryResult("package main", "")
		}
		return queryResult("", "")
	})
	live, err := c.PackageLiveAt("gno.land/r/x", 1500000)
	if err != nil || !live {
		t.Fatalf("%v %v", live, err)
	}

	missing, _ := captureNode(t, func(string, map[string]any) any {
		return queryResult("", "--= Error =--\nData: vm.InvalidPkgPathError{}\nMsg Traces:\n    0  vm/errors.go:89 - package not found: gno.land/r/x\n")
	})
	live, err = missing.PackageLiveAt("gno.land/r/x", 1500000)
	if err != nil || live {
		t.Fatalf("missing package: %v %v", live, err)
	}

	broken, _ := captureNode(t, func(string, map[string]any) any {
		return queryResult("", "connection reset")
	})
	if _, err := broken.PackageLiveAt("gno.land/r/x", 1500000); err == nil {
		t.Fatal("a broken query reported the package absent")
	}
}
