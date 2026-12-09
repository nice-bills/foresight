package preview

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nice-bills/foresight/internal/fork"
	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/touch"
)

// fakeChain is a stateful stand-in for the fork's JSON-RPC: pages, balances,
// live packages, block height and the consensus validator set.
type fakeChain struct {
	mu         sync.Mutex
	pages      map[string]string // "pkg:path" -> render
	balances   map[string]string // address -> coins string
	live       map[string]bool   // package -> importable
	params     map[string]string // "<module>:<sub>:<name>" -> amino value
	qeval      map[string]string // "pkg.expr" -> value
	height     int64
	validators string
	// renderErr / balanceErr / paramErr / qevalErr map a key to a per-query
	// error message; renderErrOnce fails the first query only.
	renderErr     map[string]string
	renderErrOnce map[string]string
	balanceErr    map[string]string
	paramErr      map[string]string
	qevalErr      map[string]string
	validatorsE   bool
	renderQueries map[string]int
	url           string
}

func newFakeChain(t *testing.T) *fakeChain {
	t.Helper()
	c := &fakeChain{
		pages:         map[string]string{},
		balances:      map[string]string{},
		live:          map[string]bool{},
		params:        map[string]string{},
		qeval:         map[string]string{},
		height:        100,
		validators:    "g1old power 60\n",
		renderErr:     map[string]string{},
		renderErrOnce: map[string]string{},
		balanceErr:    map[string]string{},
		paramErr:      map[string]string{},
		qevalErr:      map[string]string{},
		renderQueries: map[string]int{},
	}
	srv := httptest.NewServer(http.HandlerFunc(c.serve))
	t.Cleanup(srv.Close)
	c.url = srv.URL
	return c
}

func (c *fakeChain) setPage(key, page string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pages[key] = page
}

func (c *fakeChain) page(key string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pages[key]
}

func (c *fakeChain) queries(key string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.renderQueries[key]
}

func (c *fakeChain) serve(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Method string            `json:"method"`
		Params map[string]string `json:"params"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	c.mu.Lock()
	defer c.mu.Unlock()
	var result any
	switch req.Method {
	case "status":
		result = map[string]any{
			"node_info": map[string]any{"network": "fork"},
			"sync_info": map[string]any{"latest_block_height": fmt.Sprint(c.height)},
		}
	case "validators":
		if c.validatorsE {
			json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "validators unavailable"}})
			return
		}
		result = map[string]any{"validators": []map[string]any{
			{"address": strings.Fields(c.validators)[0], "voting_power": strings.Fields(c.validators)[2]},
		}}
	case "abci_query":
		data, _ := base64.StdEncoding.DecodeString(req.Params["data"])
		base := map[string]any{}
		switch {
		case req.Params["path"] == "vm/qrender":
			pkg, path, _ := strings.Cut(string(data), ":")
			key := pkg + ":" + path
			c.renderQueries[key]++
			if msg, ok := c.renderErrOnce[key]; ok {
				delete(c.renderErrOnce, key)
				base["Error"] = msg
				base["Log"] = msg
			} else if msg, ok := c.renderErr[key]; ok {
				base["Error"] = msg
				base["Log"] = msg
			} else if page, ok := c.pages[key]; ok {
				base["Data"] = []byte(page)
			} else {
				base["Error"] = "package not found: " + pkg
				base["Log"] = "package not found: " + pkg
			}
		case req.Params["path"] == "vm/qeval":
			expr := string(data)
			if msg, ok := c.qevalErr[expr]; ok {
				base["Error"] = msg
				base["Log"] = msg
			} else if v, ok := c.qeval[expr]; ok {
				base["Data"] = []byte(v)
			}
		case strings.HasPrefix(req.Params["path"], "params/"):
			key := strings.TrimPrefix(req.Params["path"], "params/")
			if msg, ok := c.paramErr[key]; ok {
				base["Error"] = msg
				base["Log"] = msg
			} else if v, ok := c.params[key]; ok {
				base["Data"] = []byte(v)
			}
		case req.Params["path"] == "vm/qfile":
			pkg := string(data)
			if c.live[pkg] {
				base["Data"] = []byte("package " + pkg)
			} else {
				base["Error"] = "package not found: " + pkg
				base["Log"] = "package not found: " + pkg
			}
		case strings.HasPrefix(req.Params["path"], "bank/balances/"):
			addr := strings.TrimPrefix(req.Params["path"], "bank/balances/")
			if msg, ok := c.balanceErr[addr]; ok {
				base["Error"] = msg
				base["Log"] = msg
				break
			}
			coins, ok := c.balances[addr]
			if !ok {
				coins = ""
			}
			base["Data"] = []byte(`"` + coins + `"`)
		}
		result = map[string]any{"response": map[string]any{"ResponseBase": base}}
	}
	json.NewEncoder(w).Encode(map[string]any{"result": result})
}

func (c *fakeChain) rpc() *rpc.Client { return rpc.New(c.url) }

// fakeRunnerNode is a fork.Node that is always started and serves fakeChain.
type fakeRunnerNode struct {
	url          string
	resets       int
	starts       int
	stops        int
	failReset    error
	failStart    error
	failStartMsg string
	ownErr       error
	checkedSince int64
}

func (n *fakeRunnerNode) CheckOwn(since int64) error {
	n.checkedSince = since
	return n.ownErr
}

func (n *fakeRunnerNode) Reset() error {
	n.resets++
	return n.failReset
}

func (n *fakeRunnerNode) Start(time.Duration) error {
	n.starts++
	if n.failStart != nil {
		return n.failStart
	}
	if n.failStartMsg != "" {
		return fmt.Errorf("%s", n.failStartMsg)
	}
	return nil
}

func (n *fakeRunnerNode) Stop()          { n.stops++ }
func (n *fakeRunnerNode) RPCURL() string { return n.url }

// fakeKeys is scripted gnokey. A nil hook succeeds.
type fakeKeys struct {
	chain   *fakeChain
	addrs   map[string]string
	addrErr error
	run     func(key, file string) fork.TxResult
	call    func(key, pkg, fn string, args ...string) fork.TxResult
	addPkg  func(key, dir, pkgPath string) fork.TxResult
	enable  func(key, dir, pkgPath string, height int64) fork.TxResult
	calls   []string
}

func (k *fakeKeys) record(s string) {
	k.calls = append(k.calls, s)
}

func (k *fakeKeys) Run(key, file string) fork.TxResult {
	k.record("run " + key)
	if k.run != nil {
		return k.run(key, file)
	}
	return fork.TxResult{OK: true}
}

func (k *fakeKeys) Call(key, pkg, fn string, args ...string) fork.TxResult {
	k.record("call " + key + " " + pkg + "." + fn + " " + strings.Join(args, " "))
	if k.call != nil {
		return k.call(key, pkg, fn, args...)
	}
	return fork.TxResult{OK: true}
}

func (k *fakeKeys) AddPkg(key, dir, pkgPath string) fork.TxResult {
	k.record("addpkg " + pkgPath)
	if k.addPkg != nil {
		return k.addPkg(key, dir, pkgPath)
	}
	return fork.TxResult{OK: true, Height: 50}
}

func (k *fakeKeys) EnablePkg(key, dir, pkgPath string, height int64) fork.TxResult {
	k.record(fmt.Sprintf("enablepkg %s %d", pkgPath, height))
	if k.enable != nil {
		return k.enable(key, dir, pkgPath, height)
	}
	return fork.TxResult{OK: true}
}

func (k *fakeKeys) Address(name string) (string, error) {
	k.record("address " + name)
	if k.addrErr != nil {
		return "", k.addrErr
	}
	if a, ok := k.addrs[name]; ok {
		return a, nil
	}
	return "g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul", nil
}

func created(id string) fork.TxResult {
	return fork.TxResult{OK: true, GasUsed: 5, Height: 1, Events: []fork.Event{{
		Type: "ProposalCreated",
		Attrs: []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		}{{Key: "id", Value: id}},
	}}}
}

func bodyFile(t *testing.T) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "proposal.gno")
	if err := os.WriteFile(f, []byte("package main\n\nfunc main(cur realm) {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

// runState wires a runner to a fake chain. The target proposal is #7.
type runState struct {
	chain *fakeChain
	node  *fakeRunnerNode
	keys  *fakeKeys
	run   *Runner
	logs  *[]string
}

func newRunState(t *testing.T) *runState {
	t.Helper()
	chain := newFakeChain(t)
	chain.setPage("gno.land/r/gov/dao:7",
		"### Title: Set power\n\n### Stats\n\n- **PROPOSAL HAS BEEN ACCEPTED**\n- YES PERCENT: 100%\n")
	chain.setPage("gno.land/r/gov/dao/memberstore/v0:members",
		"## Members\n\n| T1 | g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul |\n")
	chain.setPage("gno.land/r/gov/dao/treasury/v0:", "### main Banker\n\n| ugnot | 5000 |\n")
	chain.setPage("gno.land/r/sys/validators/v2:", "## Valset\n- #0: g1old (60)\n")
	chain.balances[touch.RealmAddress("gno.land/r/gov/dao")] = "5000ugnot"
	chain.balances[touch.RealmAddress("gno.land/r/gov/dao/treasury/v0")] = "9000ugnot"
	node := &fakeRunnerNode{url: chain.url}
	keys := &fakeKeys{chain: chain, addrs: map[string]string{
		"fs1": "g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul",
		"fs2": "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp",
		"fs3": "g1manfred47kzduec920z88wfr64ylksmdcedlf5",
	}}
	keys.run = func(key, file string) fork.TxResult {
		if _, err := os.Stat(file); err != nil {
			t.Errorf("run body file: %v", err)
		}
		chain.mu.Lock()
		chain.height++
		chain.mu.Unlock()
		return created("7")
	}
	keys.call = func(key, pkg, fn string, args ...string) fork.TxResult {
		if fn != "ExecuteProposal" {
			return fork.TxResult{OK: true}
		}
		// what the proposal does: the validator set and the run realm's page
		chain.mu.Lock()
		chain.height += 2
		chain.validators = "g1old power 1\n"
		chain.mu.Unlock()
		chain.setPage("gno.land/r/sys/validators/v2:", "## Valset\n- #0: g1old (1)\n")
		chain.setPage("gno.land/r/gov/dao/treasury/v0:", "### main Banker\n\n| ugnot | 4000 |\n")
		chain.balances[touch.RealmAddress("gno.land/r/gov/dao")] = "4000ugnot"
		return fork.TxResult{OK: true, GasUsed: 9, Height: 1, Events: []fork.Event{
			{Type: "storage", PkgPath: "gno.land/r/sys/validators/v0"},
		}}
	}
	logs := &[]string{}
	r := &Runner{
		Node: node, Keys: keys, Voters: []string{"fs1", "fs2", "fs3"},
		Rules: report.DefaultRules(1_000_000_000), Settle: time.Millisecond,
		Log: func(f string, a ...any) { *logs = append(*logs, fmt.Sprintf(f, a...)) },
	}
	return &runState{chain: chain, node: node, keys: keys, run: r, logs: logs}
}

func TestProposalEndToEnd(t *testing.T) {
	s := newRunState(t)
	n, tm, err := s.run.Proposal("Set power", bodyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if !n.Outcome.Success {
		t.Fatalf("outcome: %+v", n.Outcome)
	}
	if !strings.Contains(n.Title, "GovDAO #7") {
		t.Fatalf("title %q", n.Title)
	}
	if tm.Total <= 0 || tm.NodeUp < 0 {
		t.Fatalf("timings %+v", tm)
	}
	var sensitive, validatorDiff bool
	for _, f := range n.Flags {
		if f.Rule == "sensitive-realm" && strings.Contains(f.Message, "validator") {
			sensitive = true
		}
	}
	for _, p := range n.Pages {
		if p.Key == ValidatorsKey && strings.Contains(p.Unified, "power 1") {
			validatorDiff = true
		}
		if p.Key == "gno.land/r/gov/dao:" {
			t.Fatal("the GovDAO list page must not be watched")
		}
	}
	if !sensitive || !validatorDiff {
		t.Fatalf("flags %+v pages %+v", n.Flags, n.Pages)
	}
	if s.node.resets != 1 || s.node.starts != 1 || s.node.stops != 1 {
		t.Fatalf("node lifecycle: %+v", s.node)
	}
	if !strings.Contains(strings.Join(s.keys.calls, "\n"), "call fs1 gno.land/r/gov/dao.ExecuteProposal 7") {
		t.Fatalf("calls: %v", s.keys.calls)
	}
	if len(n.Balances) != 1 || n.Balances[0].Delta != -1000 {
		t.Fatalf("balances %+v", n.Balances)
	}
	if strings.Contains(n.Markdown(), "Changes the GovDAO treasury") == false {
		t.Fatalf("treasury page change not flagged:\n%s", n.Markdown())
	}
}

// ExecuteProposal returns false without an error when the proposal was never
// accepted. The page then still says "open for votes"; the note must not call
// that a success with no changes.
func TestProposalNotAccepted(t *testing.T) {
	s := newRunState(t)
	s.chain.setPage("gno.land/r/gov/dao:7", "### Stats\n\n- **Proposal is open for votes**\n- YES PERCENT: 40%\n")
	s.keys.call = func(key, pkg, fn string, args ...string) fork.TxResult {
		if fn == "ExecuteProposal" {
			s.chain.mu.Lock()
			s.chain.height += 2
			s.chain.mu.Unlock()
			return fork.TxResult{OK: true, Height: 1}
		}
		return fork.TxResult{OK: true}
	}
	n, _, err := s.run.Proposal("not passed", bodyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if n.Outcome.Success {
		t.Fatal("unexecuted proposal reported as success")
	}
	if !strings.Contains(n.Outcome.Error, "still open for votes") {
		t.Fatalf("error %q", n.Outcome.Error)
	}
}

// A transaction that landed but whose proposal page carries no status we can
// read is unknown, not a clean success: assuming success hides a no-op.
func TestProposalUnreadableStatusIsUnknown(t *testing.T) {
	s := newRunState(t)
	s.chain.setPage("gno.land/r/gov/dao:7", "### Title: Set power\n")
	s.keys.call = func(key, pkg, fn string, args ...string) fork.TxResult {
		if fn == "ExecuteProposal" {
			s.chain.mu.Lock()
			s.chain.height += 2
			s.chain.mu.Unlock()
			return fork.TxResult{OK: true, Height: 1}
		}
		return fork.TxResult{OK: true}
	}
	n, _, err := s.run.Proposal("opaque", bodyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if n.Outcome.Success || !strings.Contains(n.Outcome.Error, "unknown outcome") {
		t.Fatalf("%+v", n.Outcome)
	}
}

// An implementation-upgrade proposal replaces the DAO, so the new
// implementation renders "not created by the current govDAO implementation" for
// it. The execute tx landed and the page proves the swap, so that is a success
// (with the authority change flagged HIGH), not an unknown failure.
func TestProposalImplUpgradeIsExecuted(t *testing.T) {
	s := newRunState(t)
	s.chain.setPage("gno.land/r/gov/dao:7",
		"# Proposal #7 not available\n\nThis proposal was not created by the current govDAO implementation, so it has no voting status here.\n")
	s.chain.qeval["gno.land/r/gov/dao.AllowedDAOs()"] = `(slice[("gno.land/r/gov/dao/impl/v0" string)] []string)`
	s.keys.call = func(key, pkg, fn string, args ...string) fork.TxResult {
		if fn != "ExecuteProposal" {
			return fork.TxResult{OK: true}
		}
		s.chain.mu.Lock()
		s.chain.height += 2
		s.chain.qeval["gno.land/r/gov/dao.AllowedDAOs()"] = `(slice[("gno.land/r/gov/dao/impl/v0" string),("gno.land/r/x/attacker" string)] []string)`
		s.chain.mu.Unlock()
		return fork.TxResult{OK: true, Height: 1}
	}
	n, _, err := s.run.Proposal("upgrade", bodyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if !n.Outcome.Success {
		t.Fatalf("an implementation swap reported as failure: %+v", n.Outcome)
	}
	var allowed bool
	for _, f := range n.Flags {
		if f.Severity == report.High && strings.Contains(f.Message, "authority") {
			allowed = true
		}
	}
	if !allowed {
		t.Fatalf("authority change not flagged: %+v", n.Flags)
	}
	if !hasFlag(n, "dao-impl-replaced") {
		t.Fatalf("implementation swap not flagged by itself: %+v", n.Flags)
	}
}

// B1: a halt proposal changes a chain parameter no realm renders. Its event
// attributes must reach the rules, which flag the halt height as HIGH even
// when every watched page is unchanged.
func TestProposalHaltEventFlag(t *testing.T) {
	s := newRunState(t)
	s.keys.call = func(key, pkg, fn string, args ...string) fork.TxResult {
		if fn != "ExecuteProposal" {
			return fork.TxResult{OK: true}
		}
		s.chain.mu.Lock()
		s.chain.height += 2
		s.chain.mu.Unlock()
		return fork.TxResult{OK: true, Height: 1, Events: []fork.Event{{
			Type:    "set_halt",
			PkgPath: "gno.land/r/sys/params",
			Attrs: []struct {
				Key   string `json:"key"`
				Value string `json:"value"`
			}{{Key: "height", Value: "2000000"}, {Key: "min_version", Value: "v1.9.0"}},
		}}}
	}
	n, _, err := s.run.Proposal("halt", bodyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	var halt bool
	for _, f := range n.Flags {
		if f.Rule == "halt" && f.Severity == report.High &&
			strings.Contains(f.Message, "2000000") && strings.Contains(f.Message, "v1.9.0") {
			halt = true
		}
	}
	if !halt {
		t.Fatalf("halt event not flagged: %+v", n.Flags)
	}
}

// A denied proposal carries GovDAO's REASON line into the note.
func TestProposalDeniedReason(t *testing.T) {
	s := newRunState(t)
	s.chain.setPage("gno.land/r/gov/dao:7",
		"### Stats\n\n- **PROPOSAL HAS BEEN DENIED**\nREASON: execution failed: boom\n- YES PERCENT: 100%\n")
	s.keys.call = func(key, pkg, fn string, args ...string) fork.TxResult {
		if fn == "ExecuteProposal" {
			s.chain.mu.Lock()
			s.chain.height += 2
			s.chain.mu.Unlock()
			return fork.TxResult{OK: true, Height: 1}
		}
		return fork.TxResult{OK: true}
	}
	n, _, err := s.run.Proposal("denied", bodyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if n.Outcome.Success || !strings.Contains(n.Outcome.Error, "execution failed: boom") {
		t.Fatalf("%+v", n.Outcome)
	}
}

// Every proposal note must say the T1 store is a fork artifact: a proposal
// that names a real mainnet member fails by construction, not because the
// chain would reject it.
func TestProposalNoteCarriesMemberSwapCaveat(t *testing.T) {
	s := newRunState(t)
	n, _, err := s.run.Proposal("Set power", bodyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	md := n.Markdown()
	if !strings.Contains(md, "## Fork artifacts") || !strings.Contains(md, "member not found") {
		t.Fatalf("caveat missing:\n%s", md)
	}
	if len(n.Caveats) != 1 {
		t.Fatalf("caveats: %q", n.Caveats)
	}
}

// An unreadable proposal page after execution is unknown, not success.
func TestProposalUnknownStatusIsNotSuccess(t *testing.T) {
	s := newRunState(t)
	s.chain.setPage("gno.land/r/gov/dao:7", "### Stats\n\n- something this version does not say\n")
	n, _, err := s.run.Proposal("unknown", bodyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if n.Outcome.Success || !strings.Contains(n.Outcome.Error, "cannot tell whether the proposal executed") {
		t.Fatalf("%+v", n.Outcome)
	}
}

func TestProposalCreationFails(t *testing.T) {
	s := newRunState(t)
	s.keys.run = func(key, file string) fork.TxResult {
		return fork.TxResult{OK: false, Error: "proposal creation must be done directly by a user", Height: 0}
	}
	n, _, err := s.run.Proposal("bad", bodyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if n.Outcome.Success || !strings.Contains(n.Outcome.Error, "creating the proposal fails") {
		t.Fatalf("%+v", n.Outcome)
	}
	if !strings.Contains(n.Outcome.Error, "done directly by a user") {
		t.Fatalf("original error lost: %q", n.Outcome.Error)
	}
	// X1: this path used to skip every caveat and the height, so the watcher's
	// note for the live proposal #21 was a bare HIGH "FAILS".
	if len(n.Caveats) != 1 || n.Caveats[0] != memberSwapCaveat {
		t.Fatalf("caveats = %q, want only the membership caveat", n.Caveats)
	}
	if n.Height != s.chain.height {
		t.Fatalf("note height = %d, want the fork height %d", n.Height, s.chain.height)
	}
	if !hasFlag(n, "fails") {
		t.Fatalf("a creation failure must stay a HIGH fails flag: %+v", n.Flags)
	}
}

// A creation failure that the member swap caused says so, so the reader is not
// told the proposal fails on mainnet. This is the recorded shape of #21.
func TestProposalCreationFailsOnForkPrecondition(t *testing.T) {
	s := newRunState(t)
	s.keys.run = func(key, file string) fork.TxResult {
		return fork.TxResult{OK: false, Error: "refusing to propose a run_submitters allowlist that omits the proposer " +
			"g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul: a non-empty list that names nobody who can create a proposal cannot be changed back"}
	}
	n, _, err := s.run.Proposal("allowlist", bodyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Caveats) != 2 || n.Caveats[0] != memberSwapCaveat || n.Caveats[1] != creationForkCaveat {
		t.Fatalf("caveats = %q, want the membership and fork-only creation caveats", n.Caveats)
	}
	if !strings.Contains(n.Markdown(), "Creation failed on a fork-only precondition") {
		t.Fatalf("markdown lacks the fork-only caveat:\n%s", n.Markdown())
	}
}

func TestForkOnlyCreationFailure(t *testing.T) {
	local := []string{"g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul"}
	for _, c := range []struct {
		msg  string
		want bool
	}{
		{"member not found: T1", true},
		{"refusing to propose a run_submitters allowlist that omits the proposer g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul", true},
		{"proposal creation must be done directly by a user", false},
		{"insufficient funds", false},
	} {
		if got := forkOnlyCreationFailure(c.msg, local); got != c.want {
			t.Errorf("%q: got %v, want %v", c.msg, got, c.want)
		}
	}
}

func hasFlag(n *report.Note, rule string) bool {
	for _, f := range n.Flags {
		if f.Rule == rule {
			return true
		}
	}
	return false
}

func TestProposalMissingCreatedEvent(t *testing.T) {
	s := newRunState(t)
	s.keys.run = func(key, file string) fork.TxResult {
		return fork.TxResult{OK: true, Raw: "no events here"}
	}
	_, _, err := s.run.Proposal("x", bodyFile(t))
	if err == nil || !strings.Contains(err.Error(), "no ProposalCreated event") {
		t.Fatalf("%v", err)
	}
}

// A vote that fails for a real reason must abort the preview: ignoring it used
// to produce a note that looked like a clean no-op.
func TestProposalVoteFails(t *testing.T) {
	s := newRunState(t)
	s.keys.call = func(key, pkg, fn string, args ...string) fork.TxResult {
		if fn == "MustVoteOnProposalSimple" && key == "fs2" {
			return fork.TxResult{OK: false, Error: "voter is not a GovDAO member"}
		}
		return fork.TxResult{OK: true}
	}
	_, _, err := s.run.Proposal("x", bodyFile(t))
	if err == nil || !strings.Contains(err.Error(), "vote fs2 on proposal 7") {
		t.Fatalf("%v", err)
	}
}

// A membership body may vote while creating the proposal; the same key's later
// YES is "already voted", which is fine.
func TestProposalAlreadyVoted(t *testing.T) {
	s := newRunState(t)
	s.keys.call = func(key, pkg, fn string, args ...string) fork.TxResult {
		if fn == "MustVoteOnProposalSimple" && key == "fs1" {
			return fork.TxResult{OK: false, Error: "already voted on proposal"}
		}
		if fn == "ExecuteProposal" {
			s.chain.mu.Lock()
			s.chain.height += 2
			s.chain.mu.Unlock()
			return fork.TxResult{OK: true, Height: 1}
		}
		return fork.TxResult{OK: true}
	}
	if _, _, err := s.run.Proposal("x", bodyFile(t)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(*s.logs, "\n"), "already voted") {
		t.Fatalf("logs %v", s.logs)
	}
}

// A deploy parked by the "inert" policy is approved and enabled, once.
func TestDeployParkedThenSecondUsesSameApprover(t *testing.T) {
	s := newRunState(t)
	path := "gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix"
	s.keys.addPkg = func(key, dir, pkgPath string) fork.TxResult {
		return fork.TxResult{OK: true, Height: 50}
	}
	grants := 0
	s.keys.run = func(key, file string) fork.TxResult {
		b, _ := os.ReadFile(file)
		if strings.Contains(string(b), "pkg_approvers") {
			grants++
			return created("5") // the approver proposal
		}
		return created("7")
	}
	s.keys.call = func(key, pkg, fn string, args ...string) fork.TxResult {
		if fn == "ExecuteProposal" {
			s.chain.mu.Lock()
			s.chain.height += 2
			s.chain.mu.Unlock()
		}
		return fork.TxResult{OK: true, Height: 1}
	}
	s.keys.enable = func(key, dir, pkgPath string, height int64) fork.TxResult {
		s.chain.mu.Lock()
		s.chain.live[pkgPath] = true
		s.chain.mu.Unlock()
		return fork.TxResult{OK: true}
	}
	s.run.Setup = []Pkg{{Dir: "/realm", Path: path}, {Dir: "/realm2", Path: "gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/other"}}
	if _, _, err := s.run.Proposal("deploy", bodyFile(t)); err != nil {
		t.Fatal(err)
	}
	if grants != 1 {
		t.Fatalf("approver grant ran %d times, want 1", grants)
	}
	calls := strings.Join(s.keys.calls, "\n")
	if !strings.Contains(calls, "enablepkg "+path+" 50") {
		t.Fatalf("enable missing:\n%s", calls)
	}
	if strings.Count(calls, "enablepkg") != 2 {
		t.Fatalf("both parked packages must be enabled:\n%s", calls)
	}
}

func (k *fakeKeys) callsString() string { return strings.Join(k.calls, "\n") }

// A chain without the inert policy makes a deploy live at once: no approver
// proposal, no enable.
func TestDeployPermissionless(t *testing.T) {
	s := newRunState(t)
	path := "gno.land/r/x/y"
	s.chain.mu.Lock()
	s.chain.live[path] = true
	s.chain.mu.Unlock()
	grants := 0
	s.keys.run = func(key, file string) fork.TxResult {
		b, _ := os.ReadFile(file)
		if strings.Contains(string(b), "pkg_approvers") {
			grants++
		}
		return created("7")
	}
	s.run.Setup = []Pkg{{Dir: "/realm", Path: path}}
	if _, _, err := s.run.Proposal("deploy", bodyFile(t)); err != nil {
		t.Fatal(err)
	}
	calls := strings.Join(s.keys.calls, "\n")
	if strings.Contains(calls, "enablepkg") || grants != 0 {
		t.Fatalf("permissionless deploy asked for approval (grants %d):\n%s", grants, calls)
	}
	for _, p := range s.run.Setup {
		if !strings.Contains(calls, "addpkg "+p.Path) {
			t.Fatalf("addpkg missing:\n%s", calls)
		}
	}
}

func TestDeployFails(t *testing.T) {
	s := newRunState(t)
	s.keys.addPkg = func(key, dir, pkgPath string) fork.TxResult {
		return fork.TxResult{OK: false, Error: "out of gas"}
	}
	s.run.Setup = []Pkg{{Dir: "/realm", Path: "gno.land/r/x/y"}}
	if _, _, err := s.run.Proposal("deploy", bodyFile(t)); err == nil || !strings.Contains(err.Error(), "deploy gno.land/r/x/y") {
		t.Fatalf("%v", err)
	}
}

func TestEnableStillNotLive(t *testing.T) {
	s := newRunState(t)
	s.keys.run = func(key, file string) fork.TxResult {
		b, _ := os.ReadFile(file)
		if strings.Contains(string(b), "pkg_approvers") {
			return created("5")
		}
		return created("7")
	}
	s.run.Setup = []Pkg{{Dir: "/realm", Path: "gno.land/r/x/y"}}
	if _, _, err := s.run.Proposal("deploy", bodyFile(t)); err == nil || !strings.Contains(err.Error(), "still not live") {
		t.Fatalf("%v", err)
	}
}

func TestMakeApproverAddressError(t *testing.T) {
	s := newRunState(t)
	s.keys.addrErr = fmt.Errorf("gnokey list failed")
	s.run.Setup = []Pkg{{Dir: "/realm", Path: "gno.land/r/x/y"}}
	if _, _, err := s.run.Proposal("deploy", bodyFile(t)); err == nil || !strings.Contains(err.Error(), "approve deploys") {
		t.Fatalf("%v", err)
	}
}

// S6: a node that another process took over mid-run must fail the preview
// before the "after" snapshot, instead of describing the other chain.
func TestProposalRechecksTheNodeBeforeAfter(t *testing.T) {
	s := newRunState(t)
	s.node.ownErr = errors.New("another node took the port")
	_, _, err := s.run.Proposal("x", bodyFile(t))
	if err == nil || !strings.Contains(err.Error(), "another node took the port") {
		t.Fatalf("err = %v", err)
	}
	if s.node.checkedSince == 0 {
		t.Fatal("CheckOwn was not called before the after snapshot")
	}
}

func TestNodeStartFailure(t *testing.T) {
	s := newRunState(t)
	s.node.failStartMsg = "node did not start making blocks"
	if _, _, err := s.run.Proposal("x", bodyFile(t)); err == nil || !strings.Contains(err.Error(), "did not start") {
		t.Fatalf("%v", err)
	}
	// Start failed after systemd-run launched the unit: the run must stop it
	// rather than leave a half-started ~2GB node behind (S12).
	if s.node.stops == 0 {
		t.Fatal("a failed start must still stop the unit it may have launched")
	}
}

func TestSetupProposalFailure(t *testing.T) {
	s := newRunState(t)
	s.keys.run = func(key, file string) fork.TxResult { return created("3") }
	s.keys.call = func(key, pkg, fn string, args ...string) fork.TxResult {
		if fn == "ExecuteProposal" && args[0] == "3" {
			return fork.TxResult{OK: false, Error: "not authorized"}
		}
		return fork.TxResult{OK: true}
	}
	s.run.SetupProposals = []string{bodyFile(t)}
	if _, _, err := s.run.Proposal("x", bodyFile(t)); err == nil || !strings.Contains(err.Error(), "setup") {
		t.Fatalf("%v", err)
	}
}

// S9: with the allowlist text already unchanged, the only evidence of an
// implementation swap is the page. The note must still be flagged HIGH.
func TestImplSwapWithNoVisibleDiffIsFlagged(t *testing.T) {
	s := newRunState(t)
	s.keys.call = func(key, pkg, fn string, args ...string) fork.TxResult {
		if fn != "ExecuteProposal" {
			return fork.TxResult{OK: true}
		}
		// The new DAO renders the proposal page; nothing else changes.
		s.chain.setPage("gno.land/r/gov/dao:7",
			"# Proposal #7 not available\n\nThis proposal was not created by the current govDAO implementation, so it has no voting status here.\n")
		return fork.TxResult{OK: true, Height: 1}
	}
	n, _, err := s.run.Proposal("swap", bodyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if !n.Outcome.Success {
		t.Fatalf("a swap reported as failure: %+v", n.Outcome)
	}
	if !hasFlag(n, "dao-impl-replaced") {
		t.Fatalf("the swap has no flag: %+v", n.Flags)
	}
}

func TestProposalStatusParsing(t *testing.T) {
	cases := []struct{ page, status, reason string }{
		{"- **PROPOSAL HAS BEEN ACCEPTED**", "ACCEPTED", ""},
		{"- **PROPOSAL HAS BEEN DENIED**\nREASON: execution failed: boom", "DENIED", ": execution failed: boom"},
		{"- **Proposal is open for votes**", "OPEN", ""},
		{"# Proposal #31 not available\n\nThis proposal was not created by the current govDAO implementation, so it has no voting status here.", "REPLACED", ""},
		{"Status: ACCEPTED", "ACCEPTED", ""},
		{"Status: REJECTED", "DENIED", ""},
		{"Status: ACTIVE", "OPEN", ""},
		{"", "", ""},
		{"(render error: timeout)", "", ""},
	}
	for _, c := range cases {
		st, why := proposalStatus(c.page)
		if st != c.status || why != c.reason {
			t.Fatalf("%q: got %q %q, want %q %q", c.page, st, why, c.status, c.reason)
		}
	}
}

func TestHelpers(t *testing.T) {
	if !alreadyVoted("Already Voted on proposal") || alreadyVoted("not a member") {
		t.Fatal("alreadyVoted")
	}
	if got := withoutKey([]string{"a:", "b:"}, "a:"); len(got) != 1 || got[0] != "b:" {
		t.Fatalf("%v", got)
	}
	if got := dedup([]string{"a", "b", "a"}); len(got) != 2 {
		t.Fatalf("%v", got)
	}
	if got := touched([]fork.Event{{Type: "x"}, {Type: "s", PkgPath: "r/a"}, {Type: "s", PkgPath: "r/a"}}, []string{"fallback"}); len(got) != 1 || got[0] != "r/a" {
		t.Fatalf("%v", got)
	}
	if got := touched([]fork.Event{{Type: "coin_spent"}}, []string{"fallback"}); len(got) != 1 || got[0] != "fallback" {
		t.Fatalf("%v", got)
	}
	file, cleanup, err := shortName([]byte("package main\n"))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(file) != "main.gno" {
		t.Fatalf("%q", file)
	}
	cleanup()
	if _, err := os.Stat(filepath.Dir(file)); !os.IsNotExist(err) {
		t.Fatal("shortName did not clean up")
	}
}

// S6: a payout to one of the preview's own keys (the fork's GovDAO members)
// must appear, labelled, and the preview key's fee must not read as the
// proposal's effect. The body names the recipient only as a g1 literal, the
// way a treasury payment does.
func TestProposalKeepsOwnKeyRecipientAndFee(t *testing.T) {
	s := newRunState(t)
	const fs2Addr = "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"
	const fs1Addr = "g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul"
	body := filepath.Join(t.TempDir(), "pay.gno")
	src := "package main\n\nfunc main(cur realm) {\n\t// pay " + fs2Addr + " from the treasury\n}\n"
	if err := os.WriteFile(body, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	s.chain.balances[fs2Addr] = "1000ugnot"
	s.chain.balances[fs1Addr] = "5000000ugnot"
	inner := s.keys.call
	s.keys.call = func(key, pkg, fn string, args ...string) fork.TxResult {
		res := inner(key, pkg, fn, args...)
		if fn != "ExecuteProposal" {
			return res
		}
		// The proposal pays fs2 100 ugnot; the chain charges the executor the
		// preview fee, which is not part of the effect.
		s.chain.balances[fs2Addr] = "1100ugnot"
		s.chain.balances[fs1Addr] = "4000000ugnot"
		return res
	}
	n, _, err := s.run.Proposal("pay", body)
	if err != nil {
		t.Fatal(err)
	}
	var fs2, fs1 *report.BalanceChange
	for i := range n.Balances {
		switch n.Balances[i].Address {
		case fs2Addr:
			fs2 = &n.Balances[i]
		case fs1Addr:
			fs1 = &n.Balances[i]
		}
	}
	if fs2 == nil || fs2.Delta != 100 {
		t.Fatalf("the recipient's row is missing or wrong: %+v", n.Balances)
	}
	if fs1 != nil {
		t.Fatalf("a fee-only row for the preview key must be dropped: %+v", *fs1)
	}
	if got := n.Fees[fs1Addr]; got != fork.CallFeeUGNOT {
		t.Fatalf("fee not reported: %v", n.Fees)
	}
	md := n.Markdown()
	for _, want := range []string{"preview key fs2 (voter)", "excludes the 1000000 ugnot fee"} {
		if !strings.Contains(md, want) {
			t.Fatalf("note lacks %q:\n%s", want, md)
		}
	}
}

func TestSetupProposalMissingFile(t *testing.T) {
	s := newRunState(t)
	s.run.SetupProposals = []string{filepath.Join(t.TempDir(), "nope.gno")}
	if _, _, err := s.run.Proposal("x", bodyFile(t)); err == nil || !strings.Contains(err.Error(), "setup") {
		t.Fatalf("%v", err)
	}
}

func TestTimingsString(t *testing.T) {
	got := (Timings{Reset: 0.1, NodeUp: 21.4, Setup: 3, Run: 28.3, Total: 28.3}).String()
	for _, want := range []string{"reset 0.1s", "node up 21.4s", "create+vote 3.0s", "execute+snapshots 28.3s", "total 28.3s"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q missing %q", got, want)
		}
	}
}

// A creation failure inside a setup proposal is an error, not a note.
func TestSetupProposalCreationFails(t *testing.T) {
	s := newRunState(t)
	s.keys.run = func(key, file string) fork.TxResult { return fork.TxResult{OK: false, Error: "nope"} }
	s.run.SetupProposals = []string{bodyFile(t)}
	if _, _, err := s.run.Proposal("x", bodyFile(t)); err == nil || !strings.Contains(err.Error(), "creating the proposal fails") {
		t.Fatalf("%v", err)
	}
}

// S12: a cancelled run (Ctrl-C) returns at once and stops the node this run
// started instead of running transactions or leaving it up.
func TestProposalCancelStopsTheNode(t *testing.T) {
	s := newRunState(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := s.run.ProposalCtx(ctx, "x", bodyFile(t))
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if s.node.stops == 0 {
		t.Fatal("a cancelled run left its node running")
	}
	if len(s.keys.calls) != 0 {
		t.Fatalf("a cancelled run still sent transactions: %v", s.keys.calls)
	}
}

// A setup realm's source can name the beneficiary of the proposal's effect.
// The target body does not carry that literal, so setupAddresses must read the
// deployed source or the recipient's balance row is missing from the note.
func TestSetupAddressesReadsDeployedSource(t *testing.T) {
	dir := t.TempDir()
	const want1 = "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"
	const want2 = "g1667atzp3l9zpgt3z8lv0hdmezeauyd2w7ncecy"
	const testOnly = "g1manfred47kzduec920z88wfr64ylksmdcedlf5"
	if err := os.WriteFile(filepath.Join(dir, "drain.gno"), []byte(
		"package drain\n\nconst a = address(\""+want1+"\")\nvar b = \""+want2+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "drain_test.gno"), []byte(
		"package drain\n\nconst c = address(\""+testOnly+"\")\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(want1), 0o644); err != nil {
		t.Fatal(err)
	}
	got := setupAddresses([]Pkg{{Dir: dir}})
	seen := map[string]bool{}
	for _, a := range got {
		seen[a] = true
	}
	if !seen[want1] || !seen[want2] {
		t.Fatalf("setupAddresses = %v, want both %s and %s", got, want1, want2)
	}
	if seen[testOnly] {
		t.Fatalf("setupAddresses read a _test.gno file: %v", got)
	}
	if len(got) != 2 {
		t.Fatalf("setupAddresses = %v, want exactly the two source addresses", got)
	}
}
