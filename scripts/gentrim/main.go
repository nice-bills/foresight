// gentrim: stream-trim a huge gno.land genesis.json (3.26M balances) and append replay txs.
//
// Usage:
//
//	gentrim -genesis genesis.json[.gz] -addrs allow.txt -txs a.jsonl,b.jsonl -extra-txs x.jsonl -out out.json
//
// app_state.balances is filtered to addresses listed in -addrs (one per line), or
// copied whole with -keep-all-balances (then -addrs is not needed). Every other
// field is copied verbatim (as raw JSON), and app_state.txs is the original
// genesis txs followed by the lines of each -txs file and of -extra-txs. Peak
// memory is about the size of the genesis txs array (tens of MB), not the balances.
package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func expect(dec *json.Decoder, want json.Delim) {
	t, err := dec.Token()
	must(err)
	if d, ok := t.(json.Delim); !ok || d != want {
		must(fmt.Errorf("expected %v got %v", want, t))
	}
}

func main() {
	genesis := flag.String("genesis", "", "source genesis (.json or .json.gz)")
	addrsF := flag.String("addrs", "", "allowlist file, one address per line")
	keepAll := flag.Bool("keep-all-balances", false, "copy every gen account balance (ignore -addrs)")
	txsF := flag.String("txs", "", "comma separated jsonl files appended to app_state.txs")
	noBaseTxs := flag.Bool("no-base-txs", false, "drop the source genesis app_state.txs (chunked replay: only chunk 0 applies them)")
	extraF := flag.String("extra-txs", "", "jsonl appended last (migration txs)")
	out := flag.String("out", "", "output genesis")
	extraBal := flag.String("extra-balances", "", "file of 'addr=NNNugnot' lines appended to balances")
	validators := flag.String("validators", "", "file with raw JSON array replacing the genesis validators (optional)")
	chainID := flag.String("chain-id", "", "override chain_id (optional)")
	initialHeight := flag.Int64("initial-height", 0, "set genesis initial_height and app_state.initial_height (optional)")
	topupF := flag.String("topup", "", "file of 'addr=NNNugnot' lines appended to balances only for addresses with no genesis balance")
	genesisTime := flag.String("genesis-time", "", "override genesis_time, RFC3339 (optional)")
	gasMode := flag.String("gas-replay-mode", "", "app_state.gas_replay_mode: source|strict (optional)")
	flag.Parse()

	allow := map[string]bool{}
	if !*keepAll {
		af, err := os.Open(*addrsF)
		must(err)
		sc := bufio.NewScanner(af)
		for sc.Scan() {
			if l := strings.TrimSpace(sc.Text()); l != "" {
				allow[l] = true
			}
		}
		af.Close()
	}

	f, err := os.Open(*genesis)
	must(err)
	var r io.Reader = bufio.NewReaderSize(f, 1<<20)
	if strings.HasSuffix(*genesis, ".gz") {
		gz, err := gzip.NewReader(r)
		must(err)
		r = gz
	}
	dec := json.NewDecoder(r)

	of, err := os.Create(*out)
	must(err)
	w := bufio.NewWriterSize(of, 1<<20)

	expect(dec, '{')
	w.WriteString("{")
	firstTop := true
	seenInit, seenGas := false, false
	seenTopInit := false
	kept, total := 0, 0
	seen := map[string]bool{}
	for dec.More() {
		kt, err := dec.Token()
		must(err)
		key := kt.(string)
		if !firstTop {
			w.WriteString(",")
		}
		firstTop = false
		kb, _ := json.Marshal(key)
		w.Write(kb)
		w.WriteString(":")
		if key != "app_state" {
			var raw json.RawMessage
			must(dec.Decode(&raw))
			if key == "validators" && *validators != "" {
				vb, err := os.ReadFile(*validators)
				must(err)
				raw = json.RawMessage(vb)
			}
			if key == "genesis_time" && *genesisTime != "" {
				raw, _ = json.Marshal(*genesisTime)
			}
			if key == "initial_height" && *initialHeight > 0 {
				raw, _ = json.Marshal(fmt.Sprint(*initialHeight))
				seenTopInit = true
			}
			if key == "chain_id" && *chainID != "" {
				raw, _ = json.Marshal(*chainID)
			}
			w.Write(raw)
			continue
		}
		expect(dec, '{')
		w.WriteString("{")
		firstApp := true
		for dec.More() {
			kt, err := dec.Token()
			must(err)
			akey := kt.(string)
			if !firstApp {
				w.WriteString(",")
			}
			firstApp = false
			ab, _ := json.Marshal(akey)
			w.Write(ab)
			w.WriteString(":")
			switch akey {
			case "balances":
				expect(dec, '[')
				w.WriteString("[")
				first := true
				for dec.More() {
					var raw json.RawMessage
					must(dec.Decode(&raw))
					total++
					var s string
					if json.Unmarshal(raw, &s) != nil {
						must(fmt.Errorf("balance entry not a string: %.80s", raw))
					}
					addr := s
					if i := strings.IndexByte(s, '='); i >= 0 {
						addr = s[:i]
					}
					if !*keepAll && !allow[addr] {
						continue
					}
					seen[addr] = true
					if !first {
						w.WriteString(",")
					}
					first = false
					w.Write(raw)
					kept++
				}
				expect(dec, ']')
				if *topupF != "" {
					tb, err := os.ReadFile(*topupF)
					must(err)
					for _, l := range strings.Split(string(tb), "\n") {
						l = strings.TrimSpace(l)
						if l == "" {
							continue
						}
						addr := l[:strings.IndexByte(l, '=')]
						if seen[addr] {
							continue
						}
						seen[addr] = true
						if !first {
							w.WriteString(",")
						}
						first = false
						jb, _ := json.Marshal(l)
						w.Write(jb)
						kept++
					}
				}
				if *extraBal != "" {
					eb, err := os.ReadFile(*extraBal)
					must(err)
					for _, l := range strings.Split(string(eb), "\n") {
						if l = strings.TrimSpace(l); l != "" {
							// Never add a second balance for the same address: a
							// duplicate line in the genesis array is how corpus
							// signers once got their top-up replaced by a smaller
							// value and 98 replay txs failed for insufficient funds.
							addr := l
							if i := strings.IndexByte(l, '='); i >= 0 {
								addr = l[:i]
							}
							if seen[addr] {
								continue
							}
							seen[addr] = true
							if !first {
								w.WriteString(",")
							}
							first = false
							jb, _ := json.Marshal(l)
							w.Write(jb)
							kept++
						}
					}
				}
				w.WriteString("]")
			case "txs":
				expect(dec, '[')
				w.WriteString("[")
				first := true
				n := 0
				for dec.More() {
					var raw json.RawMessage
					must(dec.Decode(&raw))
					if *noBaseTxs {
						continue
					}
					if !first {
						w.WriteString(",\n")
					}
					first = false
					w.Write(raw)
					n++
				}
				expect(dec, ']')
				fmt.Fprintf(os.Stderr, "genesis txs kept: %d\n", n)
				appendFiles := []string{}
				for _, p := range strings.Split(*txsF, ",") {
					if p != "" {
						appendFiles = append(appendFiles, p)
					}
				}
				if *extraF != "" {
					appendFiles = append(appendFiles, *extraF)
				}
				for _, p := range appendFiles {
					fh, err := os.Open(p)
					must(err)
					br := bufio.NewReaderSize(fh, 1<<20)
					cnt := 0
					for {
						line, err := br.ReadBytes('\n')
						if len(strings.TrimSpace(string(line))) > 0 {
							if !first {
								w.WriteString(",\n")
							}
							first = false
							w.WriteString(strings.TrimSpace(string(line)))
							cnt++
						}
						if err == io.EOF {
							break
						}
						must(err)
					}
					fh.Close()
					fmt.Fprintf(os.Stderr, "appended %d txs from %s\n", cnt, p)
				}
				w.WriteString("]")
			default:
				var raw json.RawMessage
				must(dec.Decode(&raw))
				if akey == "initial_height" && *initialHeight > 0 {
					raw, _ = json.Marshal(fmt.Sprint(*initialHeight))
					seenInit = true
				}
				if akey == "gas_replay_mode" && *gasMode != "" {
					raw, _ = json.Marshal(*gasMode)
					seenGas = true
				}
				w.Write(raw)
			}
		}
		expect(dec, '}')
		if *initialHeight > 0 && !seenInit {
			w.WriteString(`,"initial_height":"` + fmt.Sprint(*initialHeight) + `"`)
		}
		if *gasMode != "" && !seenGas {
			w.WriteString(`,"gas_replay_mode":"` + *gasMode + `"`)
		}
		w.WriteString("}")
	}
	if *initialHeight > 0 && !seenTopInit {
		w.WriteString(`,"initial_height":"` + fmt.Sprint(*initialHeight) + `"`)
	}
	w.WriteString("}\n")
	must(w.Flush())
	must(of.Close())
	fmt.Fprintf(os.Stderr, "balances: kept %d of %d\n", kept, total)
}
