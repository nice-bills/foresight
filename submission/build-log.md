# Build log

Built from `git log --date=short` (143 commits on `main` at 2026-12-12) and the docs in this repo. One line per step that mattered. Dates are commit dates; commit ids are in brackets so each line can be checked with `git show <id>`. Commits per day: 11-29: 11, 12-01: 2, 12-07: 26, 12-08: 66, 12-09: 28, 12-10: 6, 12-12: 4 (this pack's files are not committed yet).

Everything below comes from the git history and the docs in this repo.

## 2026-11-29: idea, spec and first code
- Idea, plan and core spec written [6384315].
- Report engine, RPC client, CLI, GovDAO watcher, and the first `pagediff` and `notes` Gno code [3c7c252].
- Backtest corpus gathered: 21 GovDAO proposals, 69 GovDAO txs, 778 failed mainnet txs [20972e7].
- Gno packages pass `gno test`; `test-all.sh` added [a7b4011].
- Replay pipeline: tx heights from the indexer, replay builder, member swap [dd41e33]; `fork.sh` and `verify_fork.sh` [a727c1d].
- Preview pipeline: plan, snapshot, execute, snapshot, note [38acc45].

## 2026-12-01
- First end-to-end preview on the mainnet fork, 16 s [3cee62d].

## 2026-12-07: any transaction, watcher, warm pool, red team
- Go proposal runner: fork node control, validator snapshot [424ee6f].
- Notes realm gets an admin allowlist and immutable note versions [f4df2b9]; `pagediff` hardened [7f551d3].
- Red-team result and three example notes with timings [41ae9de].
- `preview -tx` and `-msg-call`: any transaction, not only a proposal [cd1cf9d].
- Warm node pool (`preview -warm`) [42436a6].
- GovDAO watcher: auto-preview new proposals [f9db12f].
- `predict` backtest predictor merged [ea836af]; real 778-tx backtest table [87b1c4f].
- Draft upstream `gnokey -simulate-report` patch, not submitted [675d3cc].
- First independent review of the core (Opus) [fd34658].

## 2026-12-08: review fixes and live runs
- Fixes S1 to S9 from the review (watcher seeding, node locks, digest, fee row, impl-swap flag) [1409219 to 67399aa].
- Live runs recorded in `docs/live/2026-12-08/`: tx previews, halt and authority proposals, validator proposal (power 60 → 1, 2 HIGH, 21.8 s cold), warm run 4.17 s, watcher 5/5 [1bc7be4, 6a4de33].
- Backtest rerun with a success control, published as it came out: precision 53.80% against a 56.77% always-fail baseline [78f0004, 7b730d2].
- Docs corrected for the second review round [7ff052c].

## 2026-12-09: the ambitious core
- Plan: exact fork, mainnet as judge, shadow mode, e2e [76d7ed2].
- Shadow mode: score Foresight's claims against what mainnet did [b850dbe, 6389e65].
- Judge: chunked replay of every mainnet tx, per-tx log and scorer [f69e586, be3ad7d]. The full run took 20:52 to 21:59 UTC (`docs/mainnet-judge.md`). Result: 351,124 txs, 95.14% same outcome, 92.88% gas within 1%; after the 2026-12-12 re-run (failed-tx writes reverted, ante and size gas charged) 97.69% and 95.74%, exact gas 16.73%.
- Red-team corpus of 14 disguised attacks, scored [bd0abc2].
- One-command e2e suite on a real fork [9347dc4]; run recorded: 56/56 [493c057].
- Review round 3 [f40a2af].

## 2026-12-10: honesty pass
- Shadow scorer scores the real execution, not the first attempt [4e6c8a1].
- Backtest shows the always-fail baseline and the rate at mainnet's real failure rate [755f12c, ed4d66e]. Result: 61.18% precision against a 56.00% baseline; on the whole-mainnet replay, 8.07% against a 0.22% base rate.
- Replay pins its binary and switches [c0183df].

## 2026-12-12: deploy, README, film
- Realm and `pagediff` moved into the deploy key's namespace [90c6d08].
- Testnet deploys (onyx-1): `pagediff` tx at height 1813708 and `notes` tx at height 1813710, both reported successful. The deploy date is not recorded in git, and the node's block time could not be read today (the RPC returned 502). Both wait for the testnet's package checker (GPAS), stalled since 2026-12-12 05:11Z.
- README rewritten for judges [f8d301f, 0494a74, bcda070]. These three commits are local and not pushed yet.
- Demo film made (87 s): `video/out/foresight-demo.mp4`, copy in `video/YOUTUBE.md`, thumbnail `video/out/thumbnail.png`. A fresh run of the film's command the same day printed the same two HIGH flags and power 60 → 1.
- Submission pack written (this folder).

## 2026-12-14: testnet v1 live, MCP, landing page
- Testnet `pagediff/v0` and `notes/v0` passed GPAS (2026-12-13); two real notes posted on testnet [1d995b1].
- `notes/v1` imports `pagediff` and computes page diffs + publisher comparisons on chain [ffbb62a, 2a7fe15]; passed testnet GPAS and went live with 2 notes.
- Complete local MCP server + `mcp install` setup for Claude Code, Cursor, and Copilot CLI [9c14e93, 5d2cce6].
- Public landing page (`web/index.html`) built with interactive diff slider and automated browser checks [80d6c2a].
- Fresh-install fixes and `e2e` 56/56 verification [5ba030c, 904e6a5].

## 2026-12-15: hosted Modal MCP & Render website
- Hosted Foresight on Modal with public HTTP MCP endpoint (`.../mcp`) and JSON API [f43edf8].
- Hardened hosted server with light/heavy split, cached failures, daily cap, and cached red-team test proposals [f8236a4, 2901c60, e0e4dbc]; e2e 56/56 [5b9b350].
- Live website deployed on Render (`https://foresight-gno.onrender.com`) [e42e525].

## 2026-12-16: mainnet live, MCP App card, v2 film
- Upgraded `notes/v1` with direct `gno.land/r/gov/dao` on-chain reads, versioned static executor risk flags, permissionless `Attest(proposal, forkDigest, digest)`, clickable addresses, and direct GovDAO Vote links [1de9cdf, 7ce9507].
- Deployed `pagediff/v0` (height 2326441) and `notes/v1` (height 2331675) to **gno.land mainnet (`gnoland-1`)** from the exact testnet deploy key; both passed GPAS and enabled. Published 5 real mainnet GovDAO fiscal notes (#10, #20, #21 ACTIVE, #22, #23) [f341b53].
- Built SEP-1865 interactive MCP App Fiscal Note card (`ui://foresight/fiscal-note.html`) with live Unified/Split diff toggle, deployed to Modal, and verified inline in `claude.ai` [7db98dd, b813c68, a054788, d1905b4].
- Re-recorded Beat 4 live in `claude.ai` showing the interactive card + Beat 6 showing live mainnet `notes/v1`; rendered 82 s film (`https://youtu.be/PMY5tnDRgtg`) and updated website, README, and DoraHacks [2bfdfdd].

## Remaining gaps (honest)
- No outside users, external feedback, or external `Attest` transactions yet. See [traction.md](traction.md).
- Watcher auto-publishing to mainnet on a schedule is not running yet (the 5 mainnet notes were published manually via `foresight publish`).
