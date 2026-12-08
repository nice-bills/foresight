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
	out, err := p.Exec.Execute(msgs)
	if err != nil {
		return nil, fmt.Errorf("execute: %w", err)
	}
	after, err := Snapshot(p.Node, pages, plan.Addrs)
	if err != nil {
		return nil, fmt.Errorf("after: %w", err)
	}
	if len(out.Touched) == 0 {
		out.Touched = plan.Realms
	}
	return report.Build(title, before, after, out, p.Rules), nil
}

// ValidatorsKey is the pseudo-page holding the consensus validator set.
const ValidatorsKey = "chain:validators"

// Snapshot records pages and balances from a node.
func Snapshot(c *rpc.Client, pages, addrs []string) (report.Snapshot, error) {
	h, _, err := c.Height()
	if err != nil {
		return report.Snapshot{}, err
	}
	s := report.Snapshot{Height: h, Pages: map[string]string{}, Balances: map[string]map[string]int64{}}
	for _, key := range pages {
		if key == ValidatorsKey {
			out, err := c.Validators()
			if err != nil {
				// Without the validator set the note cannot say whether the
				// consensus set changed, and an error string diffed against a
				// real set would invent a HIGH "validator change". Fail loudly.
				return s, fmt.Errorf("%s: %w", key, err)
			}
			s.Pages[key] = out
			continue
		}
		pkg, path, _ := strings.Cut(key, ":")
		out, err := c.Render(pkg, path)
		if err != nil {
			// a realm that does not exist yet renders as missing, so a
			// deploy shows up as "appeared" rather than as an error page
			if missingPage(err) {
				continue
			}
			out = "(render error: " + err.Error() + ")"
		}
		s.Pages[key] = out
	}
	for _, a := range addrs {
		b, err := c.Balances(a)
		if err != nil {
			return s, fmt.Errorf("balance %s: %w", a, err)
		}
		s.Balances[a] = b
	}
	return s, nil
}

// missingPage reports whether a render error means the realm or package does
// not exist (yet), rather than that rendering it failed.
func missingPage(err error) bool {
	m := strings.ToLower(err.Error())
	for _, s := range []string{
		"not found",      // package not found: <pkg>
		"does not exist", // account/realm does not exist
		"unknown package",
		"unknown import path",
		"no such package",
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
