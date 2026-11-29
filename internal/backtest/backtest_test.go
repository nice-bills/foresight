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
