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
	Keys   fork.Keys
	Voters []string // key names; the first creates proposals
	Rules  []report.Rule
	Log    func(format string, a ...any)
	// Setup packages deployed (by the first voter) before the proposal is
	// created, e.g. a realm that holds the proposal's executor.
	Setup []Pkg
}

// Pkg is a package to deploy: a directory and its path.
type Pkg struct{ Dir, Path string }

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
type Timings struct{ Reset, NodeUp, Setup, Run, Total float64 }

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
	file, cleanup, err := shortName(body)
	if err != nil {
		return nil, tm, err
	}
	defer cleanup()

	if err := r.Node.Reset(); err != nil {
		return nil, tm, err
	}
	lap(&tm.Reset)
	if err := r.Node.Start(90 * time.Second); err != nil {
		return nil, tm, err
	}
	defer r.Node.Stop()
	lap(&tm.NodeUp)

	c := rpc.New(r.Node.RPC)
	for _, p := range r.Setup {
		if res := r.Keys.AddPkg(r.Voters[0], p.Dir, p.Path); !res.OK {
			return nil, tm, fmt.Errorf("deploy %s: %s", p.Path, res.Error)
		}
	}
	create := r.Keys.Run(r.Voters[0], file)
	if !create.OK {
		// the proposal cannot even be created: that is the preview
		n := report.Build(title, report.Snapshot{}, report.Snapshot{},
			report.Outcome{Success: false, Error: "creating the proposal fails: " + create.Error, GasUsed: create.GasUsed}, r.Rules)
		return n, tm, nil
	}
	pid := ""
	for _, e := range create.Events {
		if e.Type == "ProposalCreated" {
			pid = e.Attr("id")
		}
	}
	if pid == "" {
		return nil, tm, fmt.Errorf("no ProposalCreated event; output: %s", create.Raw)
	}
	for _, v := range r.Voters {
		res := r.Keys.Call(v, "gno.land/r/gov/dao", "MustVoteOnProposalSimple", pid, "YES")
		if !res.OK && !strings.Contains(res.Error, "already voted") {
			r.logf("vote %s: %s", v, res.Error)
		}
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
		return "", nil, err
	}
	return f, func() { os.RemoveAll(dir) }, nil
}

// String formats timings.
func (t Timings) String() string {
	return "reset " + strconv.FormatFloat(t.Reset, 'f', 1, 64) + "s, node up " + strconv.FormatFloat(t.NodeUp, 'f', 1, 64) +
		"s, create+vote " + strconv.FormatFloat(t.Setup, 'f', 1, 64) + "s, execute+snapshots " + strconv.FormatFloat(t.Run, 'f', 1, 64) +
		"s, total " + strconv.FormatFloat(t.Total, 'f', 1, 64) + "s"
}
