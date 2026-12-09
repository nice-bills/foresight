package preview

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/touch"
)

// PageAt must ask for the height, for a realm render and for a pseudo-page
// alike: shadow mode's whole "before" picture depends on it.
func TestPageAtSendsHeight(t *testing.T) {
	var calls []struct {
		Method string
		Params map[string]any
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		calls = append(calls, struct {
			Method string
			Params map[string]any
		}{req.Method, req.Params})
		var data []byte
		switch req.Method {
		case "abci_query":
			data = []byte("page at 1700000\n")
		case "validators":
			data = nil
		}
		res := map[string]any{"response": map[string]any{"ResponseBase": map[string]any{"Data": data}}}
		if req.Method == "validators" {
			res = map[string]any{"validators": []map[string]any{{"address": "g1a", "voting_power": "1"}}}
		}
		json.NewEncoder(w).Encode(map[string]any{"result": res})
	}))
	defer srv.Close()
	c := rpc.New(srv.URL)

	page, missing, err := PageAt(c, "gno.land/r/x:", 1700000)
	if err != nil || missing || page != "page at 1700000\n" {
		t.Fatalf("%q %v %v", page, missing, err)
	}
	if calls[0].Params["height"] != "1700000" {
		t.Fatalf("render params: %+v", calls[0].Params)
	}
	if _, _, err := PageAt(c, touch.ValidatorsKey, 1700000); err != nil {
		t.Fatal(err)
	}
	if calls[1].Method != "validators" || calls[1].Params["height"] != "1700000" {
		t.Fatalf("validators call: %+v", calls[1])
	}

	// Sanity: the request really carried the page path, so the test is not
	// passing on an empty query.
	raw, _ := calls[0].Params["data"].(string)
	b, _ := base64.StdEncoding.DecodeString(raw)
	if string(b) != "gno.land/r/x:" {
		t.Fatalf("data %q", b)
	}
}
