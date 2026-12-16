# DoraHacks form answers (draft, not submitted)

Each answer is in a code block so the length can be counted. Lengths are characters, counted by script on 2026-12-12. Field limits are not recorded in the repo's notes on the rules; check the form and trim if a field has a cap.

## 1. Name

```
Foresight
```
Length: 9 characters. No "Gno" prefix and no branding that looks official (rule).

## 2. Brief description (one line)

```
See what a GovDAO proposal or any Gno transaction will change, before anyone votes or signs.
```
Length: 92 characters.

## 3. Tags

```
gno.land, governance, security, devtools
```
Length: 40 characters. (From `docs/submission-draft.md`. Pick from the form's own list if it has one.)

## 4. GitHub repo

```
https://github.com/nice-bills/foresight
```
Length: 39 characters. Public as of 2026-12-12. **Push the README first** (3 local commits ahead).

## 5. Demo video

```
https://youtu.be/PMY5tnDRgtg
```
File: `video/v2/out/foresight-v2.mp4` (82 s). Copy: `video/v2/YOUTUBE.md`. Thumbnail: `video/v2/out/thumbnail.png`.

## 6. Details (markdown body)

```
Mainnet deployment link: https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1
Mainnet realm or package path: gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1

Prize payout address (Gno): g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh

Website: https://foresight-gno.onrender.com

Demo video: https://youtu.be/PMY5tnDRgtg

Try it with no install: add the hosted MCP server https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp to your agent (Claude Code: `claude mcp add --transport http foresight https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp`), then ask "Should I vote yes on GovDAO proposal 22?" (In claude.ai and MCP App hosts, Foresight renders an interactive Fiscal Note card inline with Unified/Split diffs.)

## In plain words

Foresight helps people who vote on changes to the Gno network see what a change will really do. Today they read a short title and trust it. With Foresight they read a one-page "fiscal note": what moves, what changes, what looks dangerous. Think of it as a test drive for a vote.

## The problem

On gno.land, GovDAO (the group that votes on the network's rules) decides by proposal. A proposal is a small program. Its page shows the title, the description and a line of text from the executor. The code that runs is in the transaction that created it. The built-in check, `gnokey -simulate`, reports gas and errors, not what changed.

## Who it's for

- **GovDAO voters and members:** Read a one-page fiscal note in gnoweb (`notes/v1`) or ask Claude/any MCP agent before voting, instead of trusting a proposal title or auditing raw Gno source. Anyone can independently re-run Foresight and call `Attest` on chain to verify a note's digest.
- **Realm and package developers:** Dry-run an upgrade, transaction, or realm call (`preview -tx`, `preview -msg-call`) on a local copy of mainnet before shipping — see exact revert errors, rendered page diffs, and balance deltas.
- **AI agents, wallets, and governance tools:** Connect with zero install to the hosted MCP server (`https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp`) or run locally (`foresight mcp serve`) for structured Markdown/JSON notes and an inline interactive MCP App card (`ui://foresight/fiscal-note.html`) with Unified/Split diffs.

## How it works

1. You give Foresight a proposal file, a transaction file, or one realm call.
2. It runs that on a local copy of gno.land mainnet. Nothing is sent to mainnet.
3. It compares before and after: realm pages, balances, validators, permissions.
4. It prints a note in Markdown and JSON, red flags first.
5. Optionally the note is posted to the Foresight notes realm, so anyone can read it in gnoweb and re-run Foresight to check its digest (a hash of the full report).

`foresight watch` does steps 1 to 4 by itself for every new GovDAO proposal.

## Demo

"Set validator moul to voting power 1": succeeds, 2 HIGH flags (changes the consensus validator set), validator power 60 → 1 on the local copy, 0 balances changed. Recorded 2026-12-08 and re-run 2026-12-12 with the same flags and change.

## Key features

- Effects, not words: page diffs, balance changes, permission, member and validator changes.
- HIGH and MED red flags, built from what changed, even when the proposal hides it. 14 disguised red-team proposals are each flagged HIGH.
- Zero-install hosted MCP + interactive MCP App card (`ui://foresight/fiscal-note.html`): renders inline inside `claude.ai` and MCP App hosts with live Unified/Split diff toggle.
- Live mainnet Gno realm (`notes/v1` + `pagediff/v0`): reads `gno.land/r/gov/dao` directly on chain, computes bounded page diffs and static executor risk flags on chain, stores immutable note versions, and accepts permissionless `Attest` verifications.
- The exact error when a transaction would fail, plus `foresight watch` and warm node mode (4.17 s vs 21.8 s cold).

## Measured (with the misses)

- All 351,124 mainnet transactions replayed at their own heights: 97.69% same outcome, 95.74% gas within 1%, exact gas 16.73%. Bank sends match 99.88%; smart-contract calls match 93.89%.
- End-to-end suite: 56/56 checks, including the 14 red-team attacks.
- "Will this fail?" is weak: precision 8.07% against a 0.22% base rate; 61.18% against 56.00% for always saying "fail" on a failure-heavy set.
- Shadow scoring on 20 executed proposals: 12 outcomes confirmed. A note that always says "it executes" also scores 20/20, and no page, balance or flag claim was confirmed.
- The local copy is close, not exact: GovDAO's real members are replaced by local keys, and values such as validator power are the copy's.

## Tech stack

- Go: the preview engine, report, watcher, shadow scorer, CLI. No outside Go dependencies.
- Gno: `gno/r/notes` (realm) and `gno/p/pagediff` (package), tested with `gno test`.
- A local fork of gno.land mainnet built from public data (genesis and `tx-exports`), run as a local node.
- Python and shell: replay, corpus and judge scripts; an end-to-end suite (`scripts/e2e.sh`).

## Hackathon requirements

- Genuine Gno component: the `notes` realm and the `pagediff` package (source: `gno/r/notes`, `gno/p/pagediff`).
- Testnet (onyx-1): `gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0` (height 1813780) and `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1` (height 1860809). Both passed the testnet package check and are live. The v1 realm imports pagediff and computes page diffs on chain; two notes were posted on 2026-12-14.
- Mainnet (gnoland-1): **Live.** `gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0` (height 2326441) and `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1` (height 2331675), deployed from the same key `g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh`, passed GPAS on 2026-12-16, reading `gno.land/r/gov/dao` directly on chain with 5 published fiscal notes (#10, #20, #21, #22, #23), on-chain executor risk flags, and permissionless `Attest`.
- Public repo: https://github.com/nice-bills/foresight
- README, demo video: https://youtu.be/PMY5tnDRgtg

## Limits, said plainly

No outside users yet. The hosted server previews only real mainnet proposals and a fixed set of test proposals, capped per day. A local install needs Linux with systemd and a heavy first build (up to an hour). Next: the watcher posting notes on chain automatically.
```
Length: 4214 characters. (This block starts with the two mainnet lines, as the rules ask.)

## 7. Organizer questions

**Testnet gnoweb link**
```
https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1
```
Length: 92 characters. State on 2026-12-14: live, showing two notes. **Re-check before submitting**; the rules say it must work when submitted.

**Realm path**
```
gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1
```
Length: 70 characters.

## Before you press submit

1. Mainnet deployed and the two TODO lines filled with checked links.
2. [deployment-proof.md](deployment-proof.md) checks 1, 2 and 7 succeed on the testnet.
3. README pushed; YouTube link added to field 5 and the README.
4. Deadline: 2026-12-18 01:00 UTC.
