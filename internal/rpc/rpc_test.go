package rpc

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// node is a minimal JSON-RPC stand-in: handlers keyed by method.
func node(t *testing.T, handlers map[string]any) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		h, ok := handlers[req.Method]
		if !ok {
			json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "no method"}})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"result": h})
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL)
}

func queryResult(data, errText string) map[string]any {
	base := map[string]any{"Data": []byte(data)}
	if errText != "" {
		base["Error"] = errText
		base["Log"] = errText
	}
	return map[string]any{"response": map[string]any{"ResponseBase": base}}
}

// An empty Error field is not an error. Some nodes send "" rather than null,
// and treating it as one turned every successful render into a failure.
func TestQueryEmptyErrorIsSuccess(t *testing.T) {
	r := queryResult("hello", "")
	r["response"].(map[string]any)["ResponseBase"].(map[string]any)["Error"] = ""
	c := node(t, map[string]any{"abci_query": r})
	out, err := c.Render("gno.land/r/x", "")
	if err != nil || out != "hello" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestQueryError(t *testing.T) {
	c := node(t, map[string]any{"abci_query": queryResult("", "package not found: gno.land/r/x\nstack")})
	_, err := c.Render("gno.land/r/x", "")
	if err == nil || err.Error() != "package not found: gno.land/r/x" {
		t.Fatalf("%v", err)
	}
	if c.PackageLive("gno.land/r/x") {
		t.Fatal("a package that errors on qfile is not live")
	}
}

// The node's error Log is gno's "%#v" dump, whose first line is the banner
// "--= Error =--". Reporting that line would hide the error kind, so a
// "package not found" realm would fail the whole preview instead of being
// skipped as a page that does not exist yet.
func TestQueryErrorReadsDataLine(t *testing.T) {
	dump := "--= Error =--\nData: package not found: gno.land/r/x\nMsg Traces:\n    0  vm/keeper.go:2000\n--= /Error =--"
	c := node(t, map[string]any{"abci_query": queryResult("", dump)})
	_, err := c.Render("gno.land/r/x", "")
	if err == nil || err.Error() != "package not found: gno.land/r/x" {
		t.Fatalf("%v", err)
	}
}

// The real dump of a missing package puts the error's type on the Data line and
// the reason on the first message-trace line. That reason is what tells a
// caller the realm is simply absent.
func TestQueryErrorReadsTraceMessage(t *testing.T) {
	dump := "--= Error =--\nData: vm.InvalidPkgPathError{abciError:vm.abciError{}}\nMsg Traces:\n" +
		"    0  github.com/gnolang/gno/gno.land/pkg/sdk/vm/errors.go:89 - package not found: gno.land/r/x\n" +
		"Stack Trace:\n    0  tm2/pkg/errors/errors.go:93\n--= /Error =--"
	c := node(t, map[string]any{"abci_query": queryResult("", dump)})
	_, err := c.Render("gno.land/r/x", "")
	if err == nil || err.Error() != "package not found: gno.land/r/x" {
		t.Fatalf("%v", err)
	}
}

// Realm-issued denoms have a leading slash. Dropping it would merge them with
// a differently-named denom.
func TestBalancesRealmDenom(t *testing.T) {
	raw, _ := json.Marshal("5ugnot,3/gno.land/r/demo/gold:gld,2foo")
	c := node(t, map[string]any{"abci_query": queryResult(string(raw), "")})
	b, err := c.Balances("g1x")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"ugnot": 5, "/gno.land/r/demo/gold:gld": 3, "foo": 2}
	for k, v := range want {
		if b[k] != v {
			t.Fatalf("%q = %d, want %d (all %v)", k, b[k], v, b)
		}
	}
	if len(b) != len(want) {
		t.Fatalf("got %v", b)
	}
}

func TestBalancesEmpty(t *testing.T) {
	c := node(t, map[string]any{"abci_query": queryResult(`""`, "")})
	b, err := c.Balances("g1x")
	if err != nil || len(b) != 0 {
		t.Fatalf("%v %v", b, err)
	}
}

func TestHeightAndValidators(t *testing.T) {
	c := node(t, map[string]any{
		"status": map[string]any{
			"node_info": map[string]any{"network": "gnoland-1"},
			"sync_info": map[string]any{"latest_block_height": "42"},
		},
		"validators": map[string]any{"validators": []map[string]any{
			{"address": "g1b", "voting_power": "20"},
			{"address": "g1a", "voting_power": "60"},
		}},
	})
	h, chain, err := c.Height()
	if err != nil || h != 42 || chain != "gnoland-1" {
		t.Fatalf("%d %q %v", h, chain, err)
	}
	v, err := c.Validators()
	if err != nil {
		t.Fatal(err)
	}
	if v != "g1a power 60\ng1b power 20\n" {
		t.Fatalf("%q", v)
	}
}

func TestHeightBadNumber(t *testing.T) {
	c := node(t, map[string]any{"status": map[string]any{
		"sync_info": map[string]any{"latest_block_height": "soon"}}})
	if _, _, err := c.Height(); err == nil {
		t.Fatal("a non-numeric height must error")
	}
}

// The base64 in the request must carry the exact "pkg:path" string.
func TestRenderQueryEncoding(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params map[string]string `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		data, _ := base64.StdEncoding.DecodeString(req.Params["data"])
		got = req.Params["path"] + "|" + string(data)
		json.NewEncoder(w).Encode(map[string]any{"result": queryResult("ok", "")})
	}))
	defer srv.Close()
	if _, err := New(srv.URL).Render("gno.land/r/gov/dao", "31/votes"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "vm/qrender|gno.land/r/gov/dao:31/votes") {
		t.Fatalf("%q", got)
	}
}

// Eval is the read-only qeval the pseudo-pages use for state no realm renders
// (GovDAO's AllowedDAOs). The expression must carry the package prefix.
func TestEvalQueryEncoding(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params map[string]string `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		data, _ := base64.StdEncoding.DecodeString(req.Params["data"])
		got = req.Params["path"] + "|" + string(data)
		json.NewEncoder(w).Encode(map[string]any{"result": queryResult("ok", "")})
	}))
	defer srv.Close()
	if _, err := New(srv.URL).Eval("gno.land/r/gov/dao", "AllowedDAOs()"); err != nil {
		t.Fatal(err)
	}
	if got != "vm/qeval|gno.land/r/gov/dao.AllowedDAOs()" {
		t.Fatalf("%q", got)
	}
}

// A chain parameter is read through the abci params query, with the key in the
// path and no request data.
func TestParamPath(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params map[string]string `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		got = req.Params["path"] + "|" + req.Params["data"]
		json.NewEncoder(w).Encode(map[string]any{"result": queryResult(`"1651500"`, "")})
	}))
	defer srv.Close()
	v, err := New(srv.URL).Param("node:p:halt_height")
	if err != nil || v != `"1651500"` {
		t.Fatalf("%q %v", v, err)
	}
	if got != "params/node:p:halt_height|" {
		t.Fatalf("%q", got)
	}
}

// Params gives one stable line per key, says "(unset)" for a key the chain has
// no value for, and fails loudly on a key the node refuses (a typo must not
// look like an unset parameter).
func TestParams(t *testing.T) {
	values := map[string]string{"node:p:halt_height": `"1651500"`}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params map[string]string `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		key := strings.TrimPrefix(req.Params["path"], "params/")
		if key == "node:p:bad" {
			json.NewEncoder(w).Encode(map[string]any{"result": queryResult("", "params key not found")})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"result": queryResult(values[key], "")})
	}))
	defer srv.Close()
	c := New(srv.URL)
	got, err := c.Params([]string{"node:p:halt_height", "node:p:halt_min_version"})
	if err != nil {
		t.Fatal(err)
	}
	want := "node:p:halt_height = \"1651500\"\nnode:p:halt_min_version = (unset)\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if _, err := c.Params([]string{"node:p:bad"}); err == nil || !strings.Contains(err.Error(), "param node:p:bad") {
		t.Fatalf("%v", err)
	}
}

// A GovDAO value prints its whole object graph, including store references
// that move with unrelated state. EvalType keeps only the concrete type so the
// snapshot line is stable and an implementation upgrade is still visible.
func TestEvalType(t *testing.T) {
	cases := []struct{ out, want string }{
		{"(&(struct{(ref(01bbadbc880d9ffc6645ea541269a2c34207438b:68) gno.land/r/gov/dao/impl/v0.ProposalsStatuses),(&<nil> *gno.land/r/gov/dao/impl/v0.render)} gno.land/r/gov/dao/impl/v0.GovDAO) *gno.land/r/gov/dao/impl/v0.GovDAO)",
			"gno.land/r/gov/dao/impl/v0.GovDAO\n"},
		{"42", "42\n"},
		{"<nil>", "<nil>\n"},
	}
	for _, c := range cases {
		got, err := node(t, map[string]any{"abci_query": queryResult(c.out, "")}).EvalType("gno.land/r/gov/dao", "dao")
		if err != nil || got != c.want {
			t.Fatalf("%q: got %q %v, want %q", c.out, got, err, c.want)
		}
	}
	_, err := node(t, map[string]any{"abci_query": queryResult("", "boom")}).EvalType("gno.land/r/gov/dao", "dao")
	if err == nil {
		t.Fatal("a qeval error must propagate")
	}
}
func accountServer(reply string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"response": map[string]any{
			"ResponseBase": map[string]any{"Data": []byte(reply)},
		}}})
	}))
}

func TestAccount(t *testing.T) {
	cases := []struct {
		name, reply string
		number, seq uint64
		wantErr     bool
	}{
		{"amino strings", `{"BaseAccount":{"address":"g1x","coins":"1ugnot","public_key":null,"account_number":"468","sequence":"2"}}`, 468, 2, false},
		{"bare numbers", `{"BaseAccount":{"account_number":5,"sequence":0}}`, 5, 0, false},
		{"missing account", `null`, 0, 0, true},
		{"no base account", `{"@type":"/auths.Account"}`, 0, 0, true},
	}
	for _, c := range cases {
		srv := accountServer(c.reply)
		n, s, err := New(srv.URL).Account("g1x")
		srv.Close()
		if (err != nil) != c.wantErr {
			t.Fatalf("%s: err %v", c.name, err)
		}
		if !c.wantErr && (n != c.number || s != c.seq) {
			t.Fatalf("%s: got %d/%d want %d/%d", c.name, n, s, c.number, c.seq)
		}
	}
}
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

// Bank transfer events carry from/to/coins as top-level fields. Shadow scores
// balance claims from these, so the client must not drop them while decoding
// block_results.
func TestBlockEventsKeepsTransfers(t *testing.T) {
	const body = `{"jsonrpc":"2.0","result":{"results":{"deliver_tx":[
	 {"ResponseBase":{"Events":[{"@type":"/bank.TransferEvent","type":"/bank.TransferEvent",
	   "from":"g1a","to":"g1b","coins":"1000ugnot"}]}}
	]}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body))
	}))
	defer srv.Close()
	evs, err := New(srv.URL).BlockEvents(20)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 1 || len(evs[0]) != 1 {
		t.Fatalf("%+v", evs)
	}
	e := evs[0][0]
	if e.From != "g1a" || e.To != "g1b" || e.Coins != "1000ugnot" || e.Type != "/bank.TransferEvent" {
		t.Fatalf("%+v", e)
	}
}
