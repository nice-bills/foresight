package backtest

import (
	"strings"
	"testing"
)

func TestClass(t *testing.T) {
	cases := map[string]string{
		"out of gas in location: CPUCycles":                  "out-of-gas",
		"vesting locked coins error":                         "vesting-locked",
		"storage deposit processing encountered one or more": "storage-deposit",
		"access restricted: not moderator":                   "panic:access restricted: not moderator",
		"":                                                   "",
	}
	for in, want := range cases {
		if got := Class(in); got != want {
			t.Errorf("Class(%q) = %q, want %q", in, got, want)
		}
	}
	if Class("proposal 12 not found for g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp") != Class("proposal 7 not found for g12cs4cehujpffpjpywmkqj43m6u5ya53nj69sjz") {
		t.Fatal("numbers and addresses must not split classes")
	}
	// Numbers glued to letters count too: one bid transaction must not be its
	// own class just because it names a different 'ugnot' amount.
	a := Class("send at least 661438ugnot for the bid, got 612373ugnot")
	if b := Class("send at least 790570ugnot for the bid, got 750000ugnot"); a != b {
		t.Fatalf("bid amounts split the class: %q vs %q", a, b)
	}
	if c := Class("panic:[GNOSWAP-ROUTER-002] transaction expired"); c != Class("panic:[GNOSWAP-ROUTER-001] transaction expired") {
		t.Fatalf("error codes split the class: %q", c)
	}
}

func TestCompare(t *testing.T) {
	truth := []Result{
		{Hash: "a", Success: true},
		{Hash: "b", Error: "out of gas in location: X"},
		{Hash: "c", Error: "vesting locked coins error"},
		{Hash: "d", Error: "boom"},
		{Hash: "e", Success: true},
	}
	preds := []Result{
		{Hash: "a", Success: true},
		{Hash: "b", Error: "out of gas in location: Y"},
		{Hash: "c", Error: "insufficient coins error"},
		{Hash: "d", Success: true},
	}
	s := Compare(truth, preds)
	if s.Missing != 1 || s.TruePass != 1 || s.TrueFail != 2 || s.SameErrorClass != 1 || s.FalsePass != 1 {
		t.Fatalf("%+v", s)
	}
	md := s.Markdown()
	if !strings.Contains(md, "2 / 4") {
		t.Fatal(md)
	}
}

func TestDecodeCorpusLine(t *testing.T) {
	rs, err := Decode(strings.NewReader(`{"source":"indexer","height":26202,"hash":"x","success":false,"gas_used":9,"error":"access restricted"}` + "\n"))
	if err != nil || len(rs) != 1 || rs[0].Height != 26202 || rs[0].Error != "access restricted" {
		t.Fatalf("%v %+v", err, rs)
	}
}

// govdao.jsonl stores the hash as tx_hash and the outcome under result, and it
// must score without a conversion step.
func TestDecodeGovdaoLine(t *testing.T) {
	line := `{"seq":1,"kind":"proposal_create","height":36170,"tx_hash":"h1",` +
		`"result":{"success":false,"error":"max deposit not reached"}}`
	rs, err := Decode(strings.NewReader(line + "\n"))
	if err != nil || len(rs) != 1 {
		t.Fatalf("%v %+v", err, rs)
	}
	if rs[0].Hash != "h1" || rs[0].Success || rs[0].Error != "max deposit not reached" || rs[0].Height != 36170 {
		t.Fatalf("got %+v", rs[0])
	}
	// A top-level success must win over result (a prediction file has no result).
	line = `{"hash":"h2","success":true,"error":"","result":{"success":false,"error":"x"}}`
	rs, err = Decode(strings.NewReader(line + "\n"))
	if err != nil || len(rs) != 1 || !rs[0].Success || rs[0].Error != "" {
		t.Fatalf("%v %+v", err, rs)
	}
}
