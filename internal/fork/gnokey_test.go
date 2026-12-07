package fork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const okOut = `Enter password.
proposal id: 000000z

OK!
GAS WANTED: 200000000
GAS USED:   33363318
HEIGHT:     1910639
EVENTS:     [{"type":"ProposalCreated","attrs":[{"key":"id","value":"31"}],"pkg_path":"gno.land/r/gov/dao"},{"bytes_delta":3360,"fee_delta":{"denom":"ugnot","amount":336000},"pkg_path":"gno.land/r/gov/dao"}]
INFO:       
`

const failOut = `Enter password.
GAS WANTED: 100000000
GAS USED:   12493294
HEIGHT:     0
EVENTS:     []
TX HASH:    
--= Error =--
Data: already voted on proposal
Msg Traces:
Data: errors.FmtError{format:"already voted on proposal", args:[]interface {}(nil)}
`

func TestParseOK(t *testing.T) {
	r := ParseGnokey(okOut)
	if !r.OK || r.GasUsed != 33363318 || r.Height != 1910639 || len(r.Events) != 2 {
		t.Fatalf("%+v", r)
	}
	if r.Events[0].Attr("id") != "31" || r.Output != "proposal id: 000000z" {
		t.Fatalf("%+v", r)
	}
}

func TestParseFail(t *testing.T) {
	r := ParseGnokey(failOut)
	if r.OK || r.Error != "already voted on proposal" {
		t.Fatalf("%+v", r)
	}
}

// A transaction that fails must not turn into a success because its error
// text (or a MsgRun printout echoed into it) contains a line starting "OK!".
func TestParseFailWithOKInErrorText(t *testing.T) {
	out := `GAS WANTED: 100000000
GAS USED:   12493294
HEIGHT:     0
EVENTS:     []
TX HASH:    
--= Error =--
Data: execution refused
Msg Traces:
    0  github.com/gnolang/gno/tm2/pkg/sdk/baseapp.go:1 - logged:
OK!
`
	r := ParseGnokey(out)
	if r.OK {
		t.Fatalf("failed tx parsed as OK: %+v", r)
	}
	if r.Error != "execution refused" {
		t.Fatalf("error = %q", r.Error)
	}
}

// gnokey's own marker comes after whatever the transaction printed. A printed
// line containing "OK!" must not truncate the output.
func TestParseOutputWithOKInside(t *testing.T) {
	out := `Enter password.
check OK! then continue
second line
OK!
GAS WANTED: 10
GAS USED:   5
HEIGHT:     2
EVENTS:     []
`
	r := ParseGnokey(out)
	if !r.OK {
		t.Fatalf("not OK: %+v", r)
	}
	if r.Output != "check OK! then continue\nsecond line" {
		t.Fatalf("output = %q", r.Output)
	}
}

// A transaction that prints a bare "OK!" line keeps it.
func TestParseOutputBareOKLine(t *testing.T) {
	out := "Enter password.\nOK!\nOK!\nGAS WANTED: 10\nGAS USED: 5\nHEIGHT: 2\nEVENTS: []\n"
	r := ParseGnokey(out)
	if !r.OK || r.Output != "OK!" {
		t.Fatalf("%+v", r)
	}
}

// An empty first Data line used to fall through to the last line of the stack
// trace, so the note blamed a random .go frame. The next Data line is the real
// message.
func TestParseEmptyDataUsesRealMessage(t *testing.T) {
	out := `GAS WANTED: 1
GAS USED:   1
HEIGHT:     0
EVENTS:     []
TX HASH:    
--= Error =--
Data: 
Msg Traces:
    0  github.com/gnolang/gno/tm2/pkg/sdk/baseapp.go:1 - VM panic
Data: errors.FmtError{format:"insufficient coins", args:[]interface {}(nil)}
Stack Trace:
    0  github.com/gnolang/gno/tm2/pkg/errors/errors.go:88
    1  github.com/gnolang/gno/tm2/pkg/sdk/baseapp.go:1057
`
	r := ParseGnokey(out)
	if r.OK {
		t.Fatalf("parsed as OK: %+v", r)
	}
	if !strings.Contains(r.Error, "insufficient coins") {
		t.Fatalf("error = %q, want the real message, not a stack frame", r.Error)
	}
}

// A failure with no readable error block still yields something to print.
func TestParseNoErrorBlock(t *testing.T) {
	r := ParseGnokey("check transaction failed: log:boom\n")
	if r.OK || !strings.Contains(r.Error, "check transaction failed") {
		t.Fatalf("%+v", r)
	}
	if ParseGnokey("").Error != noErrorText {
		t.Fatalf("empty output: %+v", ParseGnokey(""))
	}
}

// Missing EVENTS (the node sent none) must not stop gas/height parsing, and
// must leave Events empty so callers fall back to their snapshot plan.
func TestParseMissingEvents(t *testing.T) {
	out := "OK!\nGAS WANTED: 10\nGAS USED:   7\nHEIGHT:     12\nINFO:       \n"
	r := ParseGnokey(out)
	if !r.OK || r.GasUsed != 7 || r.Height != 12 || r.Events != nil {
		t.Fatalf("%+v", r)
	}
}

// A multi-message transaction reports one aggregate EVENTS line and one error.
func TestParseMultiMsgEvents(t *testing.T) {
	out := `GAS WANTED: 10
GAS USED:   8
HEIGHT:     0
EVENTS:     [{"type":"coin_spent","attrs":[{"key":"spender","value":"g1a"}],"pkg_path":""},{"type":"storage","pkg_path":"gno.land/r/a"},{"type":"storage","pkg_path":"gno.land/r/b","bytes_delta":9}]
TX HASH:    
--= Error =--
Data: deliver transaction failed: log:msg:0,success:true,log:,events:[]
Msg Traces:
    0  baseapp.go:1 - deliver transaction failed
`
	r := ParseGnokey(out)
	if r.OK || r.GasUsed != 8 || len(r.Events) != 3 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.Error, "deliver transaction failed") {
		t.Fatalf("error = %q", r.Error)
	}
}

// gnokey on a CRLF terminal writes \r\n; the markers are still recognised.
func TestParseCRLF(t *testing.T) {
	out := strings.ReplaceAll(okOut, "\n", "\r\n")
	r := ParseGnokey(out)
	if !r.OK || r.GasUsed != 33363318 || len(r.Events) != 2 {
		t.Fatalf("%+v", r)
	}
	if r.Output != "proposal id: 000000z" {
		t.Fatalf("output = %q", r.Output)
	}
}

// Not being able to start gnokey is a harness failure, not a transaction that
// failed silently.
func TestKeysMissingBinary(t *testing.T) {
	k := Keys{Bin: filepath.Join(t.TempDir(), "no-such-gnokey"), Home: t.TempDir()}
	r := k.Call("fs1", "gno.land/r/gov/dao", "ExecuteProposal", "1")
	if r.OK || !strings.Contains(r.Error, "no-such-gnokey") {
		t.Fatalf("%+v", r)
	}
}

func TestParseKeyList(t *testing.T) {
	out := `0. fs1 (local) - addr: g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul pub: gpub1... mn: seed
1. fs2 (local) - addr: g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp pub: gpub1... mn: seed
`
	got, err := ParseKeyList(out, "fs2")
	if err != nil || got != "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp" {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := ParseKeyList(out, "fs9"); err == nil {
		t.Fatal("missing key must error")
	}
	// A key name that is a prefix of another is not a match.
	if _, err := ParseKeyList(out, "fs"); err == nil {
		t.Fatal("prefix must not match")
	}
}

// The command plumbing (flags and argument order) is pinned with a fake
// gnokey that records its argv and prints a success block.
func TestKeysCommandPlumbing(t *testing.T) {
	dir := t.TempDir()
	argv := filepath.Join(dir, "argv")
	bin := filepath.Join(dir, "gnokey")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + argv + "\n" +
		"printf 'OK!\\nGAS WANTED: 1\\nGAS USED:   1\\nHEIGHT:     5\\nEVENTS:     []\\n'\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	k := Keys{Bin: bin, Home: dir, ChainID: "gnoland-1", Remote: "127.0.0.1:26657"}

	cases := []struct {
		name string
		run  func() TxResult
		want []string
	}{
		{"run", func() TxResult { return k.Run("fs1", "main.gno") },
			[]string{"maketx run", "-gas-wanted 200000000", "-chainid gnoland-1", "fs1 main.gno"}},
		{"call", func() TxResult { return k.Call("fs1", "gno.land/r/gov/dao", "ExecuteProposal", "31") },
			[]string{"maketx call", "-pkgpath gno.land/r/gov/dao", "-func ExecuteProposal", "-args 31", "fs1"}},
		{"addpkg", func() TxResult { return k.AddPkg("fs1", "/src", "gno.land/r/x") },
			[]string{"maketx addpkg", "-pkgdir /src", "-pkgpath gno.land/r/x", "fs1"}},
		{"enablepkg", func() TxResult { return k.EnablePkg("fs1", "/src", "gno.land/r/x", 42) },
			[]string{"maketx enablepkg", "-pkg-height 42", "-pkgpath gno.land/r/x", "fs1"}},
	}
	for _, c := range cases {
		if r := c.run(); !r.OK {
			t.Fatalf("%s: %+v", c.name, r)
		}
	}
	b, err := os.ReadFile(argv)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != len(cases) {
		t.Fatalf("recorded %d calls, want %d: %v", len(lines), len(cases), lines)
	}
	for i, c := range cases {
		for _, w := range c.want {
			if !strings.Contains(lines[i], w) {
				t.Fatalf("%s: argv %q missing %q", c.name, lines[i], w)
			}
		}
	}
}

// Address reads `gnokey list` and finds the key's g1 address.
func TestKeysAddress(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "gnokey")
	script := "#!/bin/sh\ncat <<'LIST'\n0. fs1 (local) - addr: g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul pub: gpub1 mn: seed\n1. fs2 (local) - addr: g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp pub: gpub1 mn: seed\nLIST\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	k := Keys{Bin: bin, Home: dir}
	addr, err := k.Address("fs2")
	if err != nil || addr != "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp" {
		t.Fatalf("%q %v", addr, err)
	}
	if _, err := k.Address("missing"); err == nil || !strings.Contains(err.Error(), dir) {
		t.Fatalf("error must name the home: %v", err)
	}
}

// A block whose Data lines are all empty or <nil> must not fall through to a
// stack frame.
func TestParseEmptyAndNilData(t *testing.T) {
	out := `GAS USED: 1
HEIGHT: 0
--= Error =--
Data: 
Data: <nil>
Msg Traces:
Stack Trace:
    0  errors.go:88
`
	r := ParseGnokey(out)
	if r.OK || r.Error != noErrorText {
		t.Fatalf("%+v", r)
	}
}

// No block and only header lines: still a printable answer.
func TestParseHeaderOnlyFailure(t *testing.T) {
	r := ParseGnokey("Enter password.\nGAS USED: 1\nHEIGHT: 0\nEVENTS: []\nTX HASH:\n")
	if r.OK || r.Error != noErrorText {
		t.Fatalf("%+v", r)
	}
}
