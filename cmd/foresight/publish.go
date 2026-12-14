// Command `foresight publish` posts a finished note to the on-chain notes
// realm. It builds the call with report.PostMsgCall (the same code the realm
// docs describe) and hands every argument to `gnokey maketx call` as its own
// -args flag. It never retypes the markdown body, and it never puts the
// password on the command line: gnokey reads it from stdin.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/nice-bills/foresight/internal/fork"
	"github.com/nice-bills/foresight/internal/report"
)

// publishFlags is cmdPublish's parsed input. Defaults point at the Onyx
// testnet and the deploy key, so an omitted -remote can never send a note to
// mainnet by accident. Mainnet is an explicit choice.
type publishFlags struct {
	note, network, forkDigest          string
	proposal                           int64
	realm                              string
	remote, chainID, key, home, gnokey string
	gasFee, gasWanted                  string
	simulate                           bool
	allowNetworkMismatch               bool
}

func publishFlagSet(f *publishFlags) *flag.FlagSet {
	fs := flag.NewFlagSet("publish", flag.ExitOnError)
	fs.StringVar(&f.note, "note", "", "note JSON printed by `foresight preview ... -json`")
	fs.Int64Var(&f.proposal, "proposal", 0, "GovDAO proposal id the note describes")
	fs.StringVar(&f.network, "network", "", "simulated network chain id (e.g. gnoland-1)")
	fs.StringVar(&f.forkDigest, "fork-digest", "", "sha256 of the fork base state (default: the note's fork_digest)")
	fs.StringVar(&f.realm, "realm", report.NotesPkgPath, "target notes realm pkgpath (v1 by default; pass v0 or a full gno.land/r/... path)")
	fs.StringVar(&f.remote, "remote", "https://rpc.onyx.testnets.gno.land:443", "node RPC URL (testnet by default)")
	fs.StringVar(&f.chainID, "chainid", "onyx-1", "chain id to sign for")
	fs.StringVar(&f.key, "key", "foresight", "gnokey key name")
	fs.StringVar(&f.home, "home", defaultKeyHome(), "gnokey home (default: $FORESIGHT_KEY_HOME, else the deploy key home if it exists)")
	fs.StringVar(&f.gnokey, "gnokey", defaultGnokey(), "gnokey binary")
	fs.StringVar(&f.gasFee, "gas-fee", "100000ugnot", "gas fee; it must cover -gas-wanted at the chain price")
	fs.StringVar(&f.gasWanted, "gas-wanted", "50000000", "gas limit")
	fs.BoolVar(&f.simulate, "simulate", false, "simulate only; do not broadcast")
	fs.BoolVar(&f.allowNetworkMismatch, "allow-network-mismatch", false, "allow chainid/remote mismatch or custom RPC host")
	return fs
}

func defaultKeyHome() string {
	if v := os.Getenv("FORESIGHT_KEY_HOME"); v != "" {
		return v
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	p := filepath.Join(h, ".config", "foresight-deploy", "keys")
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		return p
	}
	return ""
}

func defaultGnokey() string {
	if v := os.Getenv("FORESIGHT_GNOKEY"); v != "" {
		return v
	}
	return "gnokey"
}

func cmdPublish(args []string) error {
	f := publishFlags{}
	fs := publishFlagSet(&f)
	fs.Parse(args)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runPublish(ctx, f, os.Stdin, os.Stdout, os.Stderr)
}

// noteJSON is the shape `foresight preview -json` prints. The digest is
// rechecked so a hand-edited note cannot be published under the old digest.
type noteJSON struct {
	report.Note
	Digest     string `json:"digest"`
	ForkDigest string `json:"fork_digest,omitempty"`
}

// noteOutput is what the preview and note commands print. ForkDigest is empty
// for a note built from snapshots (`foresight note`), which has no fork base.
type noteOutput struct {
	*report.Note
	Digest     string `json:"digest"`
	ForkDigest string `json:"fork_digest,omitempty"`
}

func loadNote(path string) (noteJSON, error) {
	var n noteJSON
	b, err := os.ReadFile(path)
	if err != nil {
		return n, err
	}
	if err := json.Unmarshal(b, &n); err != nil {
		return n, fmt.Errorf("%s: %w", path, err)
	}
	if n.Digest != "" && n.Digest != n.Note.Digest() {
		return n, fmt.Errorf("%s: note digest does not match its content (was it edited after the preview?)", path)
	}
	return n, nil
}

var knownChainIDs = map[string]bool{
	"gnoland-1": true,
	"onyx-1":    true,
}

func remoteHost(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("-remote is required")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("invalid -remote %q: %w", raw, err)
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return "", fmt.Errorf("invalid -remote %q: missing host", raw)
	}
	return host, nil
}

func isOnyxRPCHost(host string) bool {
	return host == "rpc.onyx.testnets.gno.land" || strings.HasSuffix(host, ".onyx.testnets.gno.land")
}

// validatePublishNetwork checks that -network is a known chain id and that
// -chainid matches the target -remote host, unless -allow-network-mismatch is
// set. -network names the simulated network the note describes, so it may
// differ from -chainid (e.g. publishing a gnoland-1 note to onyx-1).
func validatePublishNetwork(f publishFlags) error {
	network := strings.TrimSpace(f.network)
	if network == "" {
		return fmt.Errorf("-network is required (e.g. gnoland-1)")
	}
	if !knownChainIDs[network] {
		return fmt.Errorf("unknown -network %q (known chain ids: gnoland-1, onyx-1)", network)
	}
	chainID := strings.TrimSpace(f.chainID)
	if chainID == "" {
		return fmt.Errorf("-chainid is required")
	}
	host, err := remoteHost(f.remote)
	if err != nil {
		return err
	}
	if f.allowNetworkMismatch {
		return nil
	}
	switch chainID {
	case "onyx-1":
		if !isOnyxRPCHost(host) {
			return fmt.Errorf("chainid %q does not match remote %q (host %q; expected an onyx RPC host such as rpc.onyx.testnets.gno.land); pass -allow-network-mismatch to override", chainID, f.remote, host)
		}
	case "gnoland-1":
		if host != "rpc.gno.land" {
			return fmt.Errorf("chainid %q does not match remote %q (host %q; expected rpc.gno.land); pass -allow-network-mismatch to override", chainID, f.remote, host)
		}
	default:
		return fmt.Errorf("unknown -chainid %q for remote %q (known chain ids: gnoland-1, onyx-1); pass -allow-network-mismatch to override", chainID, f.remote)
	}
	return nil
}

func resolveRealm(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	switch s {
	case "", "v1":
		return report.NotesPkgPath, nil
	case "v0":
		return report.NotesPkgPathV0, nil
	}
	if strings.HasPrefix(s, "gno.land/r/") {
		return s, nil
	}
	return "", fmt.Errorf("invalid -realm %q: use v1, v0, or a gno.land/r/... package path", raw)
}

// publishMessage resolves the fork digest and turns the note into the exact
// realm call. The flag wins over the digest the note carries; a note without
// either is refused, because a made-up digest would claim a base that does
// not exist.
func publishMessage(f publishFlags, n noteJSON) (report.MsgCall, error) {
	if f.proposal <= 0 {
		return report.MsgCall{}, fmt.Errorf("-proposal must be positive")
	}
	network := strings.TrimSpace(f.network)
	if network == "" {
		return report.MsgCall{}, fmt.Errorf("-network is required (e.g. gnoland-1)")
	}
	if !knownChainIDs[network] {
		return report.MsgCall{}, fmt.Errorf("unknown -network %q (known chain ids: gnoland-1, onyx-1)", network)
	}
	realm, err := resolveRealm(f.realm)
	if err != nil {
		return report.MsgCall{}, err
	}
	digest := strings.TrimSpace(f.forkDigest)
	if digest == "" {
		digest = strings.TrimSpace(n.ForkDigest)
	}
	if digest == "" {
		return report.MsgCall{}, fmt.Errorf("no fork digest: pass -fork-digest, or use a note from `foresight preview -json` (it records fork_digest)")
	}
	return n.Note.PostMsgCall(report.OnchainPost{
		Proposal:   f.proposal,
		Network:    network,
		ForkDigest: digest,
		Realm:      realm,
	})
}

// publishArgs is the gnokey command line. Every Publish argument is its own
// -args pair, in realm order, so a body that starts with "-" is still data.
// The key name is last, as gnokey expects, and the password is never here.
func publishArgs(f publishFlags, call report.MsgCall) []string {
	args := []string{"maketx", "call", "-pkgpath", call.PkgPath, "-func", call.Func}
	for _, a := range call.Args {
		args = append(args, "-args", a)
	}
	args = append(args, "-gas-fee", f.gasFee, "-gas-wanted", f.gasWanted)
	if f.simulate {
		args = append(args, "-simulate", "only")
	} else {
		args = append(args, "-broadcast")
	}
	args = append(args, "-chainid", f.chainID, "-remote", f.remote, "-insecure-password-stdin")
	if f.home != "" {
		args = append(args, "-home", f.home)
	}
	return append(args, f.key)
}

var txHashRe = regexp.MustCompile(`(?m)^TX HASH:\s*(\S+)\s*$`)

// txHash reads the transaction hash from gnokey's output as hex. gnokey prints
// the 32 hash bytes in base64; a hash already in hex is kept as it is. A
// simulation has none, and gnoweb/gnoscan can also be used to look one up.
func txHash(out string) string {
	m := txHashRe.FindStringSubmatch(out)
	if m == nil {
		return ""
	}
	v := m[1]
	if len(v) == 64 && isLowerHex(v) {
		return v
	}
	if b, err := base64.StdEncoding.DecodeString(v); err == nil && len(b) == 32 {
		return hex.EncodeToString(b)
	}
	return ""
}

func isLowerHex(s string) bool {
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// shortHash shortens a digest for a one-line log without hiding which one it
// is: the first 12 hex characters are enough to compare two runs by eye.
func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

// publishCall runs gnokey with the note on stdin's password and reports what
// happened. It returns the command's output so callers can parse a hash.
func publishCall(ctx context.Context, f publishFlags, call report.MsgCall, stdin io.Reader) (string, error) {
	bin := f.gnokey
	if bin == "" {
		bin = "gnokey"
	}
	cmd := exec.CommandContext(ctx, bin, publishArgs(f, call)...)
	cmd.Stdin = stdin
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	out := buf.String()
	if ctx.Err() != nil {
		return out, fmt.Errorf("publish cancelled")
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			// gnokey's exit status is not the transaction result; its output
			// carries the real error (see fork.ParseGnokey).
			if errText := fork.ParseGnokey(out).Error; errText != "" {
				return out, errors.New(errText)
			}
		}
		return out, fmt.Errorf("running %s: %w", bin, err)
	}
	if strings.Contains(out, "--= Error =--") {
		r := fork.ParseGnokey(out)
		if r.Error == "" {
			r.Error = "gnokey reported an error without a message"
		}
		return out, errors.New(r.Error)
	}
	return out, nil
}

// runPublish is cmdPublish without flags or globals, so the whole decision
// (load, build, simulate or broadcast) is testable with a fake gnokey.
func runPublish(ctx context.Context, f publishFlags, stdin io.Reader, stdout, stderr io.Writer) error {
	if f.note == "" {
		return fmt.Errorf("-note is required")
	}
	if err := validatePublishNetwork(f); err != nil {
		return err
	}
	n, err := loadNote(f.note)
	if err != nil {
		return err
	}
	call, err := publishMessage(f, n)
	if err != nil {
		return err
	}
	fmt.Fprintf(stderr, "publish: proposal %d on %s, note %q, digest %s\n",
		f.proposal, f.network, n.Note.Title, shortHash(n.Note.Digest()))
	mode := "broadcast"
	if f.simulate {
		mode = "simulate only"
	}
	fmt.Fprintf(stderr, "publish: %s %s %s (realm %s, key %s, %s)\n",
		f.gnokey, f.chainID, f.remote, call.PkgPath, f.key, mode)

	out, err := publishCall(ctx, f, call, stdin)
	// Keep gnokey's own output on stderr for the operator, but print a one
	// line result for scripts.
	if out != "" {
		fmt.Fprint(stderr, out)
		if !strings.HasSuffix(out, "\n") {
			fmt.Fprintln(stderr)
		}
	}
	if err != nil {
		return err
	}
	r := fork.ParseGnokey(out)
	hash := txHash(out)
	if f.simulate {
		fmt.Fprintf(stdout, "simulated only: proposal %d on %s, no transaction broadcast", f.proposal, f.network)
		if r.Height > 0 {
			fmt.Fprintf(stdout, " (fork height %d)", r.Height)
		}
		fmt.Fprintln(stdout)
		return nil
	}
	if hash != "" {
		fmt.Fprintf(stdout, "published proposal %d on %s: tx %s", f.proposal, f.network, hash)
		if r.Height > 0 {
			fmt.Fprintf(stdout, " in block %d", r.Height)
		}
		fmt.Fprintln(stdout)
	} else {
		fmt.Fprintf(stdout, "published proposal %d on %s (gnokey printed no tx hash)\n", f.proposal, f.network)
	}
	return nil
}
