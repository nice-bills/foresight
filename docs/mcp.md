# Use Foresight from your agent

```sh
curl -fsSL https://raw.githubusercontent.com/nice-bills/foresight/main/scripts/install.sh | sh -s -- --client claude
```

The installer clones the public repository and builds the CLI. `foresight setup`
checks Go, the Gno toolchain and the local fork. The fork base is about 153 MB;
see [rebuild-cache.md](rebuild-cache.md) for its public-source recipe. MCP uses
standard input and output; diagnostic logs go to standard error.

## Tools

| Tool | What it does | Example prompt |
|---|---|---|
| `preview_proposal` | Simulates a GovDAO proposal on the local fork. | “What changes if proposal 31 executes?” |
| `preview_call` | Simulates a realm function call. | “What would `Post("hello", "0")` change?” |
| `preview_tx` | Simulates a transaction file, signed with a local stand-in key. | “Preview `testdata/txs/send.json`.” |
| `predict_tx` | Reports whether a transaction fails on the local fork, with the historical base rate. | “Will `tx.json` fail?” |
| `list_recent_proposals` | Lists recent mainnet proposals. | “What is GovDAO voting on?” |
| `latest_notes` | Previews proposals on the latest GovDAO list page. | “Show me the latest proposals with previews.” |
| `watch_once` | Finds proposal ids newer than the last pass and previews each one. | “Check for new proposals and preview them.” |
| `read_note` | Reads one published note. | “Read note 7 from the Onyx testnet.” |
| `compare_notes` | Reads the notes realm proposal page and compares publisher digests. | “Do publishers agree on proposal 31?” |
| `explain_flags` | Explains every red-flag rule in plain language. | “What does `param-delegated` mean?” |
| `snapshot` | Reads selected pages and balances from an RPC endpoint. | “Snapshot the DAO members page.” |
| `backtest` | Compares prediction files with known outcomes. | “Score these predictions against the failed corpus.” |
| `shadow_report` | Summarizes the saved shadow scoreboard. | “How accurate were past notes?” |
| `shadow_score` | Checks saved notes against executed mainnet proposals and updates the local scoreboard. | “Score the saved watcher notes.” |
| `publish_note` | Simulates publishing by default; confirmed broadcasts are restricted to Onyx testnet. | “Simulate publishing this note for proposal 31.” |
| `status` | Checks setup and names repair commands. | “Is the fork cache ready?” |

Every preview returns Markdown for an agent to explain and structured JSON for
other tools. Paths such as transaction files, proposal files, corpora and the
shadow scoreboard must resolve inside the configured Foresight checkout.

### Example prompts and answers

**“Should I vote yes on proposal 31?”** The agent calls `preview_proposal` with
`{"proposal_id":31}` and explains the note. Example answer: “The local copy
executes it and reports a HIGH validator-set warning. The copy is not exact;
validator power and GovDAO member data are local values. This is evidence for
your decision, not a vote recommendation.”

**“Is this transaction safe?”** The agent calls `preview_tx` with a repository
relative `tx_file`. Example answer: “The local simulation succeeds and shows no
HIGH flags. It uses a stand-in account and cannot prove the real sender's
sequence, signature, balance or current chain state.”

**“Will this transaction fail?”** `predict_tx` uses the same local simulation.
In the full mainnet replay, the detector reaches **8.07% precision** against a
**0.22% failure base rate**, with a 2.29% false-alarm rate. It still produces
many false alarms. Example answer: “The fork says it fails with this error, but
Foresight's failure prediction is weak; verify the transaction independently.”

**“Do publishers agree on proposal 31?”** `compare_notes` reads the testnet
proposal page. Example answer: “The report digests match, so the stored report
contents agree. That does not show that either report matches mainnet.”

**“What do these flags mean?”** `explain_flags` returns short descriptions.
Example answer: “`param-delegated` means another realm can now control a chain
setting. It is a warning to inspect the exact setting and recipient.”

**“Can you publish this note?”** `publish_note` simulates unless
`confirm: true`; confirmed broadcasts always target `onyx-1` and the official
Onyx testnet RPC. The server never accepts a mainnet target. The response
suppresses password, seed and private-key output.

### One more prompt and answer for every tool

- `preview_proposal` — “What changes in proposal 31?” → “The local fork reports these page and balance changes, plus the listed flags. Its member and validator values are local.”
- `preview_call` — “Preview `Post("hello", "0")` on the reaper realm.” → “The stand-in call succeeds/fails with the shown error and changes these pages. The stand-in is not your account.”
- `preview_tx` — “Preview `testdata/txs/send.json`.” → “The fork simulation says it succeeds/fails. The note lists the effects; this does not verify the original signer.”
- `predict_tx` — “Will `testdata/txs/send.json` fail?” → “The local fork reports success/failure. At mainnet's 0.22% failure rate, historical precision is 8.07%; this is a weak signal.”
- `list_recent_proposals` — “What is GovDAO voting on?” → “Here are the recent proposal ids, titles and statuses read from mainnet.”
- `latest_notes` — “Show me previews for the latest proposals.” → “Here are the local previews for the latest list page; each has the fork's caveats.”
- `watch_once` — “Do one GovDAO watch pass.” → “This pass found proposals newer than the last saved pass and returned previews. It does not keep running.”
- `read_note` — “Read note 7 from Onyx.” → “Here is note 7 as stored on the testnet; it is a publisher's claim.”
- `compare_notes` — “Compare publishers' notes for proposal 31.” → “These stored report digests match/do not match. Matching digests only mean the reports agree.”
- `explain_flags` — “What does `param-set` mean?” → “The proposal changes a chain setting or the list of code submitters. Inspect the exact value in the note.”
- `snapshot` — “Read the DAO members page.” → “Here is the current page text from the selected RPC; this is a snapshot, not a preview.”
- `backtest` — “Score `predictions.jsonl` against the failed corpus.” → “Here is the score calculated from the supplied files; it describes those files, not all future transactions.”
- `shadow_report` — “Summarize the saved shadow score.” → “Here is how many stored note claims were confirmed, wrong or unverifiable.”
- `shadow_score` — “Check saved notes against executed proposals.” → “This pass added N score records to the local scoreboard for notes that were executed.”
- `publish_note` — “Simulate publishing note.json for proposal 31.” → “The Onyx testnet publish call was simulated; nothing was broadcast.”
- `status` — “Is my setup ready?” → “The status lists each required file, the reachable fork height when available, and commands for missing pieces.”

## Setup by client

`foresight mcp install --client NAME` prints a diff before writing a config.
Use `--dry-run` to print only. Existing non-Foresight server entries are kept;
an existing Foresight entry is left for the user to edit explicitly.

- **Claude Code:** the command runs `claude mcp add --scope user foresight --
  <absolute path>/bin/foresight mcp -root <checkout>` for you (with `--dry-run` it
  only prints it). If `claude` is not on PATH it prints the command to run later.
  [Claude MCP docs](https://code.claude.com/docs/en/mcp).
- **Cursor:** merges `~/.cursor/mcp.json`, under `mcpServers`.
  [Cursor MCP docs](https://cursor.com/docs/mcp).
- **Codex:** adds an `[mcp_servers.foresight]` section to
  `~/.codex/config.toml`. [Codex config reference](https://developers.openai.com/codex/config-reference/).
- **GitHub Copilot CLI** (`--client vscode`): merges `~/.copilot/mcp-config.json`, under
  `mcpServers`, with `type: "stdio"`. VS Code itself keeps MCP servers in its own
  `mcp.json`; add the same command there by hand.

Example JSON entry:

```json
{
  "mcpServers": {
    "foresight": {
      "command": "/absolute/path/foresight/bin/foresight",
      "args": ["mcp", "-root", "/absolute/path/foresight"]
    }
  }
}
```

## Safety and limits

- Previews run against a local fork and do not send transactions.
- The fork is close to mainnet, not exact. Replay outcome match is 97.69%
  overall and 93.89% for smart-contract calls; later state can drift.
- GovDAO members, vote percentages and validator powers on the fork are local
  stand-ins. A preview can fail because historical state is absent.
- `preview_tx` signs with a local stand-in key, not the user's real account.
- `publish_note` simulates by default. `confirm: true` can broadcast only to
  `onyx-1`; it refuses mainnet by construction. Never place key material in a
  prompt or tool argument.
- Preview operations share `.cache/fork/heavy.lock`; local previews wait their
  turn, while hosted public mode fails fast instead of queuing.

For the rules behind warning flags call `explain_flags`. For the complete
technical limits, read [mainnet-judge.md](mainnet-judge.md) and
[tx-preview.md](tx-preview.md).
