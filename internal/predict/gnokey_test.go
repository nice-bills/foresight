package predict

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixtures under testdata/gnokey were recorded from a local mainnet fork
// with `gnokey broadcast -dry-run`; they are outputs only, no keys.
func TestParseSimulation(t *testing.T) {
	tests := []struct {
		file      string
		ok        bool
		gasUsed   int64
		gasWanted int64
		errSub    string
		skip      string
	}{
		{
			file:      "success.txt",
			ok:        true,
			gasUsed:   623637,
			gasWanted: 686103,
		},
		{
			file:      "panic.txt",
			ok:        false,
			gasUsed:   9155426,
			gasWanted: 50000000,
			errSub:    "access restricted: not moderator",
		},
		{
			file:      "storage.txt",
			ok:        false,
			gasUsed:   4916655,
			gasWanted: 175628537,
			errSub:    "storage deposit processing encountered one or more errors",
		},
		{
			file:      "gnoswap.txt",
			ok:        false,
			gasUsed:   25766583,
			gasWanted: 293785670,
			errSub:    "[GNOSWAP-ROUTER-003] transaction expired",
		},
		{
			file:    "signature.txt",
			skip:    ReasonSignature,
			errSub:  "unauthorized error",
			gasUsed: 0,
		},
		{
			file:    "session.txt",
			skip:    "",
			errSub:  "unauthorized error",
			gasUsed: 745742,
		},
		{
			file: "noresult.txt",
			skip: ReasonUnreachable,
		},
		{
			file: "badbody.txt",
			skip: ReasonBadBody,
		},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			out, err := os.ReadFile(filepath.Join("testdata", "gnokey", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			v := ParseSimulation(string(out))
			if v.OK != tt.ok {
				t.Errorf("OK = %v, want %v (error %q)", v.OK, tt.ok, v.Error)
			}
			if v.GasUsed != tt.gasUsed {
				t.Errorf("GasUsed = %d, want %d", v.GasUsed, tt.gasUsed)
			}
			if tt.gasWanted != 0 && v.GasWanted != tt.gasWanted {
				t.Errorf("GasWanted = %d, want %d", v.GasWanted, tt.gasWanted)
			}
			if tt.errSub != "" && !strings.Contains(v.Error, tt.errSub) {
				t.Errorf("Error = %q, want it to contain %q", v.Error, tt.errSub)
			}
			if v.Skip != tt.skip {
				t.Errorf("Skip = %q, want %q (detail %q)", v.Skip, tt.skip, v.Detail)
			}
		})
	}
}

// A successful simulation must not be turned into a skip by the word "error"
// appearing in a realm's output printed before OK!.
func TestParseSimulationOKWins(t *testing.T) {
	out := "some realm printed: Error: harmless\nOK!\nGAS WANTED: 10\nGAS USED:   9\n"
	v := ParseSimulation(out)
	if !v.OK || v.Skip != "" || v.Error != "" {
		t.Fatalf("got %+v", v)
	}
}
