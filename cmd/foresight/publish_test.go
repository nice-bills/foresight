package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nice-bills/foresight/internal/report"
)

const testForkDigest = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"

func samplePublishNote() report.Note {
	return report.Note{
		Title:   "Set validator moul to voting power 1",
		Height:  1910654,
		Outcome: report.Outcome{Success: true, GasUsed: 28571120},
		Flags: []report.Flag{
			{Severity: report.High, Rule: "sensitive-realm", Message: "Changes the consensus validator set"},
		},
		Pages: []report.PageChange{{
			Key: "gno.land/r/sys/validators/v2:", Kind: "changed", Added: 1, Removed: 1,
			Unified: "- g1moul power 60\n+ g1moul power 1\n",
			Before:  "g1moul power 60\n",
			After:   "g1moul power 1\n",
		}},
	}
}

func samplePublishFlags() publishFlags {
	return publishFlags{
		note: "note.json", network: "gnoland-1", proposal: 31,
		forkDigest: testForkDigest, remote: "https://rpc.onyx.testnets.gno.land:443",
		chainID: "onyx-1", key: "foresight", home: "/keys", gnokey: "gnokey",
		gasFee: "100000ugnot", gasWanted: "20000000",
	}
}

// Every Publish argument is one -args pair, in realm order, and the key name
// is last. A body that starts with a dash must survive as data.
func TestPublishArgs(t *testing.T) {
	n := samplePublishNote()
	f := samplePublishFlags()
	call, err := publishMessage(f, noteJSON{Note: n})
	if err != nil {
		t.Fatal(err)
	}
	args := publishArgs(f, call)
	if len(args) < 30 {
		t.Fatalf("short args: %q", args)
	}
	if args[0] != "maketx" || args[1] != "call" || args[2] != "-pkgpath" || args[3] != report.NotesPkgPath {
		t.Fatalf("prefix: %q", args[:4])
	}
	if args[4] != "-func" || args[5] != report.NotesPublishFn {
		t.Fatalf("func: %q", args[4:6])
	}
	// 10 v1 realm arguments => 20 tokens after -func call.
	wantPages, err := report.EncodePages(n.Pages)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(args[6:26], " "), strings.Join([]string{
		"-args", "31",
		"-args", n.Title,
		"-args", "gnoland-1",
		"-args", "1910654",
		"-args", testForkDigest,
		"-args", "succeeds",
		"-args", "high: Changes the consensus validator set",
		"-args", n.SummaryMarkdown(),
		"-args", n.Digest(),
		"-args", wantPages,
	}, " "); got != want {
		t.Fatalf("realm args:\n got %q\nwant %q", got, want)
	}
	for _, want := range []string{"-broadcast", "-chainid", "onyx-1", "-remote", f.remote, "-insecure-password-stdin", "-home", "/keys"} {
		if !contains(args, want) {
			t.Fatalf("missing %q in %q", want, args)
		}
	}
	if args[len(args)-1] != "foresight" {
		t.Fatalf("key not last: %q", args[len(args)-1])
	}
	if contains(args, "-simulate") {
		t.Fatal("a broadcast carried -simulate")
	}
}

func TestPublishArgsSimulate(t *testing.T) {
	n := samplePublishNote()
	f := samplePublishFlags()
	f.simulate = true
	call, err := publishMessage(f, noteJSON{Note: n})
	if err != nil {
		t.Fatal(err)
	}
	args := publishArgs(f, call)
	if !contains(args, "-simulate") {
		t.Fatal("simulate missing")
	}
	if contains(args, "-broadcast") {
		t.Fatal("simulate carried -broadcast")
	}
}

// The flag overrides the digest in the note; without either, publish refuses.
func TestPublishMessageForkDigest(t *testing.T) {
	n := samplePublishNote()
	fromNote := strings.Repeat("a", 64)
	f := samplePublishFlags()
	f.forkDigest = ""
	call, err := publishMessage(f, noteJSON{Note: n, ForkDigest: fromNote})
	if err != nil {
		t.Fatal(err)
	}
	if call.Args[4] != fromNote {
		t.Fatalf("digest %q, want note's %q", call.Args[4], fromNote)
	}

	if _, err := publishMessage(f, noteJSON{Note: n}); err == nil || !strings.Contains(err.Error(), "fork digest") {
		t.Fatalf("missing digest accepted: %v", err)
	}

	f.forkDigest = strings.Repeat("b", 64)
	call, err = publishMessage(f, noteJSON{Note: n, ForkDigest: fromNote})
	if err != nil {
		t.Fatal(err)
	}
	if call.Args[4] != f.forkDigest {
		t.Fatalf("flag did not win: %q", call.Args[4])
	}
}

func TestPublishMessageRequiresProposalAndNetwork(t *testing.T) {
	n := samplePublishNote()
	f := samplePublishFlags()
	f.proposal = 0
	if _, err := publishMessage(f, noteJSON{Note: n}); err == nil || !strings.Contains(err.Error(), "proposal") {
		t.Fatalf("proposal 0: %v", err)
	}
	f = samplePublishFlags()
	f.network = " "
	if _, err := publishMessage(f, noteJSON{Note: n}); err == nil || !strings.Contains(err.Error(), "network") {
		t.Fatalf("empty network: %v", err)
	}
}

// A note JSON is what preview printed; editing the note after the preview
// must not pass as the same claim.
func TestLoadNoteVerifiesDigest(t *testing.T) {
	n := samplePublishNote()
	path := filepath.Join(t.TempDir(), "note.json")
	b, err := json.Marshal(noteOutput{Note: &n, Digest: n.Digest(), ForkDigest: testForkDigest})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := loadNote(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Note.Title != n.Title || got.ForkDigest != testForkDigest || got.Digest != n.Digest() {
		t.Fatalf("%+v", got)
	}

	n.Title = "edited after the preview"
	b, _ = json.Marshal(noteOutput{Note: &n, Digest: n.Digest()})
	b = bytes.Replace(b, []byte(n.Digest()), []byte(strings.Repeat("c", 64)), 1)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadNote(path); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("tampered note accepted: %v", err)
	}
}

func TestTxHash(t *testing.T) {
	// gnokey prints the hash as base64; the command reports hex so it can be
	// pasted into explorers and docs.
	out := "OK!\nGAS WANTED: 20000000\nGAS USED:   1\nHEIGHT:     7\nEVENTS:     []\nTX HASH:    4LGASGDSyZ8zQf1MNRJ3JiGR9P+bnJ4aA1TkHeQjheo=\n"
	if got := txHash(out); got != "e0b1804860d2c99f3341fd4c351277262191f4ff9b9c9e1a0354e41de42385ea" {
		t.Fatalf("hash %q", got)
	}
	if got := txHash("OK!\nGAS USED: 1\n"); got != "" {
		t.Fatalf("hash from no hash: %q", got)
	}
}

// publishCall hands the password to gnokey on stdin, never on its command
// line, and reports the hash from gnokey's output. The fake gnokey echoes
// its own argv and stdin, so this also proves every realm argument arrived.
func TestPublishCallStdinAndHash(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "argv")
	bin := filepath.Join(dir, "gnokey")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > " + logPath + "\n" +
		"read -r pw\n" +
		"printf 'password: %s\\n' \"$pw\"\n" +
		"printf 'OK!\\nGAS WANTED: 20000000\\nGAS USED: 1\\nHEIGHT: 9\\nEVENTS: []\\nTX HASH: e0b1804860d2c99f3341fd4c351277262191f4ff9b9c9e1a0354e41de42385ea\\n'\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	n := samplePublishNote()
	f := samplePublishFlags()
	f.gnokey = bin
	call, err := publishMessage(f, noteJSON{Note: n})
	if err != nil {
		t.Fatal(err)
	}
	out, err := publishCall(context.Background(), f, call, strings.NewReader("hunter2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := txHash(out); got != "e0b1804860d2c99f3341fd4c351277262191f4ff9b9c9e1a0354e41de42385ea" {
		t.Fatalf("hash %q", got)
	}
	argv, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	// The body is multi-line, so it spans lines in an argv dump; match it as
	// the value that follows its own -args flag.
	if !strings.Contains(string(argv), "\n-args\n"+n.SummaryMarkdown()+"\n") {
		t.Fatalf("body not found as its own -args value in %q", string(argv))
	}
}

func TestPublishRealmFlag(t *testing.T) {
	var parsed publishFlags
	fs := publishFlagSet(&parsed)
	if err := fs.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if parsed.realm != report.NotesPkgPath {
		t.Fatalf("default -realm = %q, want %q", parsed.realm, report.NotesPkgPath)
	}

	n := samplePublishNote()
	// Short alias "v0" and full v0 path both send 9 args with full Markdown.
	for _, realmArg := range []string{"v0", report.NotesPkgPathV0} {
		f := samplePublishFlags()
		f.realm = realmArg
		call, err := publishMessage(f, noteJSON{Note: n})
		if err != nil {
			t.Fatalf("realm %q: %v", realmArg, err)
		}
		if call.PkgPath != report.NotesPkgPathV0 || len(call.Args) != 9 {
			t.Fatalf("realm %q: got pkg=%q len=%d", realmArg, call.PkgPath, len(call.Args))
		}
		if call.Args[7] != n.Markdown() {
			t.Fatalf("realm %q: v0 body mismatch", realmArg)
		}
	}

	// Short alias "v1" targets v1 with 10 args.
	f := samplePublishFlags()
	f.realm = "v1"
	call, err := publishMessage(f, noteJSON{Note: n})
	if err != nil {
		t.Fatal(err)
	}
	if call.PkgPath != report.NotesPkgPath || len(call.Args) != 10 {
		t.Fatalf("v1 alias: got pkg=%q len=%d", call.PkgPath, len(call.Args))
	}

	// Invalid -realm is refused.
	f.realm = "not-a-realm"
	if _, err := publishMessage(f, noteJSON{Note: n}); err == nil || !strings.Contains(err.Error(), "invalid -realm") {
		t.Fatalf("expected invalid -realm error, got %v", err)
	}
}

func contains(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

func TestValidatePublishNetwork(t *testing.T) {
	cases := []struct {
		name     string
		network  string
		chainID  string
		remote   string
		override bool
		wantErr  string
	}{
		{
			name:    "documented testnet use (gnoland-1 note on onyx-1)",
			network: "gnoland-1",
			chainID: "onyx-1",
			remote:  "https://rpc.onyx.testnets.gno.land",
		},
		{
			name:    "onyx with explicit port",
			network: "gnoland-1",
			chainID: "onyx-1",
			remote:  "https://rpc.onyx.testnets.gno.land:443",
		},
		{
			name:    "onyx subdomain host",
			network: "onyx-1",
			chainID: "onyx-1",
			remote:  "https://rpc2.onyx.testnets.gno.land",
		},
		{
			name:    "mainnet gnoland-1 on rpc.gno.land",
			network: "gnoland-1",
			chainID: "gnoland-1",
			remote:  "https://rpc.gno.land",
		},
		{
			name:    "mainnet gnoland-1 with port",
			network: "gnoland-1",
			chainID: "gnoland-1",
			remote:  "https://rpc.gno.land:443",
		},
		{
			name:    "onyx-1 note published to mainnet",
			network: "onyx-1",
			chainID: "gnoland-1",
			remote:  "https://rpc.gno.land",
		},
		{
			name:    "mismatch onyx-1 chainid with mainnet remote",
			network: "gnoland-1",
			chainID: "onyx-1",
			remote:  "https://rpc.gno.land",
			wantErr: "does not match remote",
		},
		{
			name:    "mismatch gnoland-1 chainid with onyx remote",
			network: "gnoland-1",
			chainID: "gnoland-1",
			remote:  "https://rpc.onyx.testnets.gno.land",
			wantErr: "does not match remote",
		},
		{
			name:    "mismatch onyx-1 chainid with spoofed host",
			network: "gnoland-1",
			chainID: "onyx-1",
			remote:  "https://rpc.onyx.evil.com",
			wantErr: "does not match remote",
		},
		{
			name:    "mismatch gnoland-1 chainid with local rpc",
			network: "gnoland-1",
			chainID: "gnoland-1",
			remote:  "http://127.0.0.1:26657",
			wantErr: "does not match remote",
		},
		{
			name:    "unknown chainid refused without override",
			network: "gnoland-1",
			chainID: "dev-1",
			remote:  "https://rpc.gno.land",
			wantErr: "unknown -chainid",
		},
		{
			name:    "unknown network refused",
			network: "bogus-1",
			chainID: "onyx-1",
			remote:  "https://rpc.onyx.testnets.gno.land",
			wantErr: "unknown -network",
		},
		{
			name:     "unknown network still refused even with override",
			network:  "bogus-1",
			chainID:  "onyx-1",
			remote:   "https://rpc.onyx.testnets.gno.land",
			override: true,
			wantErr:  "unknown -network",
		},
		{
			name:     "override allows chainid/remote mismatch",
			network:  "gnoland-1",
			chainID:  "gnoland-1",
			remote:   "http://127.0.0.1:26657",
			override: true,
		},
		{
			name:     "override allows custom chainid",
			network:  "gnoland-1",
			chainID:  "dev-1",
			remote:   "http://127.0.0.1:26657",
			override: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := samplePublishFlags()
			f.network = c.network
			f.chainID = c.chainID
			f.remote = c.remote
			f.allowNetworkMismatch = c.override
			err := validatePublishNetwork(f)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want substring %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestRunPublishRefusesMismatchBeforeSigning(t *testing.T) {
	dir := t.TempDir()
	n := samplePublishNote()
	notePath := filepath.Join(dir, "note.json")
	b, err := json.Marshal(noteOutput{Note: &n, Digest: n.Digest(), ForkDigest: testForkDigest})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notePath, b, 0o644); err != nil {
		t.Fatal(err)
	}

	calledPath := filepath.Join(dir, "called")
	bin := filepath.Join(dir, "gnokey")
	script := "#!/bin/sh\n" +
		"touch " + calledPath + "\n" +
		"read -r _pw\n" +
		"printf 'OK!\\nGAS WANTED: 20000000\\nGAS USED: 1\\nHEIGHT: 9\\nEVENTS: []\\nTX HASH: e0b1804860d2c99f3341fd4c351277262191f4ff9b9c9e1a0354e41de42385ea\\n'\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	f := samplePublishFlags()
	f.note = notePath
	f.gnokey = bin
	f.chainID = "gnoland-1"
	f.remote = "https://rpc.onyx.testnets.gno.land"

	var stdout, stderr bytes.Buffer
	err = runPublish(context.Background(), f, strings.NewReader("pw\n"), &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "does not match remote") {
		t.Fatalf("expected mismatch error, got %v", err)
	}
	if _, statErr := os.Stat(calledPath); !os.IsNotExist(statErr) {
		t.Fatalf("gnokey was invoked despite chainid/remote mismatch")
	}

	// Explicit override via flag allows it to proceed.
	var parsed publishFlags
	fs := publishFlagSet(&parsed)
	if err := fs.Parse([]string{"-allow-network-mismatch"}); err != nil {
		t.Fatal(err)
	}
	if !parsed.allowNetworkMismatch {
		t.Fatal("-allow-network-mismatch flag did not parse")
	}

	f.allowNetworkMismatch = true
	stdout.Reset()
	stderr.Reset()
	if err := runPublish(context.Background(), f, strings.NewReader("pw\n"), &stdout, &stderr); err != nil {
		t.Fatalf("override failed: %v", err)
	}
	if _, statErr := os.Stat(calledPath); statErr != nil {
		t.Fatalf("gnokey was not invoked with -allow-network-mismatch: %v", statErr)
	}
}
