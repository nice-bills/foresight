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

// Runner previews transactions and GovDAO proposals on a fresh fork copy.
type Runner struct {
	Node   *fork.Node
	Warm   WarmNode // optional pre-started node; replaces Reset+Start
	Keys   fork.Keys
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

// Timings of one preview, in seconds.
type Timings struct {
	Reset, NodeUp, Setup, Run, Total float64
	// Warm is set when the run used an already-started node: Reset and NodeUp
	// are then 0 because neither happened.
	Warm bool
}

var statusRe = regexp.MustCompile(`Status: ([A-Z_]+)`)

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
		r.Keys.Remote = r.Warm.Remote()
		c = rpc.New(r.Warm.URL())
	} else {
		if err := r.Node.Reset(); err != nil {
			return nil, tm, err
		}
		if r.NodeConfig != nil {
			if err := r.Node.Configure(*r.NodeConfig); err != nil {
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
	pages := withoutKey(plan.Pages, "gno.land/r/gov/dao:") // list page shifts every time; use the proposal's own page
	pages = append(pages, "gno.land/r/gov/dao:"+pid, "gno.land/r/gov/dao/memberstore/v0:members", ValidatorsKey)
	addrs := r.withoutOwnKeys(plan.Addrs)

	before, err := Snapshot(c, pages, addrs)
	if err != nil {
		return nil, tm, err
	}
	exec := r.Keys.Call(r.Voters[0], "gno.land/r/gov/dao", "ExecuteProposal", pid)
	// let the end-of-block validator update land
	time.Sleep(2500 * time.Millisecond)
	after, err := Snapshot(c, pages, addrs)
	if err != nil {
		return nil, tm, err
	}
	lap(&tm.Run)

	out := report.Outcome{Success: exec.OK, Error: exec.Error, GasUsed: exec.GasUsed, Touched: touched(exec.Events, plan.Realms)}
	if exec.OK {
		// ExecuteProposal can succeed while the executor fails: the
		// proposal is then marked rejected and nothing changes.
		if m := statusRe.FindStringSubmatch(after.Pages["gno.land/r/gov/dao:"+pid]); m != nil &&
			m[1] != "ACCEPTED" && m[1] != "EXECUTED" {
			out.Success = false
			out.Error = "proposal executed with status " + m[1] + reason(after.Pages["gno.land/r/gov/dao:"+pid])
		}
	}
	for _, e := range exec.Events {
		out.Events = append(out.Events, report.Event{Type: e.Type, PkgPath: e.PkgPath})
	}
	n := report.Build(title+" (GovDAO #"+pid+" on fork)", before, after, out, r.Rules)
	lap(&tm.Total)
	return n, tm, nil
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
	ex := r.Keys.Call(r.Voters[0], "gno.land/r/gov/dao", "ExecuteProposal", pid)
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
		res := r.Keys.Call(v, "gno.land/r/gov/dao", "MustVoteOnProposalSimple", pid, "YES")
		if !res.OK && !strings.Contains(res.Error, "already voted") {
			r.logf("vote %s: %s", v, res.Error)
		}
	}
	return pid, create, nil
}

var reasonRe = regexp.MustCompile(`(?i)(denied|reason|error)[^\n]*`)

func reason(page string) string {
	if m := reasonRe.FindString(page); m != "" {
		return ": " + strings.TrimSpace(m)
	}
	return ""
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
