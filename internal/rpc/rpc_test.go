package rpc

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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

func TestQueryError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"response": map[string]any{
			"ResponseBase": map[string]any{
				"Data":  []byte(""),
				"Error": json.RawMessage(`{"@type":"/vm.Error","msg":"no such package"}`),
				"Log":   "no such package\nstack",
			},
		}}})
	}))
	defer srv.Close()
	_, err := New(srv.URL).Render("gno.land/r/missing", "")
	if err == nil || !strings.Contains(err.Error(), "no such package") {
		t.Fatalf("err %v", err)
	}
}

// The data field of an abci_query is base64 in the wire format; this pins the
// shape the other tests rely on rather than relying on net/http by accident.
func TestQueryEncodesData(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params map[string]string `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		b, _ := base64.StdEncoding.DecodeString(req.Params["data"])
		got = string(b)
		json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"response": map[string]any{
			"ResponseBase": map[string]any{"Data": []byte("ok")},
		}}})
	}))
	defer srv.Close()
	if _, err := New(srv.URL).Query("vm/qrender", "gno.land/r/x:"); err != nil {
		t.Fatal(err)
	}
	if got != "gno.land/r/x:" {
		t.Fatalf("query data %q", got)
	}
}
