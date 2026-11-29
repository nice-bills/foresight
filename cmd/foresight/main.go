// Command foresight previews what a gno.land transaction would change.
//
//	foresight snapshot -rpc URL -page pkg:path ... -addr g1... > snap.json
//	foresight note -before b.json -after a.json -outcome o.json -title T [-json]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/nice-bills/foresight/internal/backtest"
	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/rpc"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "snapshot":
		err = cmdSnapshot(os.Args[2:])
	case "note":
		err = cmdNote(os.Args[2:])
	case "backtest":
		err = cmdBacktest(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "foresight:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: foresight snapshot|note|backtest [flags]")
	os.Exit(2)
}

// Snapshot captures the given pages and balances from a node.
func Snapshot(c *rpc.Client, pages, addrs []string) (report.Snapshot, error) {
	h, _, err := c.Height()
	if err != nil {
		return report.Snapshot{}, err
	}
	s := report.Snapshot{Height: h, Pages: map[string]string{}, Balances: map[string]map[string]int64{}}
	for _, p := range pages {
		pkg, path, _ := strings.Cut(p, ":")
		out, err := c.Render(pkg, path)
		if err != nil {
			out = "(render error: " + err.Error() + ")"
		}
		s.Pages[pkg+":"+path] = out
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

func cmdSnapshot(args []string) error {
	fs := flag.NewFlagSet("snapshot", flag.ExitOnError)
	url := fs.String("rpc", "https://rpc.gno.land", "node RPC URL")
	var pages, addrs multi
	fs.Var(&pages, "page", "pkgpath:renderpath (repeatable)")
	fs.Var(&addrs, "addr", "address to record balances of (repeatable)")
	fs.Parse(args)
	s, err := Snapshot(rpc.New(*url), pages, addrs)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(s)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func cmdNote(args []string) error {
	fs := flag.NewFlagSet("note", flag.ExitOnError)
	bf := fs.String("before", "", "before snapshot JSON")
	af := fs.String("after", "", "after snapshot JSON")
	of := fs.String("outcome", "", "outcome JSON (optional; default success)")
	title := fs.String("title", "transaction", "note title")
	asJSON := fs.Bool("json", false, "print JSON instead of markdown")
	large := fs.Int64("large", 1_000_000_000, "ugnot outflow that counts as large")
	fs.Parse(args)
	var before, after report.Snapshot
	if err := readJSON(*bf, &before); err != nil {
		return err
	}
	if err := readJSON(*af, &after); err != nil {
		return err
	}
	out := report.Outcome{Success: true}
	if *of != "" {
		if err := readJSON(*of, &out); err != nil {
			return err
		}
	}
	n := report.Build(*title, before, after, out, report.DefaultRules(*large))
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(struct {
			*report.Note
			Digest string `json:"digest"`
		}{n, n.Digest()})
	}
	fmt.Print(n.Markdown())
	fmt.Printf("\n_Report digest: `%s`_\n", n.Digest())
	return nil
}

func cmdBacktest(args []string) error {
	fs := flag.NewFlagSet("backtest", flag.ExitOnError)
	tf := fs.String("truth", "data/corpus/failed.jsonl", "what mainnet said (JSONL)")
	pf := fs.String("pred", "", "Foresight's predictions (JSONL: hash, success, error)")
	fs.Parse(args)
	truth, err := backtest.ReadJSONL(*tf)
	if err != nil {
		return err
	}
	var preds []backtest.Result
	if *pf != "" {
		if preds, err = backtest.ReadJSONL(*pf); err != nil {
			return err
		}
	}
	fmt.Print(backtest.Compare(truth, preds).Markdown())
	return nil
}
