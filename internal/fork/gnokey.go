// Package fork drives the local mainnet copy: reset it, start and stop the
// node, and send transactions with gnokey using the local test keys.
package fork

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// TxResult is what gnokey reported for one transaction.
type TxResult struct {
	OK      bool
	GasUsed int64
	Height  int64
	Error   string  // first "Data:" line of the error, if any
	Events  []Event // chain events, including per-realm storage deltas
	Output  string  // what the tx printed (MsgRun println)
	Raw     string
}

// Event is one entry of gnokey's EVENTS line.
type Event struct {
	Type       string `json:"type"`
	PkgPath    string `json:"pkg_path"`
	BytesDelta int64  `json:"bytes_delta"`
	Attrs      []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	} `json:"attrs"`
}

// Attr returns the value of attribute k.
func (e Event) Attr(k string) string {
	for _, a := range e.Attrs {
		if a.Key == k {
			return a.Value
		}
	}
	return ""
}

var (
	gasRe    = regexp.MustCompile(`(?m)^GAS USED:\s+(\d+)`)
	heightRe = regexp.MustCompile(`(?m)^HEIGHT:\s+(\d+)`)
	eventsRe = regexp.MustCompile(`(?m)^EVENTS:\s+(.*)$`)
	// okRe is gnokey's own success marker, not any "OK!" text a transaction
	// printed. DefaultOnTxSuccess prints the tx output, then "OK!", then the
	// GAS lines, in that order; a failure never prints this pair.
	okRe = regexp.MustCompile(`(?m)^OK!\nGAS WANTED:`)
	// dataRe matches an error block's Data line. Gnokey prints the block for a
	// failed broadcast, after the GAS/EVENTS header.
	dataRe = regexp.MustCompile(`(?m)^Data: (.*)$`)
)

const (
	errStart = "--= Error =--"
	errEnd   = "--= /Error =--"
	// noErrorText is what a failure with an unreadable error block reports. It
	// must never be empty: a note that says "The transaction fails: " is worse
	// than one that admits it could not read the reason.
	noErrorText = "gnokey reported a failure with no readable error"

	// CallFeeUGNOT is the fee every transaction this package sends pays. The
	// note subtracts it from the preview key's balance change: it is the cost
	// of replaying the transaction, not part of what the proposal does.
	CallFeeUGNOT = 1_000_000
)

// callFee is CallFeeUGNOT in the form gnokey's -gas-fee takes, so the constant
// and the flag cannot drift apart.
var callFee = strconv.Itoa(CallFeeUGNOT) + "ugnot"

// ParseGnokey reads gnokey maketx output.
func ParseGnokey(out string) TxResult {
	out = strings.ReplaceAll(out, "\r\n", "\n") // gnokey on a CRLF terminal
	r := TxResult{Raw: out}
	if m := gasRe.FindStringSubmatch(out); m != nil {
		r.GasUsed, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if m := heightRe.FindStringSubmatch(out); m != nil {
		r.Height, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if m := eventsRe.FindStringSubmatch(out); m != nil {
		// A malformed EVENTS line leaves Events nil on purpose: callers fall
		// back to the snapshot plan for the touched realms, and an empty event
		// list is never reported as a success.
		_ = json.Unmarshal([]byte(strings.TrimSpace(m[1])), &r.Events)
	}
	if loc := okRe.FindStringIndex(out); loc != nil {
		r.OK = true
		r.Output = cleanOutput(out[:loc[0]])
		return r
	}
	r.Error = parseError(out)
	return r
}

// cleanOutput returns what the transaction printed before gnokey's success
// marker, dropping the password prompt gnokey writes to non-quiet runs.
func cleanOutput(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSpace(strings.TrimPrefix(s, "Enter password."))
	return s
}

// parseError extracts the message from gnokey's error block.
//
// The first Data line inside the block is the error itself. It is empty when
// the wrapped error has no data, in which case the next Data line (the message
// trace repeats the real error) or the first non-empty body line is used. The
// old fallback to the last line of the output picked up a stack-trace frame;
// no stack frame is ever the error.
func parseError(out string) string {
	i := strings.Index(out, errStart)
	if i < 0 {
		// gnokey died before printing a block (a check-tx refusal, a broken
		// pipe). Report something from the output rather than the last stack
		// line or an empty string.
		return firstUsefulLine(out)
	}
	body := out[i+len(errStart):]
	if j := strings.Index(body, errEnd); j >= 0 {
		body = body[:j]
	}
	lines := strings.Split(body, "\n")
	for _, l := range lines {
		v := strings.TrimSpace(strings.TrimPrefix(l, "Data: "))
		if strings.HasPrefix(l, "Data: ") && v != "" && v != "<nil>" {
			return v
		}
	}
	for _, l := range lines {
		v := strings.TrimSpace(l)
		if v == "Msg Traces:" || v == "Stack Trace:" {
			// past the error itself; the rest is frames, never a message
			break
		}
		if v == "" || strings.HasPrefix(v, "Data:") {
			continue
		}
		return v
	}
	return noErrorText
}

// firstUsefulLine returns the first line of out that carries information, or
// noErrorText. Lines of gnokey's gas/event header are skipped.
func firstUsefulLine(out string) string {
	for _, l := range strings.Split(out, "\n") {
		v := strings.TrimSpace(l)
		switch {
		case v == "", v == "Enter password.", v == "OK!":
			continue
		case strings.HasPrefix(v, "GAS "), strings.HasPrefix(v, "HEIGHT:"),
			strings.HasPrefix(v, "EVENTS:"), strings.HasPrefix(v, "INFO:"),
			strings.HasPrefix(v, "TX HASH:"):
			continue
		}
		return v
	}
	return noErrorText
}

// Keys sends transactions from a gnokey home with password-less test keys.
type Keys struct {
	Bin     string // gnokey binary
	Home    string
	ChainID string
	Remote  string // host:port
}

func (k Keys) exec(args ...string) TxResult {
	cmd := exec.Command(k.Bin, args...)
	cmd.Stdin = strings.NewReader("\n")
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	r := ParseGnokey(buf.String())
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			// A non-zero exit is a transaction failure and its output says why.
			// Not being able to run gnokey at all is a harness problem, and it
			// must not be shown as a transaction that fails for no reason.
			r.OK = false
			r.Error = fmt.Sprintf("running %s: %v", k.Bin, err)
		}
	}
	return r
}

func (k Keys) common() []string {
	return []string{"-broadcast", "-chainid", k.ChainID, "-remote", k.Remote,
		"-insecure-password-stdin", "-home", k.Home}
}

// Run sends a MsgRun of file from key. The file must have a short simple
// name (gnokey uses it as the package file name).
func (k Keys) Run(key, file string) TxResult {
	args := append([]string{"maketx", "run", "-gas-fee", callFee, "-gas-wanted", "200000000"}, k.common()...)
	return k.exec(append(args, key, file)...)
}

// Call sends a MsgCall from key.
func (k Keys) Call(key, pkg, fn string, args ...string) TxResult {
	a := []string{"maketx", "call", "-pkgpath", pkg, "-func", fn, "-gas-fee", callFee, "-gas-wanted", "200000000"}
	for _, x := range args {
		a = append(a, "-args", x)
	}
	a = append(a, k.common()...)
	return k.exec(append(a, key)...)
}

// Sign adds key's signature to the unsigned tx file at txPath, in place.
// accountNumber and sequence come from the running fork (see rpc.Account);
// both are signed over, so a fresh fork reset gets a fresh pair.
func (k Keys) Sign(key, txPath string, accountNumber, sequence uint64) error {
	cmd := exec.Command(k.Bin, "sign", "-tx-path", txPath, "-chainid", k.ChainID,
		"-account-number", strconv.FormatUint(accountNumber, 10),
		"-account-sequence", strconv.FormatUint(sequence, 10),
		"-insecure-password-stdin", "-home", k.Home, key)
	cmd.Stdin = strings.NewReader("\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("sign %s: %v: %s", txPath, err, lastLine(string(out)))
	}
	if !strings.Contains(string(out), "Tx successfully signed") {
		return fmt.Errorf("sign %s: unexpected output: %s", txPath, lastLine(string(out)))
	}
	return nil
}

// Broadcast sends an already signed tx file and reports the chain's result.
// Unlike maketx it does not simulate first, so the fee and gas wanted in the
// file are the ones the chain sees.
func (k Keys) Broadcast(txPath string) TxResult {
	return k.exec("broadcast", "-remote", k.Remote, "-insecure-password-stdin", "-home", k.Home, txPath)
}

// SignAndBroadcast is what a preview does with a supplied transaction: sign it
// with the local key that stands in for the original sender, then send it.
func (k Keys) SignAndBroadcast(key, txPath string, accountNumber, sequence uint64) (TxResult, error) {
	if err := k.Sign(key, txPath, accountNumber, sequence); err != nil {
		return TxResult{}, err
	}
	return k.Broadcast(txPath), nil
}

// Address returns the address of a key name.
func (k Keys) Address(name string) (string, error) {
	out, err := exec.Command(k.Bin, "list", "-home", k.Home).Output()
	if err != nil {
		return "", err
	}
	addr, err := ParseKeyList(string(out), name)
	if err != nil {
		return "", fmt.Errorf("%w in %s", err, k.Home)
	}
	return addr, nil
}

// ParseKeyList finds name's g1 address in `gnokey list` output:
//
//  0. fs1 (local) - addr: g1... pub: ... mn: ...
func ParseKeyList(out, name string) (string, error) {
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		for i, x := range f {
			if x != name {
				continue
			}
			for _, y := range f[i+1:] {
				if strings.HasPrefix(y, "g1") && len(y) == 40 {
					return y, nil
				}
			}
		}
	}
	return "", fmt.Errorf("key %q not found", name)
}

// AddPkg deploys the package in dir at pkgPath from key.
func (k Keys) AddPkg(key, dir, pkgPath string) TxResult {
	args := append([]string{"maketx", "addpkg", "-pkgdir", dir, "-pkgpath", pkgPath,
		"-gas-fee", callFee, "-gas-wanted", "200000000"}, k.common()...)
	return k.exec(append(args, key)...)
}

// EnablePkg approves and activates a package the chain parked under the
// "inert" code submission policy. dir is a local copy of the reviewed source
// (gnokey hashes it); height is the block the submission landed in, so a
// re-submission invalidates the approval.
func (k Keys) EnablePkg(key, dir, pkgPath string, height int64) TxResult {
	args := append([]string{"maketx", "enablepkg", "-pkgdir", dir, "-pkgpath", pkgPath,
		"-pkg-height", strconv.FormatInt(height, 10),
		"-gas-fee", callFee, "-gas-wanted", "300000000"}, k.common()...)
	return k.exec(append(args, key)...)
}

// lastLine returns the last non-empty line of s, for short error messages.
func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[i+1:]
	}
	return s
}
