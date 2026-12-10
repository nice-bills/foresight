# Review round 3: the ambitious core (2026-12-09)

Reviewer: Opus 5.5. Scope: `git diff 76d7ed2..main` (judge, replay-exact,
shadow, e2e, gentrim, `watch -shadow`, setupAddresses) and the docs that publish
its numbers. Code was read-only; this file is the only change.

## 1. Proof run

`source scripts/env.sh && go vet ./... && go test -race -p 2 ./... && bash scripts/test-all.sh`,
then the full `scripts/e2e.sh`, one after the other on this checkout.

- `go vet`: clean.
- `go test -race -p 2 ./...`: 11/11 packages ok. **The results were cached**
  (Go reused an earlier race run of the same code), so this run did not re-execute them.
- `scripts/test-all.sh`: Go + `gno test` for `gno/p/pagediff` and `gno/r/notes` pass.
- `python3 scripts/test_judge.py`: 5/5 pass (`test-all.sh` does not run it).
- `scripts/e2e.sh`: **56 passed, 0 failed, 56 total** (exit 0; no fsnode, unit or heavy lock left afterwards; the run rewrote the tracked `docs/e2e-results.md`, which I restored so this file is the only change) (table: `docs/e2e-results.md`).

## 2. Headline numbers, recomputed from the raw files

I wrote my own scorer (I did not reuse `judge.py`'s join) over
`.cache/fork/exact/judge.jsonl` (351,124 lines), `.cache/fork/truth.jsonl` and
`.cache/fork/replay-full.jsonl`.

| Claim | Recomputed | Verdict |
|---|---|---|
| 351,124 txs joined | 351,124 unique positions 0…351,123, no gaps, no repeats; 18 chunks, offsets exactly 0, 20k, …, 340k | **holds** |
| join is right | at every position, height, `src_gas` = indexer `gu` and `src_gas_wanted` = indexer `gw` (0 mismatches on all three) | **holds**, strongly |
| 95.14% same outcome | 334,050 / 351,124 = 95.137% (both pass 333,330, both fail 720, fail→pass 58, pass→fail 17,016) | **holds** |
| 92.88% gas within 1% | 326,111 / 351,124 = 92.876%; among both-pass txs 97.68% | **holds**, but see S2/S3 |
| backtest precision 61.2% / false alarms 60.4% / exact 24.4% | TP 566, FN 190, FP 359, TN 235 from the `.preds.jsonl` files → 61.19% / 60.44%; exact 330/1350 = 24.4% | **holds as arithmetic**, misleading as a claim (B1) |
| shadow 12 / 16 / 42 | 20 records, 20 proposals; 12 confirmed (all `outcome`), 16 wrong (8 outcome + 8 `fails` flag), 42 unverifiable | **holds as arithmetic**, misleading as a claim (S9) |

### Is anything circular?

- **The replay is not judged against itself.** `foresightJudgeRecord` (scripts/gno-local.patch:456)
  records `res` from the real `deliverGenesisTx`. `metadata.Failed` is used only to
  decide whether to skip (`FORESIGHT_REPLAY_FAILED=1` turns the skip off,
  patch:289), never to force an outcome. `gas_replay_mode` is unset, so the real VM
  gas meter runs. `src_ok`/`src_gas` are written next to our values; nothing reads
  them back.
- **Failed txs are not skipped.** All 778 mainnet failures are in the log (720 fail here too, 58 pass).
- **Chunks do not overlap.** Each chunk has exactly one offset, positions are
  unique, and `progress.tsv` shows each chunk committed once.
- **base-exact does not leak labels.** It is built from tx bodies only. It does contain
  every corpus tx's *effects*, because the backtest simulates at head, after all of
  history. That pushes successes toward false "fail" calls (112 of the 359 false
  alarms are `transaction expired`). It also lets mainnet failures be "caught" for the wrong
  reason: 181 of the 566 true positives fail on `transaction expired` at head,
  while mainnet only ever failed 2 txs that way. That is bias, not leakage. The doc's
  artifact table covers part of it.

## 3. Findings

### Blocker

**B1. Backtest precision is published without its base rate.**
`docs/mainnet-judge.md` ("Target 3" table), `docs/backtest-results.md`, `README.md` row "backtest".
- Failure scenario: a judge asks "what does always-predict-fail score?" The corpus is
  756 failed / 594 passed, so a constant "fail" scores **56.0%** precision. 61.2% is
  only +5.2 points over that. At mainnet's real failure rate (778 / 351,124 = 0.22%),
  the same recall (74.9%) and false-alarm rate (60.4%) give a precision of **0.27%**.
  No doc mentions the corpus prior. `grep -i "base rate|prior|balanced"` finds nothing.
- Fix (docs only, ~15 min): print the always-fail baseline next to every precision.
  State that the corpus is about 250× richer in failures than mainnet. Lead with the at-height
  number the judge already gives (see lever 2): treat the judge run as a
  backtest with the fork's outcome as the prediction: **precision 4.06%, recall
  92.5%, false-alarm rate 4.86% over all 351,124 txs**, at mainnet's real base
  rate. It is a stronger and more honest claim than 61.2%.

### Should-fix

**S1. `data/judge/mismatches.jsonl` does not hold "examples of every cause".**
`scripts/judge.py:213` (`mismatch_written < a.cap`), cap 2,000 in practice.
- Failure scenario: every tx has a gas mismatch (exact gas is 0%), and they come first in
  chain order. The committed file holds **1,998 `gas` rows and 2 `outcome` rows**
  out of 17,074 outcome mismatches. The doc says it "holds capped examples of
  every cause", and the plan promised "every mismatch explained in a list".
- Fix: cap per cause (e.g. 200 each), or write every outcome mismatch (17,074 lines is
  about 4 MB) and cap only `gas`.

**S2. The exact-gas explanation is wrong, and the run's binary is not pinned.**
`docs/mainnet-judge.md` ("Exact gas is 0% for a mechanical reason"). Patch:487-492.
- Evidence: for **byte-identical** MsgSend txs (our re-encoding hashes to mainnet's
  hash, so the size charge is the same), the gap is still **2,600 gas** (56k txs,
  p5–p95 2,600–2,640). Re-encoded ones sit at 3,030. Re-serialization therefore explains
  about 430 gas, not "~244 bytes × 10". The rest is ante-handler work the replay skips:
  signature verification plus the account/sequence store write.
- The doc says this run's binary predates `FORESIGHT_SIG_GAS`. But the same commit
  (b9c3b6a) added `off`, and every chunk-1…17 line carries `off`. The current
  `bin/fsreplay` contains `FORESIGHT_SIG_GAS`. Whether the 1,000 was added cannot
  be decided from the artifacts.
- Fix: write the binary's sha256 and the active `FORESIGHT_*` switches into
  each run log or judge line. Reword the explanation to "skipped ante handler
  (signature + sequence/account write) plus re-encoding". The Method step 3
  claim ("adds back the signature gas") must match what this run did.

**S3. "The meter itself tracks mainnet … not a VM regression" is too strong.**
`docs/mainnet-judge.md`, same section.
- Evidence: before any drift, `m_call` gas differs in both directions and
  not by a constant: pos 4148 is −94,472 and pos 4149 is +4,666. The 1% tolerance
  (judge.py:196) hides the gap that matters. Pos 4154 (h 139,546,
  `gnoswap/position.DecreaseLiquidity`) used 165,175,913 gas on mainnet against a
  165,175,452 limit, so it ran out of gas. Ours used 165,114,420, 0.04% less, so it
  passed. **That single flip starts the gnoswap cascade** (see §4).
- Fix: say "within 0.04–1% for VM calls, which still flips txs at the gas
  limit". Add a gas-margin column: how many fail→pass txs used more than (limit − our gap).

**S4. The 95.14% headline is mostly bank sends.**
- `/bank.MsgSend` is 221,641 of 351,124 txs (63%) at 99.82%. `/vm.m_call`, the part
  Foresight is for, is **87.02%**. A judge will ask.
- Fix: publish "VM calls 87.0%, sends 99.8%, all 95.1%" together. `/vm.m_run` (22,
  22/22 same) is missing from the doc's per-type line.

**S5. The tx-hash story is wrong in three places.**
- `docs/mainnet-judge.md` Method step 5 says only `MsgAddPackage` re-encodes
  differently. In fact **92,789 of 351,124** hashes match: MsgSend 25.5%, m_call
  28.2%, m_addpkg 4.1%. So the `hash` field in `judge.jsonl` is not mainnet's hash for 74% of txs.
- `scripts/judge.py:8-10` says "The join is by tx hash". `scripts/replay-exact.sh:18-19`
  says "deduped by tx hash downstream". Both are stale: the join is positional.
- Fix: correct the comments and the doc, and rename the field `our_hash`.

**S6. Shadow keeps the first execute attempt, even if it failed.**
`internal/shadow/chain.go:131` (`if _, ok := out[id]; ok { continue }`, indexer order ASC).
- Failure scenario: the first `ExecuteProposal` tx for #N runs out of gas, and a retry
  10 blocks later succeeds. The scorer records the failed tx. A correct "executes"
  note is then graded **wrong** ("the execute transaction failed on mainnet"), and
  the before/after heights point at the wrong block.
- Also, `createdAndExecuted` (chain.go:177) needs both `CreateProposal(` and
  `ExecuteProposal(` in one MsgRun. A MsgRun that only votes and executes is never
  found, so its outcome becomes unverifiable.
- Fix: prefer a successful execute over a failed one (keep the failed one only if
  no success exists). Detect execute-only MsgRun bodies from the `ProposalExecuted`
  event, the same way `proposalIDAt` reads `ProposalCreated`.

**S7. The scoreboard total lets a retro (after-execution) record replace a live one.**
`internal/shadow/scoreboard.go:119-124` (latest `ScoredAt` wins).
- Failure scenario: the watcher scores #22 from a note made **before** the vote,
  which is the only experiment that proves the claim. A later `shadow retro` re-previews #22 on a
  newer base and gets a new digest, so it appends. `Sum` now counts the retro record
  and drops the live one from the published totals.
- Fix: rank records by `preview_base_relation` (before-execution first), then by time.

**S8. Balance claims use exact equality over a whole block.**
`internal/shadow/scoring.go:363`.
- Failure scenario: any other tx in the execute block that touches the same address
  makes a correct balance claim **wrong**. This includes the executor's own gas fee, which the note
  removes (`ExcludeFee`) but mainnet's delta includes. No balance claim was judged
  in this run (all 4 were fork-local), so this has not fired yet. It will in live mode.
- Fix: take the delta from the execute tx's own transfer events (`block_results`,
  already fetched for create+execute runs), not from two block-level balance reads.

**S9. The shadow doc overstates what was verified.**
`docs/shadow.md` (scoreboard, "Coverage").
- "Executed proposals found: **21** (#0–#20), and all 21 are scored" next to
  "#10 and #21 have no execute transaction". The scoreboard has **20** records.
- All 12 confirmed claims are `outcome`. Retro picks only executed/denied
  proposals (`retro.go:81-85`), and all 20 are ACCEPTED, so a constant "it executes"
  note scores 20/20. No page, balance or flag claim was confirmed. The 16 wrong
  claims are 8 proposals counted twice, because the `fails` flag re-scores the outcome
  (`scoring.go:405`).
- Fix: fix the count. Do not score the `fails` flag as a separate claim. State the
  constant-predictor baseline. Say plainly that this run verified outcomes only.

**S10. Stale status docs.**
- `docs/HANDOFF.md` still describes `t3/e2e` as unmerged, says 56/56 is the
  acceptance evidence, and gives "ask for UI ideas" as the next step. It does not mention the judge, shadow or base-exact.
- `README.md` still says "the fork is a slim replay" and shows the old 53.8%
  backtest row. It has no judge numbers at all, so a judge never sees the best evidence.
- `docs/mainnet-judge.md` says "Status: in progress", "351,739 txs" (truth now has 382,405
  rows up to 2,165,545), and points at `data/judge/results.jsonl`, which is not on
  disk (it can be regenerated with `scripts/judge.py`).
- Fix: one pass over the three files.

**S11. The backtest artifact label no longer means what it says.**
`data/backtest-exact/combined.table.md`: `realm-state-not-replayed` (82). On a
full-replay base no realm is unreplayed. These are drift or "already applied at
head" errors (e.g. `proposal closed. Accepted: true`, `slug already exists`).
- Fix: rename the class for base-exact runs to `drifted-or-already-applied`.

### Nits

- **N1** `internal/shadow/chain.go:117-169`: paging uses `block_height gt last`, so txs at the last
  height past the 1,000-row page are dropped. The loop also stops silently after 20 pages. Log when the cap is hit.
- **N2** `internal/shadow/retro.go` (`ScoreNotes`, about line 360): `Score` makes all its RPC
  calls before the `Has` dedupe check, so every watch pass re-queries mainnet
  for every already-scored proposal. Check `Has` with the note digest first.
- **N3** `internal/shadow/chain.go:88`: `StatusAt` uses `RenderAt(height)`, but the
  same package documents that `vm/qrender` ignores height. It always reads the latest
  status, so the comment and intent mislead.
- **N4** `internal/shadow/retro.go` / `chain.go:251`: `HeadStatuses(…, 5)` reads 5 list pages. Older
  proposals get status "", and a creation-failure claim becomes unverifiable.
- **N5** `scripts/test-all.sh` does not run `scripts/test_judge.py`.
- **N6** Git hygiene checked and clean: `git ls-files -s | grep ^120000` is empty,
  and no `.cache` path is tracked.

## 4. What would raise 95.14% and 61.2% most

### Root cause of the 17,016 pass→fail

They are not independent failures. The evidence:
- No pass→fail occurs before the first fail→pass.
- The first pass→fail (pos 4155, h 139,559) is the **same user retrying the same
  `DecreaseLiquidity(128, 81997026710…)`** 13 s after pos 4154. Pos 4154 ran out of gas on
  mainnet and passed here, so the liquidity was already gone.
- The out-of-gas pass→fail txs use about 10% *more* gas than mainnet (143M vs 130M at
  h 149,464), which is what drifted state looks like, not a different meter.

pass→fail by realm: wugnot 4,165; guardians_store_v1 2,646 (of 2,647 calls);
gnoswap gns 2,081, position 1,898, gnft 1,196, launchpad 1,093, staker 574;
wbubble 950; bubblerumble5/6 763; bank sends 387.

### Ranked levers (cheapest real fix first within each target)

| # | Lever | Hits | Fix | Cost |
|---|---|---|---|---|
| 1 | **Roll back the writes of txs mainnet failed.** Still execute them and record our outcome; only the state follows mainnet. | 58 fail→pass roots (36 out-of-gas, 17 vesting, 3 bid, 2 deposit), which seed the gnoswap/wugnot cascade (estimate ≈ 8–11k pass→fail, not measured until the rerun) | In `deliverGenesisTx`, when `metadata.Failed`, run on a cache context and drop it after `foresightJudgeRecord`. Disclose it as "state follows mainnet's outcomes, scores do not". | ~15 lines in the patch, one 70-min rerun |
| 2 | **Unfunded-account cascade (guardians).** | 2,622 "unknown address" in `guardians_store_v1` (2,646 of its 2,647 calls fail) | Pos 186,004 (h 958,061), a MsgSend that funds `g1a72v…`, fails `insufficient coins` here. In the next 50k positions, 2,775 txs name that account, and the ones it signs fail `unknown address` because the account was never created. Re-check after lever 1. If the funder is still short, trace its balance back to the first send that differs. | an hour of tracing |
| 3 | **Run the ante handler's sequence/account update and charge sig gas.** | the 2,600 constant gap; 36 out-of-gas flips at the limit; the "sequences not advanced" limit | Increment sequences and charge verification gas in replay (still skipping the crypto). | half a day |

For **61.2%**:
1. **Use the judge run as the backtest.** It already predicts every tx at its own height
   on replayed state: precision 4.06%, recall 92.5%, false alarms 4.86% at the
   real base rate (vs ≈0.27% for the at-head corpus backtest). Lever 1 cuts its
   17,016 false alarms directly. Cost: a table in the doc, no code.
2. **If the corpus backtest stays, simulate at each tx's own height.** Reflink-snapshot
   the replay data dir at each chunk commit (18 snapshots, cheap on btrfs) and
   simulate each corpus tx on the snapshot just before it. This removes the 189
   `deadline-passed-at-head` artifacts and the "already applied" false alarms (112
   `transaction expired` false positives). The same snapshots, cut at proposal
   creation heights, would turn every shadow record into a `before-execution` one.
3. Always print the always-fail baseline (B1).

## 5. Verdict

**Ready for the UI phase once B1 and the doc items (S1-S5, S9-S10) are fixed. That is about
an hour of doc work plus a per-cause cap in `judge.py`.** The core's
numbers are real. They reproduce exactly from raw data, and the positional join is
verified three ways. I found no circularity: failed txs run, chunks don't
overlap, and outcomes are never forced. The code issues (S6-S8) are in shadow
scoring paths that have not fired in this run. They should be fixed before the live
scoreboard is shown in a UI, but they don't block building the UI.
Lever 1 is the one change worth making before the demo: one patch edit and one
rerun, and the drift that drives both the 95.14% and the backtest's false alarms
should mostly disappear.

## Fix status (2026-12-10, branch `t3/fix-review-3`)

Everything below was fixed in this branch except the three levers in §4, which
another agent owns and which this branch does not touch (failed-tx rollback in
the replay patch, the whole-replay backtest headline, and the unfunded account +
gas gap). Nothing was pushed and no mainnet transaction was sent.

| Finding | Status | Where |
|---|---|---|
| **B1** precision without its base rate | **fixed** | Every precision now carries the always-say-fail baseline and the precision at mainnet's real failure rate: `README.md`, `docs/backtest-results.md` (old run 53.80% / 56.77% / 0.19%), `docs/mainnet-judge.md` Target 3 (`base-exact` 61.18% / 56.00% / 0.27%), `docs/HANDOFF.md`, `docs/ambitious-core.md`, `docs/CORE.md`, `docs/backtest.md`, and editorial notes on the historical `docs/live/2026-12-08/` records. Precision is truncated, never rounded up (566/925 is 61.18%, not 61.2%). The generated backtest tables print the baseline themselves. |
| **S1** mismatches held only gas | **fixed** | `scripts/judge.py` caps per cause (`--cap`, default 200 per cause key), and `summary.json` counts every cause (74 outcome scenarios, 7 gas message types) instead of the top 30. `data/judge/mismatches.jsonl` regenerated from the 2026-12-09 log: 6,253 lines across 78 cause keys, every outcome direction represented. |
| **S2** wrong exact-gas cause, binary unpinned | **fixed** | `docs/mainnet-judge.md` now says byte-identical sends still differ by 2,600 gas (55,987 txs, p5–p95 2,600–2,650), re-encoded by 3,030, so re-encoding is ~430 of it and the skipped ante handler is the rest. It states plainly that this run did not record whether `FORESIGHT_SIG_GAS` was active. `scripts/replay-exact.sh` writes `bin/fsreplay`'s sha256 and every active `FORESIGHT_*` switch into each chunk log and `run-info.txt`. |
| **S3** "meter tracks mainnet" too strong | **fixed** | `docs/mainnet-judge.md` says "within 0.04–1%, which still flips txs at the limit", cites pos 4,148/4,149/4,154, and adds a gas-margin table (36 of 58 fail→pass are mainnet out-of-gas, median 660 over the limit, ours median 2.59M under; 340 of 17,016 pass→fail are ours-side out-of-gas). |
| **S4** headline is mostly sends | **fixed** | `docs/mainnet-judge.md` publishes VM calls 87.02%, sends 99.82%, all 95.14% together, and adds `/vm.m_run` 22/22. |
| **S5** tx-hash story | **fixed** | Method step 5 gives 92,789/351,124 hashes matching (send 25.5%, m_call 28.2%, addpkg 4.1%); `judge.py` and `replay-exact.sh` say the join is positional; the judge field is renamed `our_hash` in `scripts/gno-local.patch`. |
| **S6** shadow kept the first, failed execute | **fixed** | `internal/shadow/chain.go`: `putExecution` prefers success, keeps the first success, and execute-only MsgRuns are found from `ProposalExecuted` (accepts `id` or `proposal-id`). Regression: `TestExecutionsPrefersSuccessAndFindsExecuteOnlyRun`. |
| **S7** retro record could replace a live one | **fixed** | `internal/shadow/scoreboard.go`: totals rank `before-execution` first, unknown next, `after-execution` last, then time. `WrongClaims` uses the same winner. Regression: `TestSumPrefersBeforeExecution`. |
| **S8** balance claims used block-level reads | **fixed** | The execute tx's own `bank.TransferEvent`s (from `block_results`) decide a balance claim; block-level reads are only a fallback when the events cannot be read. `internal/rpc` now keeps `from`/`to`/`coins`; `ExecutionFinder.LoadTransfers` loads them; `Score` compares the transfer delta. Regression: `TestScoreBalanceFromExecuteTransfers`, `TestLoadTransfers`, `TestBlockEventsKeepsTransfers`. |
| **S9** shadow doc overstated | **fixed** | The `fails` flag is no longer scored separately (`scoring.go`); `data/shadow/scoreboard.jsonl` is re-derived and `docs/shadow.md` regenerated (12 confirmed, 8 wrong, 42 unverifiable, 60.0%). Coverage is 20, not 21; the doc says a constant "it executes" note also scores 20/20 and that only outcomes were verified. Regression: `TestScoreDoesNotDoubleCountFailsFlag`. |
| **S10** stale status docs | **fixed** | `docs/HANDOFF.md` rewritten for the judge/base-exact/shadow state; `README.md` has judge and shadow rows and no longer calls every fork slim; `docs/mainnet-judge.md` is "complete for the 2026-12-09 replay", truth is 382,405 rows through 2,165,545, and `results.jsonl` is named as gitignored/regenerable. |
| **S11** artifact label on a full-replay base | **fixed** | `ArtifactOn(err, exactBase)` returns `drifted-or-already-applied` on base-exact; `foresight backtest -exact-base` selects it. All three `data/backtest-exact/*.table.md` are regenerated. Regression: `TestArtifactExactBaseRenamesState`. |
| **N1** paging dropped a boundary height | **fixed** | `Indexer.SinceAtOrAfter` plus a seen set in `Executions`; a blocked or capped scan logs. |
| **N2** ScoreNotes re-queried scored proposals | **fixed** | The `Has` check runs before `Score`. Regression: `TestScoreNotesDedupesBeforeScoring` asserts zero history calls. |
| **N3** StatusAt implied a historical render | **fixed** | It always uses `Render` and documents that `vm/qrender` ignores height. Regression: `TestStatusAtSendsNoHeight`. |
| **N4** five list pages missed old statuses | **fixed** | `maxStatusPages = 50` (a cap; the list stops at the first empty page), used by retro and live scoring. Regression: `TestHeadStatusesReadsLaterPages`. |
| **N5** test-all skipped judge tests | **fixed** | `scripts/test-all.sh` runs `python3 -I scripts/test_judge.py`. |

Commits: `4e6c8a1` (shadow S6-S9, N1-N4), `755f12c` (backtest B1, S11),
`8c9498c` (judge S1, S5), `c0183df` (replay S2, S5), `c3517e3` (test-all N5),
and the docs pass that adds this section.

Proof on this branch: `gofmt -l .` empty; `go vet ./...` clean;
`go test -race -count=1 -p 2 ./...` 11/11 packages; `bash scripts/test-all.sh`
passes (Go, both Gno packages, and 6/6 judge tests). `scripts/e2e.sh` was not
re-run: it needs the machine-wide node lock and the lever-1 replay holds it for
~70 minutes, and no change here touches a node-facing path (the changed RPC
decode is covered by a unit test). The judge and base-exact numbers above were
not re-measured by this branch; the lever-1 rerun will change them.

Known limitation of this branch's S8 fix: `LoadTransfers` makes one
`block_results` read per pending execute transaction, and the fallback is still
block-level when that read fails. That is the intended trade for correctness;
the live scoreboard should be observed once before it is shown in a UI.
