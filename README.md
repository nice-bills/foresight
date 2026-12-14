# Foresight

**See what a Gno proposal or transaction will change, before anyone votes or signs.**

Built for the Gnome Tavern hackathon on gno.land.

## In plain words

Foresight helps people who vote on changes to the Gno network (a public blockchain) see what a change will really do. Today they read a short title and trust it. With Foresight they read a one-page "fiscal note" that says what moves, what changes and what looks dangerous. Think of it as a test drive for a vote.

![The Foresight note for "Set validator moul to voting power 1": two HIGH red flags and the power 60 to 1 change](docs/screenshots/hero-note.png)

*A real Foresight note, posted to a private test copy of the network and shown in its web viewer. Two HIGH red flags, and the power of one validator (a computer that signs blocks) going from 60 to 1. More on the numbers below: the 60 is the test copy's value, not mainnet's.*

## The problem

On gno.land, the network's rules are changed by proposals that the governance body votes on. That body is called GovDAO (the Gno DAO: a group of members who vote). A proposal is a small program. Voters see its title and a vote percentage. They do not see what it does when it runs.

A real case: Gnoscan's governance page lists proposal #10, "Set validator moul to voting power 1", with its votes. It does not say what the proposal changes ([notes from 2 Dec 2026](docs/gnoscan-governance.md)). Proposal authors leave warnings inside their own scripts, such as "upstream's add-validator script FAILS on mainnet today" ([evidence](docs/idea.md)). The only built-in check, `gnokey -simulate`, reports gas and errors. It does not report what changed.

## What it does

- **Shows the effects.** Which realm pages change (a realm is a Gno smart contract with a readable page), which balances move, and which permissions, members or validators change.
- **Raises red flags.** HIGH and MED warnings for things like changing the validator set, halting the chain, or granting authority, even when a proposal is written to hide it.
- **Gives the exact error.** If a transaction would fail, you see the exact error before you send it.

## How it works

1. You give Foresight a proposal file, a transaction file, or one realm call.
2. It runs that on a local copy of gno.land mainnet. Nothing is sent to mainnet.
3. It compares the before and after: realm pages, balances, validators, permissions.
4. It prints a note in Markdown and JSON, with red flags on top.
5. Optionally, the note is posted to the **Foresight notes realm** on chain, so anyone can read it in gnoweb and re-run it to check the digest (a hash of the full report). `foresight publish -note note.json -proposal N -network <chain>` builds that call and rechecks the digest first ([docs/deployments.md](docs/deployments.md)).

`foresight watch` does steps 1 to 4 on its own for every new GovDAO proposal.

### Use it from your AI agent

`foresight mcp` is a stdio MCP server, so Claude Code, Cursor or Codex can answer "what would GovDAO proposal 31 change?" by running the same preview and reading the note back.

```sh
claude mcp add foresight -- /path/to/foresight mcp
```

Cursor and Codex snippets, the five tools, and example prompts are in [docs/mcp.md](docs/mcp.md). Previews still run on the local copy of mainnet and never send a mainnet transaction.

## Why gno.land

- **Realms render themselves.** Every realm has a `Render` page in Markdown. Foresight diffs the page before and after, so a change reads as "power 60 → 1", not as raw storage. A line-diff package for that is in this repo (`gno/p/pagediff`).
- **Proposals are code.** A GovDAO proposal is a Gno program that anyone can run on a copy of the chain and inspect.
- **History is public.** `gnolang/tx-exports` holds every mainnet transaction, so a local copy of the chain can be rebuilt without asking anyone.
- **Notes can live on chain.** A realm can store a note, render it, and link it from a proposal page.

## Proof it works

Real runs, with the numbers as measured. Misses are included.

| Check | Result | Where |
|---|---|---|
| Replay of all 351,124 mainnet transactions, each at its own height, graded against what mainnet did | **97.69% same outcome**, 95.74% gas within 1%, 16.73% exact gas. As a failure detector: precision **8.07%** against a **0.22%** base rate (always-say-fail scores 0.22%), recall 90.62%, false alarms 2.29%. | [docs/mainnet-judge.md](docs/mainnet-judge.md) |
| End-to-end suite on a real local fork | **56/56 checks**, including **14 red-team attack proposals**, each flagged HIGH | [docs/e2e-results.md](docs/e2e-results.md), [testdata/redteam/](testdata/redteam/README.md) |
| Backtest: "will this transaction fail?" on a 1,350-transaction failure-heavy set (older, at-head run) | Precision **61.18%**. A predictor that always says "fail" scores **56.00%** on the same set. | [docs/backtest-results.md](docs/backtest-results.md) |
| Live runs on the local fork | validator power 60 → 1 with 2 HIGH flags in 21.8 s cold; 4.17 s with a warm node | [docs/live/2026-12-08/](docs/live/2026-12-08/README.md) |

Read the misses next to the headline:

- **The 97.69% is mostly bank sends** (99.88% match). On smart-contract calls, the part Foresight is for, it is **93.89%**. 8,031 transactions pass on mainnet but fail in the replay, and 73 fail on mainnet but pass here. They are mostly drift that starts after one early divergence, not 8,031 separate bugs; 2,810 of them are one unfunded account ("unknown address") that is traced but not fixed. Exact gas is 16.73%, not 100%.
- **The 1,350-transaction backtest set holds about 250× more failures than mainnet** (56.00% against 0.22%). At mainnet's real failure rate, the same predictor's precision is **0.27%**; the whole-mainnet replay above, which has the real rate, gets **8.07%** against **0.22%** for always saying "fail". Its false-alarm rate is 60.4%. Only 24.4% of its calls got the exact error right. This is a weak failure predictor. Foresight's strength is the effects note, not guessing failures.
- **Shadow scoring** (grading old notes against what mainnet did): 12 of 20 executed proposals had their outcome confirmed. A constant "it executes" note also scores 20/20, and no page, balance or flag claim was confirmed against mainnet ([docs/shadow.md](docs/shadow.md)).

The fork is a close copy, not an exact one. See the limits below.

### Screenshots

![The same note in a terminal](docs/screenshots/terminal-note.png)

*The note printed by `foresight preview` for the proposal above. This is the recorded output saved in [docs/live/2026-12-08/proposal-moul-power-1.md](docs/live/2026-12-08/proposal-moul-power-1.md), set in a terminal-style page. It is not a fresh run.*

![The live notes/v1 realm on the Gno testnet](docs/screenshots/testnet-notes-home.png)

*The `notes/v1` realm live on the Gno testnet (`onyx-1`), with two real notes posted by `foresight publish` on 2026-12-14. Changed realm pages are diffed on chain with `pagediff`. [Open the live page](https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1).*

![Proposal #31 page on the testnet showing on-chain page diffs](docs/screenshots/testnet-note-31.png)

*The `notes/v1` page for proposal #31: each publisher's latest note, fork and report digests, and the three changed realm page diffs computed on chain by `pagediff`. [Open it live](https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1:proposal/31).*

## Deployed

| Piece | Path on chain | Network | Source in this repo | Status |
|---|---|---|---|---|
| Notes realm (v1) | `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1` | Gno testnet `onyx-1` | [gno/r/notes](gno/r/notes) | **Live.** Passed the testnet package check on 2026-12-14 (height 1860809). Imports `pagediff/v0` to render page diffs on chain and adds `compare/<id>`. Two notes posted 2026-12-14 (heights 1860905, 1860906). [Open](https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1) |
| Notes realm (v0) | `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0` | Gno testnet `onyx-1` | — | **Live (previous version).** Passed the testnet package check on 2026-12-13. Two notes posted 2026-12-14 (heights 1856272, 1856273). Still usable with `foresight publish -realm v0`. [Open](https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0) |
| Notes realm | _mainnet link to be added after the mainnet deploy_ | gno.land mainnet | [gno/r/notes](gno/r/notes) | Not deployed |
| `pagediff` package | `gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0` | Gno testnet `onyx-1` | [gno/p/pagediff](gno/p/pagediff) | **Live.** Passed the testnet package check on 2026-12-13 (heights in [docs/deployments.md](docs/deployments.md)). Imported by `notes/v1` to compute page diffs and publisher comparisons on chain. Tested with `gno test`. |

Live testnet page: [onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0](https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0).

**What the notes realm does.** It stores fiscal notes. Only the admin and an allowlist of posters can publish. Each publish is a new immutable version, and nothing is overwritten (up to 50 versions per proposal and publisher). Each note holds the proposal id, the simulated network and height, the fork digest, the verdict, the red flags, the Markdown body and the report digest. It renders pages such as `proposal/<id>` (the latest note from each publisher, and whether their digests agree) and `note/<id>/<version>`. The realm does not re-run a preview, so it stores what was claimed. Trust comes from re-running Foresight and comparing digests. Details: [docs/onchain.md](docs/onchain.md).

**What `pagediff` does.** It compares two rendered pages line by line, and prints a Markdown diff block. It caps its work (250,000 table cells), caps printed lines at 2,000 bytes, and escapes code fences so a page cannot break out of the block. The docs explain why it is not the character-level diff already on chain, `p/onbloc/diff`.

## Who uses this first, and how it grows

This is a plan. There are no outside users yet.

1. **GovDAO members and voters first.** They get a note before they vote. The channels are the gno.land Discord and the GovDAO proposal pages, where a link to the note can sit next to each proposal.
2. **Realm developers next.** They preview an upgrade or a call on a copy of mainnet before they ship it.
3. **Wallets later.** A wallet could show a preview before the user signs.

## Run it

### Lightest path: tests only (no mainnet copy)

This needs Go (the only outside dependency is the official MCP Go SDK, used by `foresight mcp`) and nothing else.

```sh
go vet ./...
go test ./...
```

The Gno tests need a Gno toolchain (the docs use v1.8.0) and its source tree as `GNOROOT`:

```sh
export GNOROOT=/path/to/gno          # a gno v1.8.0 checkout
(cd gno/p/pagediff && gno test .)
(cd gno/r/notes && gno test .)
```

`scripts/test-all.sh` runs all of the above plus the Python scorer's tests. It expects the author's `.cache/gno` layout.

### Full path: preview a real proposal

This is heavy. It needs a local copy of mainnet, built once.

- **Needs:** Linux with systemd user services (the node runs as a unit), Go, and Python 3. Peak memory is about 3.2 GB while building the copy and about 2 GB per running node.
- **Builds from public sources:** a `gno` v1.8.0 clone (about 200 MB), mainnet's genesis file (57 MB compressed), and the `tx-exports` history (about 230 MB). The slim copy it makes is about 150 MB.
- **Time:** about 12 minutes to rebuild the inputs and both copies, measured on 2026-12-09. The whole recipe is in [docs/rebuild-cache.md](docs/rebuild-cache.md).
- **Rough edges:** `scripts/env.sh` and `scripts/build-gno.sh` hard-code the author's checkout path and Go location. Edit them first. The author's full `.cache` was 7.9 GB, including test runs and the full-replay copy, which you do not need.

Then:

```sh
mkdir -p bin && go build -o bin/foresight ./cmd/foresight

# A GovDAO proposal (a file that creates the proposal)
./bin/foresight preview -proposal testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno \
  -title "Set validator moul to voting power 1"

# Any transaction, from an unsigned tx file
./bin/foresight preview -tx testdata/txs/send.json

# One realm call: pkgpath,func,args...
./bin/foresight preview -msg-call gno.land/r/moul/x/reaper/v0,Post,hello,0

# Faster repeat runs: keep a node warm (about 4 s instead of about 22 s)
./bin/foresight preview -warm -proposal ...

# Watch mainnet and preview every new GovDAO proposal (read-only towards mainnet)
./bin/foresight watch -once -out .cache/watch
```

`-tx` and `-msg-call` cannot hold the real sender's key. They sign as a stand-in local account, `fsuser`, and the note says so ([docs/tx-preview.md](docs/tx-preview.md)). Add `-json` for the JSON report.

### Limits: read before trusting a note

- **The copy is close, not exact.** The replay matches mainnet's outcome on 97.69% of all transactions and 93.89% of smart-contract calls. After the first mismatch, state drifts. Only 2 of 12 compared pages and 1 of 8 balances matched exactly at the last check of the new base (it was 7 of 12 and 5 of 8 before the 2026-12-12 gas fixes: 18 GovDAO calls now run out of gas, so the proposal state they write is missing).
- **GovDAO members are replaced** by local test keys, so the copy can vote. Member tiers, vote percentages and validator powers in a note are the copy's values, not mainnet's. Every note says this. A proposal that targets a real member can fail on the copy with `member not found`.
- **Realm state is not fully historical** on the default (slim) copy. Non-governance realms and balances are not replayed.
- **No signatures or account sequences** are checked in the replay, so a transaction that failed on mainnet for those reasons can pass here.
- **Gas is not exact** (16.73% of transactions match exactly, 95.74% within 1%; sends 25.06%, contract calls 2.46%). A call that lands right at its gas limit can flip.
- **Notes are claims.** The realm stores them but cannot check them.
- **There is no web UI yet.** Notes are shown in the terminal and, once posted, in gnoweb.

## Technical detail

```
proposal.gno / tx.json / realm call
        │
        ▼
 reset a copy of the fork ──► start a local node (systemd unit)
        │
        ▼
 snapshot before ──► run it (create, vote as test keys, execute) ──► snapshot after
        │
        ▼
 diff pages, balances, validators, params ──► red-flag rules ──► note (Markdown + JSON + digest)
        │
        ▼
 optional: Publish(...) to the notes realm
```

Commands: `preview`, `watch`, `predict`, `backtest`, `shadow`, `warm`, `snapshot`, `note`, `mcp`. Each prints its flags with `-h`.

### Repo map

| Path | What |
|---|---|
| `cmd/foresight` | the command line |
| `internal/preview` | runs a proposal, tx or call on the fork and builds the note |
| `internal/fork` | starts and stops the local node, locks |
| `internal/report` | snapshots, diffs, red-flag rules, digests, and the `Publish` arguments for the realm |
| `internal/watch`, `internal/shadow`, `internal/predict`, `internal/backtest`, `internal/warm` | watcher, grading against mainnet, failure prediction, backtest, warm node pool |
| `internal/mcpserver` | the stdio MCP server behind `foresight mcp` |
| `gno/r/notes` | the notes realm |
| `gno/p/pagediff` | the line-diff package |
| `scripts/` | fork build, replay, judge, end-to-end suite, test runner |
| `testdata/` | example proposals and transactions, and the 14 red-team attacks |
| `data/` | the backtest corpora and the judge's summary |
| `docs/` | every result and spec |

More: [docs/onchain.md](docs/onchain.md), [docs/watcher.md](docs/watcher.md), [docs/fast-preview.md](docs/fast-preview.md), [docs/corpus.md](docs/corpus.md), [docs/CORE.md](docs/CORE.md), [docs/status-log.md](docs/status-log.md) (the previous README, with the full run table), [docs/examples/](docs/examples/) (three recorded notes).

### Licence

No licence yet.
