// Simulation through gnokey's dry-run broadcast.
//
// The transaction is already signed and we do not hold its key, so the two
// obvious routes are out: `gnokey maketx ... -simulate only` builds and signs
// a NEW transaction (different sequence, and the caller would have to be one of
// our keys), and a plain broadcast would put a mainnet transaction on the fork.
//
// What does work is gnokey's `broadcast -dry-run`, which sends the signed body
// to the node as an `.app/simulate` ABCI query and never broadcasts it. In
// simulate mode the node runs the ante handler and the messages against a
// cached copy of state and discards the writes. gnokey also blanks the
// signatures for messages whose authorization does not depend on the signer
// (the node skips signature verification for those in simulate mode anyway),
// and keeps the original gas wanted, so an out-of-gas transaction is metered
// against the gas limit it really had.
//
// The one thing it cannot do is a code-bearing message (MsgRun, MsgAddPackage,
// MsgEnablePackage): gno.land verifies the signature for those even when
// simulating, and a historical signature is over the account's sequence at the
// transaction's height, which a fork at head no longer has.
package predict

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Simulator turns a signed std.Tx JSON body into a verdict.
type Simulator interface {
	Simulate(ctx context.Context, txJSON []byte) (Verdict, error)
}

// Verdict is one simulation. Skip non-empty means the run did not produce a
// prediction and must not be scored; Error is then the harness explanation.
type Verdict struct {
	OK        bool
	Error     string
	GasWanted int64
	GasUsed   int64
	Skip      string
	Detail    string
	Raw       string
}

// Gnokey runs `gnokey broadcast -dry-run` against a node.
type Gnokey struct {
	Bin    string
	Remote string
	// Dir is where the temporary tx file is written. Empty means os.TempDir.
	Dir string
}

var (
	gasUsedRe   = regexp.MustCompile(`(?m)^GAS USED:\s+(\d+)`)
	gasWantedRe = regexp.MustCompile(`(?m)^GAS WANTED:\s+(\d+)`)
	firstDataRe = regexp.MustCompile(`(?m)^Data: (.*)$`)
)

// Simulate writes the body to a temporary file and runs gnokey on it.
func (g Gnokey) Simulate(ctx context.Context, txJSON []byte) (Verdict, error) {
	if g.Bin == "" {
		return Verdict{}, errors.New("no gnokey binary configured")
	}
	f, err := os.CreateTemp(g.Dir, "foresight-tx-*.json")
	if err != nil {
		return Verdict{}, err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.Write(txJSON); err != nil {
		f.Close()
		return Verdict{}, err
	}
	if err := f.Close(); err != nil {
		return Verdict{}, err
	}

	args := []string{"broadcast", "-dry-run", "-remote", g.Remote, name}
	cmd := exec.CommandContext(ctx, g.Bin, args...)
	cmd.WaitDelay = 5 * time.Second // hard-stop a child that ignores the kill
	out, err := cmd.CombinedOutput()
	v := ParseSimulation(string(out))
	if ctx.Err() == context.DeadlineExceeded {
		v.Skip = ReasonTimeout
		if v.Detail == "" {
			v.Detail = "gnokey did not finish before the per-transaction timeout"
		}
		return v, nil
	}
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			// Could not even start gnokey: a configuration problem, not a tx.
			return v, fmt.Errorf("run %s: %w", g.Bin, err)
		}
		// A non-zero exit is expected when the simulated tx fails.
	}
	return v, nil
}

// ParseSimulation reads the output of gnokey broadcast -dry-run.
//
// Success prints "OK!" and the GAS lines. Failure prints the GAS lines and an
// error block whose first "Data:" line is the clean message; wrapped errors
// repeat themselves inside "Msg Traces", which is why only the first Data line
// is used.
func ParseSimulation(out string) Verdict {
	out = strings.ReplaceAll(out, "\r\n", "\n")
	v := Verdict{Raw: out}
	hasGas := gasUsedRe.MatchString(out)
	if m := gasUsedRe.FindStringSubmatch(out); m != nil {
		v.GasUsed, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if m := gasWantedRe.FindStringSubmatch(out); m != nil {
		v.GasWanted, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if m := firstDataRe.FindStringSubmatch(out); m != nil {
		v.Error = strings.TrimSpace(m[1])
	}
	v.OK = strings.HasPrefix(strings.TrimSpace(out), "OK!") || strings.Contains(out, "\nOK!\n")

	lower := strings.ToLower(out)
	switch {
	case v.OK:
		v.Error = ""
	case !hasGas:
		// gnokey never got a simulation back. A body it cannot decode is the
		// transaction's problem and is recorded as a skip; anything else is a
		// harness problem and aborts the run so a resume can retry it.
		switch {
		case strings.Contains(lower, "unmarshaling tx json bytes"),
			strings.Contains(lower, "unrecognized concrete type"),
			strings.Contains(lower, "amino:"):
			v.Skip = ReasonBadBody
			if v.Detail == "" {
				v.Detail = firstLine(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(out), "--= Error =--")))
			}
		case strings.Contains(lower, "connection refused"),
			strings.Contains(lower, "unable to call rpc method"),
			strings.Contains(lower, "simulate tx refused"),
			strings.Contains(lower, "allow_code_execution"),
			strings.Contains(lower, "code execution is disabled"):
			v.Skip = ReasonUnreachable
			if v.Detail == "" {
				v.Detail = firstLine(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(out), "--= Error =--")))
			}
		default:
			v.Skip = ReasonNoResult
			if v.Detail == "" {
				v.Detail = firstLine(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(out), "--= Error =--")))
			}
		}
	case strings.Contains(lower, "signature verification failed"),
		strings.Contains(lower, "verify correct account, sequence, and chain-id"):
		v.Skip = ReasonSignature
		v.Detail = "the fork's account sequence has moved; a code-bearing signature cannot be replayed at head"
	case strings.Contains(lower, "unknown session"), strings.Contains(lower, "session expired"):
		v.Skip = ReasonSession
	case strings.Contains(lower, "simulate tx refused"),
		strings.Contains(lower, "allow_code_execution"),
		strings.Contains(lower, "code execution is disabled"):
		v.Skip = ReasonUnreachable
		if v.Detail == "" {
			v.Detail = "the node refused the .app/simulate query"
		}
	}
	return v
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
