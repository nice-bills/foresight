package preview

import (
	"context"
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
	// LockWait is how long a cold run waits for the shared cold-node lock
	// (another preview may be running). Zero means ColdLockWait.
	LockWait time.Duration

	// NodeConfig, when set, is applied to the fresh copy after Reset and before
	// Start (cold path only). The warm pool applies its own config when it
	// starts a node.
	NodeConfig *fork.NodeConfig

	approver bool // the first voter has been made a pkg approver on this fork
}

// ColdLockWait is how long a preview waits for another cold run to finish.
const ColdLockWait = 5 * time.Minute

// ColdLocker is a Node that owns the shared cold port and can be claimed
// exclusively for the whole run. fork.Node implements it; warm nodes and test
// fakes need not. Without the lock a second preview's Reset stops the first
// one's node mid-run.
type ColdLocker interface {
	LockRun(wait time.Duration) (func(), error)
}

// lockCold takes the cold-node claim when the node supports it.
func lockCold(n Node, wait time.Duration) (func(), error) {
	l, ok := n.(ColdLocker)
	if !ok {
		return func() {}, nil
	}
	if wait <= 0 {
		wait = ColdLockWait
	}
	return l.LockRun(wait)
}

// CheckOwned is a Node that can prove it still owns the port at a later point
// in the run. fork.Node implements it; warm nodes are checked by the pool's
// lease and test fakes need not.
type CheckOwned interface {
	CheckOwn(since int64) error
}

// checkStillOwned re-checks ownership before the "after" snapshot. Identity is
// only checked at Start, and another checkout's node (same unit, same port)
// can take over; its fresh chain would produce a wrong note (S6).
func checkStillOwned(n Node, since int64) error {
	if o, ok := n.(CheckOwned); ok {
		return o.CheckOwn(since)
	}
	return nil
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

	t0 time.Time // start of the run; lap measures from here
}

// start begins the clock a run's laps are measured from.
func (t *Timings) start() { t.t0 = time.Now() }

// lap records the seconds since start in d, so every timing is a cumulative
// lap (NodeUp includes Reset, Total includes everything).
func (t *Timings) lap(d *float64) { *d = time.Since(t.t0).Seconds() }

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

	// creationForkCaveat is added when the creation transaction fails because of
	// the member swap itself — the error names a local test key, a member the
	// swap removed, or the chain's own run_submitters guard — rather than
	// because of the proposal body. Without it, live proposal #21 reads as a
	// bare HIGH "FAILS" although on mainnet it would be created normally.
	creationForkCaveat = "Creation failed on a fork-only precondition: the error names a local test key or a member the member swap replaced, " +
		"so the same body can be created on mainnet. This note is not a prediction that the proposal fails."
)

var (
	statusRe   = regexp.MustCompile(`Status: ([A-Z_]+)`)
	reasonLine = regexp.MustCompile(`(?m)^REASON: (.*)$`)
)

// Proposal previews what EXECUTING a GovDAO proposal does. The proposal is
// created and voted first (that only adds the proposal itself), then the
// "before" snapshot is taken, then it is executed, then "after".
func (r *Runner) Proposal(title, bodyFile string) (*report.Note, Timings, error) {
	return r.ProposalCtx(context.Background(), title, bodyFile)
}

// ProposalCtx is Proposal with cancellation: SIGINT/SIGTERM cancels ctx and
// the node this run started is stopped instead of being left behind.
func (r *Runner) ProposalCtx(ctx context.Context, title, bodyFile string) (*report.Note, Timings, error) {
	var tm Timings
	tm.start()
	lap := tm.lap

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
		var cleanup func()
		c, cleanup, err = setupCold(ctx, r.Node, r.NodeConfig, r.LockWait, 90*time.Second, &tm)
		if err != nil {
			return nil, tm, err
		}
		defer cleanup()
	}
	// Ctrl-C while the node was starting: leave at once (the cleanup above
	// stops what this run started) instead of running transactions against a
	// node the signal handler just stopped.
	if err := ctx.Err(); err != nil {
		return nil, tm, err
	}

	for _, p := range r.Setup {
		if err := r.deploy(c, p); err != nil {
			return nil, tm, err
		}
	}
	for _, b := range r.SetupProposals {
		sb, err := os.ReadFile(b)
		if err != nil {
			return nil, tm, fmt.Errorf("setup %s: %w", filepath.Base(b), err)
		}
		if _, err := createVoteExecuteBody(r.Keys, r.Voters, sb); err != nil {
			return nil, tm, fmt.Errorf("setup %s: %w", filepath.Base(b), err)
		}
	}

	pid, create, err := r.createVote(body)
	if err != nil {
		return nil, tm, err
	}
	if pid == "" {
		// The proposal cannot even be created: that is the preview. Take a
		// height first, so the note and the watcher's base/lag lines are
		// filled, and carry the fork caveats the executed path carries: this
		// path is where the member swap is most often the cause.
		beforeHeight, _, _ := c.Height()
		n := report.Build(title, report.Snapshot{Height: beforeHeight}, report.Snapshot{Height: beforeHeight},
			report.Outcome{Success: false, Error: "creating the proposal fails: " + create.Error, GasUsed: create.GasUsed}, r.Rules)
		r.labelOwnKeys(n)
		n.Caveats = append(n.Caveats, memberSwapCaveat)
		if forkOnlyCreationFailure(create.Error, r.localAddresses()) {
			n.Caveats = append(n.Caveats, creationForkCaveat)
		}
		lap(&tm.Total)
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
	// Keep the preview's own keys: they are GovDAO members on this fork, so a
	// payout to one of them is exactly the kind of effect the note is for. They
	// are also the accounts the fork charges the execute fee, which the note
	// subtracts again (ExcludeFee). Dropping them used to hide a payout to a
	// member entirely.
	addrs := plan.Addrs
	// A setup package can name the beneficiary of the effect (a treasury
	// payment to an address written only in a deployed realm, for example).
	// The target body does not carry that literal, so without reading the
	// deployed source the recipient's balance would be missing from the note.
	addrs = append(addrs, setupAddresses(r.Setup)...)
	for _, v := range r.Voters {
		if a, err := r.Keys.Address(v); err == nil {
			addrs = append(addrs, a)
		}
	}
	addrs = dedup(addrs)

	before, err := Snapshot(c, pages, addrs)
	if err != nil {
		return nil, tm, err
	}
	RecordPackages(&before, c, setupPaths(r.Setup))
	exec := r.Keys.Call(r.Voters[0], daoPkgPath, "ExecuteProposal", pid)
	r.waitAfter(c, exec)
	if r.Warm == nil {
		if err := checkStillOwned(r.Node, before.Height); err != nil {
			return nil, tm, err
		}
	}
	after, err := Snapshot(c, pages, addrs)
	if err != nil {
		return nil, tm, err
	}
	RecordPackages(&after, c, setupPaths(r.Setup))
	lap(&tm.Run)

	out := report.Outcome{Success: exec.OK, Error: exec.Error, GasUsed: exec.GasUsed, Touched: touched(exec.Events, plan.Realms)}
	st := ""
	if exec.OK {
		// ExecuteProposal returns false, without error, when GovDAO will not
		// execute the proposal (not accepted). The transaction succeeds while
		// nothing happens, so the outcome is read from the proposal page — the
		// transaction result alone would call this a success with no changes.
		st = proposalStatusOutcome(&out, "gno.land/r/gov/dao:"+pid, after.Pages["gno.land/r/gov/dao:"+pid])
	}
	for _, e := range exec.Events {
		out.Events = append(out.Events, report.Event{Type: e.Type, PkgPath: e.PkgPath, Attrs: attrsOf(e)})
	}
	if st == "REPLACED" {
		out.Events = append(out.Events, report.Event{Type: report.ImplReplacedEvent})
	}
	n := report.Build(title+" (GovDAO #"+pid+" on fork)", before, after, out, r.Rules)
	r.labelOwnKeys(n)
	if exec.Height > 0 {
		// The execute transaction's fee is the preview's replay cost, not the
		// proposal's effect: take it out of the first voter's change.
		if a, err := r.Keys.Address(r.Voters[0]); err == nil {
			n.ExcludeFee(a, fork.CallFeeUGNOT)
		}
	}
	n.Caveats = append(n.Caveats, memberSwapCaveat)
	lap(&tm.Total)
	return n, tm, nil
}

// labelOwnKeys names the preview's voter addresses in the balance table
// without calling them the reader's account (that is TxRunner's stand-in).
func (r *Runner) labelOwnKeys(n *report.Note) {
	for i, v := range r.Voters {
		a, err := r.Keys.Address(v)
		if err != nil {
			continue
		}
		if n.Labels == nil {
			n.Labels = map[string]string{}
		}
		role := "voter"
		if i == 0 {
			role = "voter, executes"
		}
		n.Labels[a] = "preview key " + v + " (" + role + ")"
	}
}

// forkOnlyCreationFailure reports whether a creation error is caused by the
// fork's local membership rather than by the body itself. The chain's
// run_submitters guard names the (local) proposer address, and a body that
// names a real mainnet member fails with `member not found`.
func forkOnlyCreationFailure(msg string, localAddrs []string) bool {
	m := strings.ToLower(msg)
	if strings.Contains(m, "member not found") || strings.Contains(m, "run_submitters") {
		return true
	}
	for _, a := range localAddrs {
		if a != "" && strings.Contains(msg, a) {
			return true
		}
	}
	return false
}

// localAddresses returns the preview keys' addresses, for telling a fork-only
// creation failure from a real one.
func (r *Runner) localAddresses() []string {
	out := make([]string, 0, len(r.Voters))
	for _, v := range r.Voters {
		if a, err := r.Keys.Address(v); err == nil {
			out = append(out, a)
		}
	}
	return out
}

// proposalStatusOutcome corrects a successful transaction's outcome with the
// page of the proposal it executed, and returns the status it decided on. It is
// the one place both paths decide what a page means, so a REPLACED or
// unreadable page cannot be success here and "unknown" there (S1).
func proposalStatusOutcome(out *report.Outcome, pageKey, page string) string {
	if out == nil || !out.Success {
		return ""
	}
	st, why := proposalStatus(page)
	switch st {
	case "ACCEPTED", "EXECUTED":
		// executed (the accepted status stays after execution)
	case "DENIED":
		out.Success = false
		out.Error = "the proposal was not executed: GovDAO marked it DENIED" + why
	case "REPLACED":
		// The page says this proposal was not created by the current DAO
		// implementation: executing it replaced that implementation, and the
		// new one does not know the proposal. It ran. The caller adds
		// report.ImplReplacedEvent so the note flags the swap (S9).
	case "OPEN":
		out.Success = false
		out.Error = "the proposal was not executed: it is still open for votes"
	default:
		// The transaction landed but the page says nothing this code can
		// read. Calling that a success would hide a proposal that did
		// nothing; report the outcome as unknown.
		out.Success = false
		out.Error = "unknown outcome: cannot tell whether the proposal executed; no accepted, denied or open status on " + pageKey
	}
	return st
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
	// An implementation-upgrade proposal is executed and then rendered by the
	// NEW implementation, which does not know it. The page cannot say ACCEPTED,
	// but its sentence proves the swap happened after this proposal was created.
	case strings.Contains(strings.ToLower(page), "not created by the current govdao implementation"):
		return "REPLACED", ""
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

// ProposalStatus exposes proposalStatus so shadow mode reads mainnet's GovDAO
// page with the same rules a preview uses. Empty means "no status this code
// can read".
func ProposalStatus(page string) (status, reason string) {
	return proposalStatus(page)
}

// waitAfter waits until the chain has committed a block after the execution,
// then Settle longer. The validator set is updated at the end of the block, so
// a snapshot taken in the same block as the transaction can miss it.
func (r *Runner) waitAfter(c *rpc.Client, res fork.TxResult) {
	waitCommitted(c, res.Height, r.Settle)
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
	return createVoteExecuteBody(r.Keys, r.Voters, body)
}

// createVote creates the proposal in body and casts every voter's YES. A
// creation failure is returned as an empty pid plus the transaction result, so
// the caller can show it as the preview; other errors are harness problems.
func (r *Runner) createVote(body []byte) (string, fork.TxResult, error) {
	return createVote(r.Keys, r.Voters, body, r.logf)
}

// createVoteExecuteBody is the setup path shared by a proposal preview and a
// -tx preview (where -setup-proposal models authority that must already hold).
func createVoteExecuteBody(keys Keys, voters []string, body []byte) (string, error) {
	pid, res, err := createVote(keys, voters, body, func(string, ...any) {})
	if err != nil {
		return "", err
	}
	if pid == "" {
		return "", fmt.Errorf("creating the proposal fails: %s", res.Error)
	}
	ex := keys.Call(voters[0], daoPkgPath, "ExecuteProposal", pid)
	if !ex.OK {
		return "", fmt.Errorf("execute proposal %s: %s", pid, ex.Error)
	}
	return pid, nil
}

// createVote creates the proposal in body with keys and casts every voter's
// YES. A creation failure is returned as an empty pid plus the transaction
// result, so the caller can show it as the preview; other errors are harness
// problems.
func createVote(keys Keys, voters []string, body []byte, logf func(string, ...any)) (string, fork.TxResult, error) {
	file, cleanup, err := shortName(body)
	if err != nil {
		return "", fork.TxResult{}, err
	}
	defer cleanup()

	create := keys.Run(voters[0], file)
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
	for _, v := range voters {
		res := keys.Call(v, daoPkgPath, "MustVoteOnProposalSimple", pid, "YES")
		if res.OK {
			continue
		}
		if alreadyVoted(res.Error) {
			// A MsgRun may vote while creating the proposal; the same voter
			// then cannot vote again.
			logf("vote %s: already voted", v)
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

// attrsOf turns a chain event's attributes into the map the report keeps, so a
// rule can read the halt height or the parameter key instead of only the event
// type.
func attrsOf(e fork.Event) map[string]string {
	if len(e.Attrs) == 0 {
		return nil
	}
	out := make(map[string]string, len(e.Attrs))
	for _, a := range e.Attrs {
		out[a.Key] = a.Value
	}
	return out
}

// setupPaths lists the setup packages' paths, for the packages snapshot.
func setupPaths(pkgs []Pkg) []string {
	out := make([]string, 0, len(pkgs))
	for _, p := range pkgs {
		out = append(out, p.Path)
	}
	return out
}

// setupAddresses returns the account addresses named in the source of the
// packages a preview deploys. A proposal's executor may live in that source and
// pay an address that appears only there (a treasury drain, for example), so
// the recipient's balance has to be in the snapshot plan even though the target
// body never carries the literal.
//
// Test files are skipped because the chain does not deploy them; a missing or
// unreadable file is ignored, since the deploy step already fails loudly if the
// package cannot be read.
func setupAddresses(pkgs []Pkg) []string {
	var out []string
	for _, p := range pkgs {
		entries, err := os.ReadDir(p.Dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".gno") || strings.HasSuffix(name, "_test.gno") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(p.Dir, name))
			if err != nil {
				continue
			}
			out = append(out, touch.Addresses(string(b))...)
		}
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
	head := "reset " + strconv.FormatFloat(t.Reset, 'f', 1, 64) + "s, node up " + strconv.FormatFloat(t.NodeUp, 'f', 1, 64) + "s"
	if t.Warm {
		head = "warm node (started before the run)"
	}
	return head + ", sign " + strconv.FormatFloat(t.Setup, 'f', 1, 64) +
		"s, broadcast+snapshots " + strconv.FormatFloat(t.Run, 'f', 1, 64) +
		"s, total " + strconv.FormatFloat(t.Total, 'f', 1, 64) + "s"
}
