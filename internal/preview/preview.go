// Package preview runs one transaction on a chain copy and writes the note:
// plan what to watch, snapshot, execute, snapshot again, compare.
package preview

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
	"github.com/nice-bills/foresight/internal/touch"
)

// Executor runs messages on the chain copy and reports the outcome.
// Implementations: gnokey against a local fork node (see gnokey.go).
type Executor interface {
	Execute(msgs []touch.Msg) (report.Outcome, error)
}

// Preview is one run.
type Preview struct {
	Node  *rpc.Client
	Exec  Executor
	Rules []report.Rule
	Extra []string // extra page keys to watch
}

// Run previews msgs and returns the note.
func (p *Preview) Run(title string, msgs []touch.Msg) (*report.Note, error) {
	plan := touch.For(msgs)
	pages := append(plan.Pages, p.Extra...)
	before, err := Snapshot(p.Node, pages, plan.Addrs)
	if err != nil {
		return nil, fmt.Errorf("before: %w", err)
	}
	RecordPackages(&before, p.Node, plan.Pkgs)
	out, err := p.Exec.Execute(msgs)
	if err != nil {
		return nil, fmt.Errorf("execute: %w", err)
	}
	after, err := Snapshot(p.Node, pages, plan.Addrs)
	if err != nil {
		return nil, fmt.Errorf("after: %w", err)
	}
	RecordPackages(&after, p.Node, plan.Pkgs)
	if len(out.Touched) == 0 {
		out.Touched = plan.Realms
	}
	return report.Build(title, before, after, out, p.Rules), nil
}

// ValidatorsKey is the pseudo-page holding the consensus validator set.
const ValidatorsKey = touch.ValidatorsKey

// Snapshot records pages and balances from a node. A page that does not exist
// yet is absent from the snapshot (so a deploy shows as "appeared"), and any
// other failure fails the snapshot: an error string recorded as page text would
// be diffed as a change and invent findings.
func Snapshot(c *rpc.Client, pages, addrs []string) (report.Snapshot, error) {
	return SnapshotAt(c, pages, addrs, 0)
}

// SnapshotAt is Snapshot at a historical block height (0 means the head). It is
// how shadow mode takes the same "before" and "after" pictures a preview takes,
// but on mainnet's own state.
func SnapshotAt(c *rpc.Client, pages, addrs []string, height int64) (report.Snapshot, error) {
	h := height
	if h <= 0 {
		var err error
		h, _, err = c.Height()
		if err != nil {
			return report.Snapshot{}, err
		}
	}
	s := report.Snapshot{Height: h, Pages: map[string]string{}, Balances: map[string]map[string]int64{}}
	for _, key := range pages {
		page, missing, err := PageAt(c, key, h)
		if err != nil {
			return s, fmt.Errorf("%s: %w", key, err)
		}
		if missing {
			// a realm that does not exist yet renders as missing, so a deploy
			// shows up as "appeared" rather than as an error page
			continue
		}
		s.Pages[key] = page
	}
	for _, a := range addrs {
		var (
			b   map[string]int64
			err error
		)
		if height > 0 {
			b, err = c.BalancesAt(a, h)
		} else {
			b, err = c.Balances(a)
		}
		if err != nil {
			return s, fmt.Errorf("balance %s: %w", a, err)
		}
		s.Balances[a] = b
	}
	return s, nil
}

// PageAt resolves one page key at a block height, the same way a preview
// resolves it: a realm render, or the state query behind a pseudo-page. A
// missing realm is (empty, true, nil) — not an error.
func PageAt(c *rpc.Client, key string, height int64) (page string, missing bool, err error) {
	return snapshotPage(c, key, height)
}

// RecordPackages marks which of pkgs exist on the chain, so a deploy that
// happened between two snapshots shows as a new package.
func RecordPackages(s *report.Snapshot, c *rpc.Client, pkgs []string) {
	for _, p := range pkgs {
		if c.PackageLive(p) {
			s.Packages = append(s.Packages, p)
		}
	}
}

// snapshotPage resolves one page key, retrying once: a transient RPC failure
// must never be turned into page text. A realm that does not exist is reported
// as missing, which is not an error. A pseudo-page has no "missing" state: any
// failure (including one that says "not found") fails the snapshot, because an
// empty params or authority list would diff as a real change.
func snapshotPage(c *rpc.Client, key string, height int64) (page string, missing bool, err error) {
	pseudo := isPseudoPage(key)
	for attempt := 0; attempt < 2; attempt++ {
		page, err = queryPage(c, key, height)
		if err == nil {
			return page, false, nil
		}
		if !pseudo && missingPage(err) {
			return "", true, nil
		}
	}
	return "", false, err
}

// isPseudoPage reports whether key is resolved by a state query rather than a
// realm render.
func isPseudoPage(key string) bool {
	switch key {
	case touch.ValidatorsKey, touch.ParamsKey, touch.GovDAOAllowedKey, touch.GovDAOImplKey:
		return true
	}
	return false
}

// queryPage reads one page key, resolving the pseudo-pages that hold state no
// realm renders. Height 0 means the node's head.
func queryPage(c *rpc.Client, key string, height int64) (string, error) {
	at := func(fn func() (string, error), fnAt func() (string, error)) (string, error) {
		if height > 0 {
			return fnAt()
		}
		return fn()
	}
	switch key {
	case touch.ValidatorsKey:
		return at(c.Validators, func() (string, error) { return c.ValidatorsAt(height) })
	case touch.ParamsKey:
		return at(func() (string, error) { return c.Params(touch.ParamKeys) },
			func() (string, error) { return c.ParamsAt(touch.ParamKeys, height) })
	case touch.GovDAOAllowedKey:
		return at(func() (string, error) { return c.Eval(daoPkgPath, "AllowedDAOs()") },
			func() (string, error) { return c.EvalAt(daoPkgPath, "AllowedDAOs()", height) })
	case touch.GovDAOImplKey:
		return at(func() (string, error) { return c.EvalType(daoPkgPath, "dao") },
			func() (string, error) { return c.EvalTypeAt(daoPkgPath, "dao", height) })
	}
	pkg, path, _ := strings.Cut(key, ":")
	if height > 0 {
		return c.RenderAt(pkg, path, height)
	}
	return c.Render(pkg, path)
}

// missingPage reports whether a render error means the realm or package does
// not exist (yet), or has no Render function, rather than that rendering it
// failed.
func missingPage(err error) bool {
	m := strings.ToLower(err.Error())
	for _, s := range []string{
		"package not found", // the node's message for a missing package
		"does not exist",    // account/realm does not exist
		"unknown package",
		"unknown import path",
		"no such package",
		"render function not declared", // a package, not a realm: nothing to diff
		// The JSON-RPC wire form of the same error is the amino type name, e.g.
		// "gno.land/r/x:: vm.NoRenderDeclError{abciError:vm.abciError{}}".
		// Without this, watching a real realm that declares no Render (the
		// h_grant_dao_authority fixture names gno.land/r/gnops/valopers/
		// proposal, which exists and has none) fails the whole preview.
		"norenderdeclerror",
	} {
		if strings.Contains(m, s) {
			return true
		}
	}
	return false
}

// MsgsFromTx parses one tx-exports line ({"tx":{"msg":[...]}}) or a bare
// amino std.Tx into messages.
func MsgsFromTx(raw []byte) ([]touch.Msg, error) {
	var wrap struct {
		Tx  json.RawMessage `json:"tx"`
		Msg json.RawMessage `json:"msg"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return nil, err
	}
	body := raw
	if len(wrap.Tx) > 0 {
		body = wrap.Tx
	}
	var tx struct {
		Msg []struct {
			Type    string   `json:"@type"`
			Caller  string   `json:"caller"`
			Creator string   `json:"creator"`
			PkgPath string   `json:"pkg_path"`
			Func    string   `json:"func"`
			From    string   `json:"from_address"`
			To      string   `json:"to_address"`
			Args    []string `json:"args"`
			Package *struct {
				Path  string `json:"path"`
				Files []struct {
					Name string `json:"name"`
					Body string `json:"body"`
				} `json:"files"`
			} `json:"package"`
		} `json:"msg"`
	}
	if err := json.Unmarshal(body, &tx); err != nil {
		return nil, err
	}
	var out []touch.Msg
	for _, m := range tx.Msg {
		tm := touch.Msg{Caller: first(m.Caller, m.Creator, m.From), PkgPath: m.PkgPath, Func: m.Func, To: m.To, Args: m.Args}
		switch m.Type {
		case "/vm.m_call":
			tm.Type = "call"
		case "/vm.m_run":
			tm.Type = "run"
		case "/vm.m_addpkg":
			tm.Type = "addpkg"
		case "/bank.MsgSend":
			tm.Type = "send"
		default:
			tm.Type = m.Type
		}
		if m.Package != nil {
			if tm.Type == "addpkg" {
				tm.PkgPath = m.Package.Path
			}
			for _, f := range m.Package.Files {
				if strings.HasSuffix(f.Name, ".gno") && !strings.HasSuffix(f.Name, "_test.gno") {
					tm.Files = append(tm.Files, f.Body)
				}
			}
		}
		out = append(out, tm)
	}
	return out, nil
}

func first(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}
