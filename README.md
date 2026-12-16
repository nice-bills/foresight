# Foresight

**See what a Gno proposal or transaction will change, before anyone votes or signs.**

Built for the Gnome Tavern hackathon on gno.land.

[Live Mainnet Realm](https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1) · [Website](https://foresight-gno.onrender.com) · [82 s Demo Film](https://youtu.be/PMY5tnDRgtg)

## In plain words

Foresight gives Gno GovDAO voters, realm developers, and AI agents a one-page **"fiscal note"** showing what a proposal or transaction will actually do before anyone votes or signs — red flags, rendered realm page diffs, balance movements, and validator or permission changes, simulated on a local copy of gno.land mainnet with zero mainnet transactions sent.

![The live notes/v1 realm on gno.land mainnet](docs/screenshots/mainnet-notes-home.png)

*Foresight `notes/v1` live on **gno.land mainnet (`gnoland-1`)**, reading `gno.land/r/gov/dao` directly on chain with 5 published GovDAO fiscal notes, on-chain executor risk flags, and permissionless `Attest`. [Open on mainnet](https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1).*

## Use it from your AI agent (zero install)

Connect the hosted MCP server in one line — works for every mainnet GovDAO proposal plus cached red-team test proposals:

```sh
claude mcp add --transport http foresight https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp
```

Then ask: *"Should I vote yes on GovDAO proposal 22?"* or *"Preview test proposal pkg_approvers_add."*

In `claude.ai` and MCP App hosts (SEP-1865), Foresight renders an **interactive Fiscal Note card** inline with live **Unified / Split** diff toggling (`ui://foresight/fiscal-note.html`).

For arbitrary custom transactions and realm calls, install locally:

```sh
curl -fsSL https://raw.githubusercontent.com/nice-bills/foresight/main/scripts/install.sh | sh -s -- --client claude
```

See [docs/mcp.md](docs/mcp.md) for all tools, example prompts, and client setup.

## The problem

On gno.land, GovDAO decides network rules by passing proposals — each proposal is executable Gno code. Voters see a title, a short description, and a vote percentage, while the code that actually runs lives in the creating transaction. The only built-in check, `gnokey -simulate`, reports gas and pass/fail, not what state changed.

A real example: Gnoscan's governance page lists proposal #10 (*"Set validator moul to voting power 1"*) with its vote tally, not its state diff ([notes](docs/gnoscan-governance.md)). Proposal authors routinely embed manual warnings inside scripts ([evidence](docs/idea.md)).

## Who it's for

- **GovDAO voters & members:** Read a one-page fiscal note in gnoweb (`notes/v1`) or ask Claude before voting instead of trusting a proposal title. Independently re-run Foresight locally and call permissionless `Attest` on chain to verify a note's digest.
- **Realm & package developers:** Dry-run upgrades, transactions, or realm calls (`preview -tx`, `preview -msg-call`) on a local copy of mainnet to see exact revert errors, rendered page diffs, and balance changes before shipping.
- **AI agents, wallets & governance tools:** Connect with zero install via hosted HTTP MCP (or local stdio `foresight mcp`) for structured Markdown/JSON notes and an inline interactive MCP App card.

## How it works

1. Pass a GovDAO proposal, transaction JSON, or realm call to Foresight (CLI or MCP).
2. Foresight executes it against a local copy of gno.land mainnet — nothing is signed or sent to mainnet.
3. It diffs before vs. after: rendered realm pages, balances, validators, params, and permissions.
4. It emits a fiscal note (Markdown, JSON, and interactive MCP App card) with **HIGH / MED** red flags on top.
5. `foresight publish` posts the note to the mainnet **Foresight notes realm** (`notes/v1`), where `pagediff/v0` computes line diffs on chain and anyone can verify the digest and call `Attest`.

`foresight watch` runs steps 1–4 automatically for every new GovDAO proposal.

## Why gno.land

- **Realms render themselves.** Every realm exposes a Markdown `Render` page. Diffing before vs. after reads as `power 60 → 1` instead of opaque storage slots, computed on chain by [`gno/p/pagediff`](gno/p/pagediff).
- **Proposals are code.** Every GovDAO proposal is a Gno program anyone can execute locally and inspect.
- **History is public.** `gnolang/tx-exports` publishes mainnet transaction history so anyone can rebuild a local fork independently.
- **Notes compose on chain.** `notes/v1` reads `gno.land/r/gov/dao` directly, flags risky executor realms statically, stores immutable note versions, and links straight to GovDAO voting.

## Proof it works

| Benchmark | Verified result | Source |
|---|---|---|
| Full mainnet history replay (all **351,124** txs, each at its own height) | **97.69% same outcome** (99.88% bank sends, 93.89% smart-contract calls), **95.74% gas within 1%** | [docs/mainnet-judge.md](docs/mainnet-judge.md) |
| End-to-end test suite on a real local fork | **56 / 56 checks passing**, including **14 / 14 disguised red-team attacks** each caught **HIGH** | [docs/e2e-results.md](docs/e2e-results.md), [testdata/redteam/](testdata/redteam/README.md) |
| Live mainnet deployment (`gnoland-1`) | `pagediff/v0` + `notes/v1` passed GPAS, **5 real GovDAO notes published** (`#10`, `#20`, `#21`, `#22`, `#23`) | [docs/deployments.md](docs/deployments.md) |
| Warm-node preview speed | **4.17 s** warm hit (21.8 s cold) | [docs/fast-preview.md](docs/fast-preview.md) |
| Website & live link verification | **41 / 41** automated Chromium checks passing (desktop, mobile, reduced motion, live HTTP 200) | `node web/check.mjs` |

*Full error breakdowns, fork-drift caveats, gas exactness, shadow-scoring notes, and standalone failure-prediction benchmarks are documented openly in [docs/LIMITS.md](docs/LIMITS.md).*

### Live mainnet & terminal screenshots

![Proposal #10 page on gno.land mainnet showing on-chain page diffs and Attest](docs/screenshots/mainnet-note-10.png)

*Mainnet `notes/v1:proposal/10`: live GovDAO metadata, 2 HIGH red flags, report & fork digests, permissionless `Attest` link, direct `Vote YES / NO / ABSTAIN` actions, and 3 realm page diffs computed on chain by `pagediff/v0`. [Open live on mainnet](https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1:proposal/10).*

![Terminal fiscal note output](docs/screenshots/terminal-note.png)

*Recorded `foresight preview` terminal output for "Set validator moul to voting power 1" ([docs/live/2026-12-08/proposal-moul-power-1.md](docs/live/2026-12-08/proposal-moul-power-1.md)).*

## Deployed

| Piece | Path on chain | Network | Source | Status |
|---|---|---|---|---|
| Notes realm (v1) | `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1` | **gno.land mainnet (`gnoland-1`)** | [gno/r/notes](gno/r/notes) | **Live.** Passed GPAS 2026-12-16 (height 2331675). Live `r/gov/dao` reads, on-chain `pagediff`, risk flags, `Attest`, 5 notes published. [Open](https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1) |
| `pagediff` package | `gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0` | **gno.land mainnet (`gnoland-1`)** | [gno/p/pagediff](gno/p/pagediff) | **Live.** Passed GPAS 2026-12-16 (height 2326441). Imported by mainnet `notes/v1`. |
| Notes realm (v1) | `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1` | Onyx testnet (`onyx-1`) | [gno/r/notes](gno/r/notes) | **Live.** Passed GPAS 2026-12-14 (height 1860809), 2 notes published. [Open](https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1) |
| `pagediff` package | `gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0` | Onyx testnet (`onyx-1`) | [gno/p/pagediff](gno/p/pagediff) | **Live.** Passed GPAS 2026-12-13 ([docs/deployments.md](docs/deployments.md)). |

**What `notes/v1` does.** Stores fiscal notes as immutable versions (up to 50 per proposal and publisher, allowlisted publishers), reads live `gno.land/r/gov/dao` proposals directly on chain, flags high-risk executor realms statically, computes on-chain diffs with `pagediff/v0`, and lets any mainnet account call `Attest(proposal, forkDigest, digest)` after re-running Foresight locally. Details: [docs/onchain.md](docs/onchain.md).

**What `pagediff/v0` does.** Computes a bounded line diff of two rendered realm pages (capped at 250,000 DP cells and 2,000 bytes/line) with fence-safe Markdown escaping.

## Run it locally

The installer builds Foresight, checks Go 1.23+ and the Gno toolchain, prepares the local mainnet fork cache (~1.5 GB disk, up to an hour on first build), and configures your MCP client (`--client claude`, `cursor`, `codex`, or `vscode`):

```sh
curl -fsSL https://raw.githubusercontent.com/nice-bills/foresight/main/scripts/install.sh | sh -s -- --client claude
```

To build manually: `go build -o bin/foresight ./cmd/foresight`, then `bin/foresight mcp -root "$PWD"`. On macOS or containers without a systemd user session, `scripts/fork.sh` and `scripts/preview.sh` fall back to direct child processes automatically (`FORESIGHT_NO_SYSTEMD=1` forces it). See [docs/rebuild-cache.md](docs/rebuild-cache.md) and [docs/LIMITS.md](docs/LIMITS.md) for fork details and known caveats.

## Architecture

```
proposal.gno / tx.json / realm call
        │
        ▼
 reset copy of mainnet fork ──► local gno node (warm pool or fresh)
        │
        ▼
 snapshot before ──► execute (create, vote, run) ──► snapshot after
        │
        ▼
 diff pages, balances, validators, params ──► red-flag rules ──► fiscal note (MD / JSON / MCP App card)
        │
        ▼
 optional: Publish(...) to mainnet notes/v1 ──► anyone verifies & calls Attest(...)
```

Commands: `preview`, `watch`, `predict`, `backtest`, `shadow`, `warm`, `snapshot`, `note`, `publish`, `mcp`.

### Repo map

| Path | What |
|---|---|
| `cmd/foresight` | CLI entrypoint |
| `internal/preview` | runs a proposal, tx, or call on the fork and builds the note |
| `internal/fork` | starts/stops local fork nodes, locks |
| `internal/report` | snapshots, diffs, red-flag rules, digests, `Publish` args |
| `internal/mcpserver` | hosted HTTP + local stdio MCP server and SEP-1865 interactive card (`ui/fiscal_note.html`) |
| `internal/watch`, `internal/shadow`, `internal/predict`, `internal/backtest`, `internal/warm` | watcher, mainnet grader, backtest, warm node pool |
| `gno/r/notes` | mainnet `notes/v1` realm |
| `gno/p/pagediff` | mainnet `pagediff/v0` line-diff package |
| `web/` | public site (`https://foresight-gno.onrender.com`) + `check.mjs` |
| `scripts/` | fork build, replay, judge, e2e suite (`e2e.sh`), test runner (`test-all.sh`) |
| `testdata/` | example proposals, transactions, and 14 red-team attacks |
| `docs/` | [LIMITS.md](docs/LIMITS.md), [deployments.md](docs/deployments.md), [onchain.md](docs/onchain.md), [mainnet-judge.md](docs/mainnet-judge.md), [mcp.md](docs/mcp.md) |
