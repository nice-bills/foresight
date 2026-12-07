// Package fork drives the local mainnet copy: reset it, start and stop the
// node, and send transactions with gnokey using the local test keys.
package fork

import (
	"bytes"
	"encoding/json"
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
	dataRe   = regexp.MustCompile(`(?m)^Data: (.*)$`)
)

// ParseGnokey reads gnokey maketx output.
func ParseGnokey(out string) TxResult {
	r := TxResult{Raw: out}
	if m := gasRe.FindStringSubmatch(out); m != nil {
		r.GasUsed, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if m := heightRe.FindStringSubmatch(out); m != nil {
		r.Height, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if m := eventsRe.FindStringSubmatch(out); m != nil {
		_ = json.Unmarshal([]byte(strings.TrimSpace(m[1])), &r.Events)
	}
	if m := dataRe.FindStringSubmatch(out); m != nil {
		r.Error = strings.TrimSpace(m[1])
	}
	r.OK = strings.Contains(out, "\nOK!") || strings.HasPrefix(out, "OK!")
	if r.OK {
		r.Error = ""
	} else if r.Error == "" {
		r.Error = lastLine(out)
	}
	// what the tx printed comes before "OK!" (after the password prompt)
	if i := strings.Index(out, "OK!"); i > 0 {
		r.Output = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(out[:i]), "Enter password."))
	}
	return r
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[i+1:]
	}
	return s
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
	_ = cmd.Run() // gnokey exits non-zero on tx failure; the output says why
	return ParseGnokey(buf.String())
}

func (k Keys) common() []string {
	return []string{"-broadcast", "-chainid", k.ChainID, "-remote", k.Remote,
		"-insecure-password-stdin", "-home", k.Home}
}

// Run sends a MsgRun of file from key. The file must have a short simple
// name (gnokey uses it as the package file name).
func (k Keys) Run(key, file string) TxResult {
	args := append([]string{"maketx", "run", "-gas-fee", "1000000ugnot", "-gas-wanted", "200000000"}, k.common()...)
	return k.exec(append(args, key, file)...)
}

// Call sends a MsgCall from key.
func (k Keys) Call(key, pkg, fn string, args ...string) TxResult {
	a := []string{"maketx", "call", "-pkgpath", pkg, "-func", fn, "-gas-fee", "1000000ugnot", "-gas-wanted", "200000000"}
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
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Fields(l)
		for i, x := range f {
			if x == name && i+1 < len(f) {
				for _, y := range f[i:] {
					if strings.HasPrefix(y, "g1") && len(y) == 40 {
						return y, nil
					}
				}
			}
		}
	}
	return "", fmt.Errorf("key %q not found in %s", name, k.Home)
}

// AddPkg deploys the package in dir at pkgPath from key.
func (k Keys) AddPkg(key, dir, pkgPath string) TxResult {
	args := append([]string{"maketx", "addpkg", "-pkgdir", dir, "-pkgpath", pkgPath,
		"-gas-fee", "1000000ugnot", "-gas-wanted", "200000000"}, k.common()...)
	return k.exec(append(args, key)...)
}

// EnablePkg approves and activates a package the chain parked under the
// "inert" code submission policy. dir is a local copy of the reviewed source
// (gnokey hashes it); height is the block the submission landed in, so a
// re-submission invalidates the approval.
func (k Keys) EnablePkg(key, dir, pkgPath string, height int64) TxResult {
	args := append([]string{"maketx", "enablepkg", "-pkgdir", dir, "-pkgpath", pkgPath,
		"-pkg-height", strconv.FormatInt(height, 10),
		"-gas-fee", "1000000ugnot", "-gas-wanted", "300000000"}, k.common()...)
	return k.exec(append(args, key)...)
}
