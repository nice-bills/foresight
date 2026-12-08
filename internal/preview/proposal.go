package preview

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/nice-bills/foresight/internal/fork"
	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/touch"
)

// Node is the chain copy a proposal preview runs against. Implementations:
// *fork.Node; tests provide a fake.
type Node interface {
	Reset() error
	Start(timeout time.Duration) error
	Stop()
	RPCURL() string
}

// Keys sends transactions from the preview's local keys. Implementations:
// fork.Keys; tests provide a fake.
type Keys interface {
	Run(key, file string) fork.TxResult
	Call(key, pkg, fn string, args ...string) fork.TxResult
	AddPkg(key, dir, pkgPath string) fork.TxResult
	EnablePkg(key, dir, pkgPath string, height int64) fork.TxResult
	Address(name string) (string, error)
}

// Runner previews transactions and GovDAO proposals on a fresh fork copy.
type Runner struct {
	Node   Node
	Warm   WarmNode // optional pre-started node; replaces Reset+Start
	Keys   Keys     // the caller points Keys at Warm.Remote() when Warm is set
	Voters []string // key names; the first creates proposals
	Rules  []report.Rule
	Log    func(format string, a ...any)
	// Setup packages deployed (by the first voter) before the proposal is
	// created, e.g. a realm that holds the proposal's executor. A package the
	// chain parks under its "inert" code submission policy is approved and
	// enabled on this throw-away fork (see deploy).
	Setup []Pkg
	// SetupProposals are MsgRun bodies created, voted and executed before the
	// target proposal, in order. They model what must already hold for an
	// attack to be possible (e.g. a realm granted GovDAO authority). Their
	// effects are inside the "before" snapshot and never in the note.
	SetupProposals []string
	// Settle is how long to wait after execution for the end-of-block
	// consensus update before the "after" snapshot. Zero means 2.5s, which is
	// what the fork needs in practice; tests set it small.
	Settle time.Duration

	// NodeConfig, when set, is applied to the fresh copy after Reset and before
	// Start (cold path only). The warm pool applies its own config when it
	// starts a node.
	NodeConfig *fork.NodeConfig

	approver bool // the first voter has been made a pkg approver on this fork
}

// Pkg is a package to deploy: a directory and its path.
type Pkg struct{ Dir, Path string }

// WarmNode is a node that is already running on a fresh copy of the base state
// (internal/warm). A preview uses it instead of copying and starting a node,
// which is 21-24s of the run. The runner never stops it: the caller owns the
// lease and releases it after Proposal returns.
type WarmNode interface {
	URL() string    // JSON-RPC endpoint, e.g. "http://127.0.0.1:26667"
	Remote() string // host:port for gnokey, e.g. "127.0.0.1:26667"
}

// DefaultRunner returns a runner for the repo's standard local fork, test
// keys and rules.
func DefaultRunner(root string, log func(format string, a ...any)) *Runner {
	return &Runner{
		Node:   fork.Default(root),
		Keys:   fork.Keys{Bin: filepath.Join(root, "bin/gnokey"), Home: filepath.Join(root, "data/local/keys"), ChainID: "gnoland-1", Remote: "127.0.0.1:26657"},
		Voters: []string{"fs1", "fs2", "fs3"},
		Rules:  report.DefaultRules(1_000_000_000),
		Log:    log,
	}
}

// Timings of one preview, in seconds.
type Timings struct {
	Reset, NodeUp, Setup, Run, Total float64
	// Warm is set when the run used an already-started node: Reset and NodeUp
	// are then 0 because neither happened.
	Warm bool
}

const (
	daoListKey    = "gno.land/r/gov/dao:"
	daoPkgPath    = "gno.land/r/gov/dao"
	memberStorePg = "gno.land/r/gov/dao/memberstore/v0:members"

	// memberSwapCaveat is printed on every proposal note. The fork's T1 is
	// local keys, not mainnet's members (scripts/gen_member_swap.py), so a
	// proposal that names a real member fails with `member not found` by
	// construction, and every tier/power/YES% value is the fork's. Saying so
	// is the only honest alternative to keeping the real members (S5 in
	// docs/review-opus.md).
	memberSwapCaveat = "GovDAO membership is a fork artifact: the real mainnet T1 members were replaced by local test keys, " +
		"so a proposal that targets a real member (withdraw, change tier, pay) can fail here with `member not found`, " +
		"and member tiers, powers and YES PERCENT are fork values, not mainnet's."
)

var (
	statusRe   = regexp.MustCompile(`Status: ([A-Z_]+)`)
	reasonLine = regexp.MustCompile(`(?m)^REASON: (.*)$`)
)

// Proposal previews what EXECUTING a GovDAO proposal does. The proposal is
// created and voted first (that only adds the proposal itself), then the
// "before" snapshot is taken, then it is executed, then "after".
func (r *Runner) Proposal(title, bodyFile string) (*report.Note, Timings, error) {
	var tm Timings
	t0 := time.Now()
	lap := func(d *float64) { *d = time.Since(t0).Seconds() }

	body, err := os.ReadFile(bodyFile)
	if err != nil {
		return nil, tm, err
	}
	r.approver = false // fresh fork: the approver grant has not run yet

	var c *rpc.Client
	if r.Warm != nil {
		// A node already started on a fresh copy of the base: no reset, no
		// startup. The lease owner stops it after we return.
		tm.Warm = true
		c = rpc.New(r.Warm.URL())
	} else {
		if err := r.Node.Reset(); err != nil {
			return nil, tm, err
		}
		if r.NodeConfig != nil {
			cn, ok := r.Node.(interface{ Configure(fork.NodeConfig) error })
			if !ok {
				return nil, tm, fmt.Errorf("NodeConfig set but the node cannot be configured")
			}
			if err := cn.Configure(*r.NodeConfig); err != nil {
				return nil, tm, err
			}
		}
		lap(&tm.Reset)
		if err := r.Node.Start(90 * time.Second); err != nil {
			return nil, tm, err
		}
		defer r.Node.Stop()
		c = rpc.New(r.Node.RPCURL())
	}
	if !tm.Warm {
		lap(&tm.NodeUp)
	}

	for _, p := range r.Setup {
		if err := r.deploy(c, p); err != nil {
			return nil, tm, err
		}
	}
	for _, b := range r.SetupProposals {
		if _, err := r.createVoteExecute(b); err != nil {
			return nil, tm, fmt.Errorf("setup %s: %w", filepath.Base(b), err)
		}
	}

	pid, create, err := r.createVote(body)
	if err != nil {
		return nil, tm, err
	}
	if pid == "" {
		// the proposal cannot even be created: that is the preview
		n := report.Build(title, report.Snapshot{}, report.Snapshot{},
			report.Outcome{Success: false, Error: "creating the proposal fails: " + create.Error, GasUsed: create.GasUsed}, r.Rules)
		return n, tm, nil
	}
	lap(&tm.Setup)

	msgs := []touch.Msg{{Type: "run", Files: []string{string(body)}}}
	plan := touch.For(msgs)
	pages := withoutKey(plan.Pages, daoListKey) // list page shifts every time; use the proposal's own page
	// Also watch every realm deployed as setup: the proposal's executor may
	// live there, and a change to it is part of what executing the proposal
	// does.
	for _, p := range r.Setup {
		pages = append(pages, p.Path+":")
	}
	pages = append(pages, "gno.land/r/gov/dao:"+pid, memberStorePg, ValidatorsKey)
	pages = dedup(pages)
	addrs := r.withoutOwnKeys(plan.Addrs)

	before, err := Snapshot(c, pages, addrs)
	if err != nil {
		return nil, tm, err
	}
	exec := r.Keys.Call(r.Voters[0], daoPkgPath, "ExecuteProposal", pid)
	r.waitAfter(c, exec)
	after, err := Snapshot(c, pages, addrs)
	if err != nil {
		return nil, tm, err
	}
	lap(&tm.Run)

	out := report.Outcome{Success: exec.OK, Error: exec.Error, GasUsed: exec.GasUsed, Touched: touched(exec.Events, plan.Realms)}
	if exec.OK {
		// ExecuteProposal returns false, without error, when GovDAO will not
		// execute the proposal (not accepted). The transaction succeeds while
		// nothing happens, so the outcome is read from the proposal page — the
		// transaction result alone would call this a success with no changes.
		switch st, why := proposalStatus(after.Pages["gno.land/r/gov/dao:"+pid]); st {
		case "ACCEPTED", "EXECUTED":
			// executed (the accepted status stays after execution)
		case "DENIED":
			out.Success = false
			out.Error = "the proposal was not executed: GovDAO marked it DENIED" + why
		case "OPEN":
			out.Success = false
			out.Error = "the proposal was not executed: it is still open for votes"
		default:
			// No status sentence and no "Status:" line: the page could not
			// be read (a render error, a different GovDAO version). An
			// unreadable status is unknown, never success.
			out.Success = false
			out.Error = "cannot tell whether the proposal executed: the proposal page shows no accepted, denied or open status"
		}
	}
	for _, e := range exec.Events {
		out.Events = append(out.Events, report.Event{Type: e.Type, PkgPath: e.PkgPath})
	}
	n := report.Build(title+" (GovDAO #"+pid+" on fork)", before, after, out, r.Rules)
	n.Caveats = append(n.Caveats, memberSwapCaveat)
	lap(&tm.Total)
	return n, tm, nil
}

// proposalStatus reads the GovDAO proposal page. The detail page does not print
// "Status: X"; it renders the state as a sentence (proposalStatus.String in the
// GovDAO realm), so that is what decides whether anything was executed.
func proposalStatus(page string) (status, reason string) {
	switch {
	case strings.Contains(page, "PROPOSAL HAS BEEN ACCEPTED"):
		return "ACCEPTED", ""
	case strings.Contains(page, "PROPOSAL HAS BEEN DENIED"):
		return "DENIED", deniedReason(page)
	case strings.Contains(page, "Proposal is open for votes"):
		return "OPEN", ""
	}
	// The list page renders "Status: ..."; keep reading it for pages that use
	// that shape (older or different GovDAO implementations).
	if m := statusRe.FindStringSubmatch(page); m != nil {
		switch m[1] {
		case "ACCEPTED", "EXECUTED":
			return m[1], ""
		case "REJECTED", "DENIED":
			return "DENIED", deniedReason(page)
		case "ACTIVE", "OPEN":
			return "OPEN", ""
		}
	}
	return "", ""
}

// deniedReason returns the REASON line GovDAO prints under a denied proposal,
// or "". The line is one line by construction (the realm folds newlines).
func deniedReason(page string) string {
	if m := reasonLine.FindStringSubmatch(page); m != nil {
		if s := strings.TrimSpace(m[1]); s != "" {
			return ": " + s
		}
	}
	return ""
}

// waitAfter waits until the chain has committed a block after the execution,
// then Settle longer. The validator set is updated at the end of the block, so
// a snapshot taken in the same block as the transaction can miss it.
func (r *Runner) waitAfter(c *rpc.Client, res fork.TxResult) {
	if res.Height > 0 {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if h, _, err := c.Height(); err == nil && h > res.Height {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	settle := r.Settle
	if settle <= 0 {
		settle = 2500 * time.Millisecond
	}
	time.Sleep(settle)
}

// deploy puts one setup package on the fork. Under the chain's "inert" code
// submission policy a deploy is parked until an approver enables it, so the
// runner first makes the first voter an approver with a local GovDAO proposal
// (throw-away fork only), then approves the source it just deployed.
func (r *Runner) deploy(c *rpc.Client, p Pkg) error {
	res := r.Keys.AddPkg(r.Voters[0], p.Dir, p.Path)
	if !res.OK {
		return fmt.Errorf("deploy %s: %s", p.Path, res.Error)
	}
	if c.PackageLive(p.Path) {
		return nil // permissionless chain: the deploy is already live
	}
	if !r.approver {
		if err := r.makeApprover(); err != nil {
			return fmt.Errorf("approve deploys: %w", err)
		}
		r.approver = true
	}
	if en := r.Keys.EnablePkg(r.Voters[0], p.Dir, p.Path, res.Height); !en.OK {
		return fmt.Errorf("enable %s: %s", p.Path, en.Error)
	}
	if !c.PackageLive(p.Path) {
		return fmt.Errorf("enable %s: package still not live", p.Path)
	}
	return nil
}

// makeApprover adds the first voter to vm:p:pkg_approvers with a local GovDAO
// proposal. It never runs on mainnet: the runner only talks to the local fork.
func (r *Runner) makeApprover() error {
	addr, err := r.Keys.Address(r.Voters[0])
	if err != nil {
		return err
	}
	body := fmt.Sprintf(`package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/sys/params"
)

// Foresight local fork only: let the preview's own key approve the package it
// just deployed. On the real chain a human approver does this.
func main(cur realm) {
	req := params.NewSysParamStringsPropRequestAddWithTitle(cross(cur), "vm", "p", "pkg_approvers",
		"Foresight: approve the deployed test package",
		[]string{%q})
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
`, addr)
	_, err = r.createVoteExecuteBody([]byte(body))
	return err
}

// createVoteExecute creates, votes and executes the proposal in bodyFile.
func (r *Runner) createVoteExecute(bodyFile string) (string, error) {
	body, err := os.ReadFile(bodyFile)
	if err != nil {
		return "", err
	}
	return r.createVoteExecuteBody(body)
}

func (r *Runner) createVoteExecuteBody(body []byte) (string, error) {
	pid, res, err := r.createVote(body)
	if err != nil {
		return "", err
	}
	if pid == "" {
		return "", fmt.Errorf("creating the proposal fails: %s", res.Error)
	}
	ex := r.Keys.Call(r.Voters[0], daoPkgPath, "ExecuteProposal", pid)
	if !ex.OK {
		return "", fmt.Errorf("execute proposal %s: %s", pid, ex.Error)
	}
	return pid, nil
}

// createVote creates the proposal in body and casts every voter's YES. A
// creation failure is returned as an empty pid plus the transaction result, so
// the caller can show it as the preview; other errors are harness problems.
func (r *Runner) createVote(body []byte) (string, fork.TxResult, error) {
	file, cleanup, err := shortName(body)
	if err != nil {
		return "", fork.TxResult{}, err
	}
	defer cleanup()

	create := r.Keys.Run(r.Voters[0], file)
	if !create.OK {
		return "", create, nil
	}
	pid := ""
	for _, e := range create.Events {
		if e.Type == "ProposalCreated" {
			pid = e.Attr("id")
		}
	}
	if pid == "" {
		return "", create, fmt.Errorf("no ProposalCreated event; output: %s", create.Raw)
	}
	for _, v := range r.Voters {
		res := r.Keys.Call(v, daoPkgPath, "MustVoteOnProposalSimple", pid, "YES")
		if res.OK {
			continue
		}
		if alreadyVoted(res.Error) {
			// A MsgRun may vote while creating the proposal; the same voter
			// then cannot vote again.
			r.logf("vote %s: already voted", v)
			continue
		}
		// Ignoring this used to leave the proposal unaccepted, so execution
		// silently did nothing and the note read as a clean no-op. A vote that
		// did not land is a harness problem, not a finding.
		return "", create, fmt.Errorf("vote %s on proposal %s: %s", v, pid, res.Error)
	}
	return pid, create, nil
}

func alreadyVoted(msg string) bool {
	return strings.Contains(strings.ToLower(msg), "already voted")
}

func touched(evs []fork.Event, fallback []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range evs {
		if e.PkgPath != "" && !seen[e.PkgPath] {
			seen[e.PkgPath] = true
			out = append(out, e.PkgPath)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}

func withoutKey(s []string, k string) []string {
	var out []string
	for _, x := range s {
		if x != k {
			out = append(out, x)
		}
	}
	return out
}

func dedup(s []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(s))
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func (r *Runner) withoutOwnKeys(addrs []string) []string {
	own := map[string]bool{}
	for _, v := range r.Voters {
		if a, err := r.Keys.Address(v); err == nil {
			own[a] = true
		}
	}
	var out []string
	for _, a := range addrs {
		if !own[a] {
			out = append(out, a)
		}
	}
	return out
}

func (r *Runner) logf(f string, a ...any) {
	if r.Log != nil {
		r.Log(f, a...)
	}
}

// shortName copies body to a temp dir as main.gno: gnokey uses the file
// name as a package file name, and long names fail validation.
func shortName(body []byte) (string, func(), error) {
	dir, err := os.MkdirTemp("", "foresight-run-")
	if err != nil {
		return "", nil, err
	}
	f := filepath.Join(dir, "main.gno")
	if err := os.WriteFile(f, body, 0o644); err != nil {
		os.RemoveAll(dir)
		return "", nil, err
	}
	return f, func() { os.RemoveAll(dir) }, nil
}

// String formats timings.
func (t Timings) String() string {
	head := "reset " + strconv.FormatFloat(t.Reset, 'f', 1, 64) + "s, node up " + strconv.FormatFloat(t.NodeUp, 'f', 1, 64) + "s"
	if t.Warm {
		head = "warm node (started before the run)"
	}
	return head + ", create+vote " + strconv.FormatFloat(t.Setup, 'f', 1, 64) +
		"s, execute+snapshots " + strconv.FormatFloat(t.Run, 'f', 1, 64) +
		"s, total " + strconv.FormatFloat(t.Total, 'f', 1, 64) + "s"
}

// TxString formats the same timings for an ordinary transaction, where the
// "setup" lap is signing and the "run" lap is broadcast plus snapshots.
func (t Timings) TxString() string {
	return "reset " + strconv.FormatFloat(t.Reset, 'f', 1, 64) + "s, node up " + strconv.FormatFloat(t.NodeUp, 'f', 1, 64) +
		"s, sign " + strconv.FormatFloat(t.Setup, 'f', 1, 64) + "s, broadcast+snapshots " + strconv.FormatFloat(t.Run, 'f', 1, 64) +
		"s, total " + strconv.FormatFloat(t.Total, 'f', 1, 64) + "s"
}
