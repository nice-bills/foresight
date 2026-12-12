# Mainnet as the judge

Status: **done (2026-12-12)**. Three levers landed on top of the 2026-12-09 run,
and this file records the method, the numbers before and after each lever, and
every mismatch with a stated cause.

Goal (docs/ambitious-core.md, target 2): replay every mainnet transaction in
height order, at its own height and time, with real gas and failed transactions
executed, then grade the fork against what mainnet itself did. Nothing is
broadcast: the replay is local and the only network calls are read-only queries
to `indexer.gno.land` and `rpc.gno.land`.

## Method

1. **Bodies.** `data/tx-exports` (the public export of `gnoland1`) holds every
   signed transaction body. `scripts/make_replay.py` joins them, in order, to
   `data/heights.jsonl` (height, ok, gas_used, gas_wanted) and writes
   `.cache/fork/replay-full.jsonl`: 351,124 txs, 778 of them failed on mainnet,
   the chain's own 96 genesis txs excluded (they are still in the genesis).
2. **Truth.** `scripts/fetch_truth.py` asks the tx-indexer for every tx once
   and keeps the compact result `.cache/fork/truth.jsonl`: height, index,
   success, gas, error and the four event shapes.
3. **Replay.** A local patch to the gno build (scripts/gno-local.patch) adds
   the switches to the genesis replay:
   - `FORESIGHT_REPLAY_FAILED=1` executes failed txs instead of skipping them.
     With `FORESIGHT_SIG_GAS=1` their **message writes are reverted** after
     execution (`BaseApp.runTx` drops the msg cache), because mainnet reverted
     them. The **ante writes stay** (the fee and the sequence bump), because
     mainnet commits those even when a message fails. The tx is still scored
     from its own result, so a fail→pass remains a miss.
   - `FORESIGHT_SIG_GAS=1` also charges the ante work the replay otherwise
     skips, in the real gas meter: signature verification (590 ed25519 /
     1000 secp256k1 from mainnet's `auth.params`), the sequence/account write,
     and the per-byte size charge of the **source** tx bytes. The last one was
     missing because `BaseApp.Deliver` called `getContextForTx(..., nil)`, so
     `TxBytes` was empty and the 10-gas-per-byte charge was zero. `Deliver` now
     passes the amino-binary tx bytes, whose length equals the indexer hash's
     wire bytes (verified: a hash-matching MsgSend's median source−ours gap was
     exactly `len(tx) × 10`, 2,600-2,630 gas).
   - `FORESIGHT_RESUME=1` continues on a committed data dir.
   - `FORESIGHT_JUDGE_OUT` appends one JSON line per historical tx (our
     outcome, gas, error, events, next to the source metadata).
   - `FORESIGHT_JUDGE_OFFSET` (the chunk's first global position) and
     `FORESIGHT_JUDGE_CHUNK` are recorded on every line.
   The replay runs with `gas_replay_mode` unset — the real VM gas meter, not
   `source` — and each tx's header height/time is the tx's own, as the
   hardfork replay format already does.
4. **Resumability.** `scripts/replay-exact.sh` splits the history into 18
   chunks of 20k txs and runs `bin/fsreplay` once per chunk on the same data
   dir: chunk 0 does InitGenesis, later chunks skip it (`FORESIGHT_RESUME=1`)
   and commit once. A crash costs one chunk. `.cache/fork/exact/progress.tsv`
   lists the committed chunks; re-running the script continues after it. At
   the end the replayed app DB takes its consensus shape (state.db +
   blockstore.db) from a `scripts/fork.sh` base — same one local validator,
   same chain id, a committed block at 1910655 — and `fsreplay -patch-state`
   rewrites the state's AppHash to the replayed one. A final empty commit sets
   the height base to `1910655:19` so the node and the consensus shape agree
   on the last height (without it the node replays the shape's block and
   panics on the app hash). `base-full` is preferred when present; `base` is
   the same shape and is the fallback (`FSNODE_EXACT_SHAPE` overrides).
5. **Join.** By replay position, not by tx hash. A re-serialized
   `MsgAddPackage` body does not always reproduce mainnet's hash (92,789 of
   351,124 hashes match), but the export order is the chain order: each judge
   line carries `off` (history txs before this chunk) plus `ix`, and chunk 0
   also carries the chain's **96 genesis txs** first. `judge.py` subtracts
   each chunk's non-history prefix, so the first history tx is position 0 and
   the last is 351,123. The height is cross-checked against the indexer's row
   at the same position.
6. **Score.** `scripts/judge.py` dedupes by position (a resumed chunk
   re-executes its txs), joins with the truth and computes same outcome, exact
   gas, gas within 1%, same error class and same events per tx. It also
   computes the pass/fail confusion matrix, precision, recall and false-alarm
   rate at mainnet's real base rate, and the always-say-fail baseline beside
   them. Every joined tx counts.

## What the replay cannot reproduce, by construction

These are named before the score, not after, and they are *not* excluded from
the numbers:

- **Account sequences**: the replay sets each signer's source sequence before
  its tx (from `SignerInfo`) and now also advances the sequence. A mainnet tx
  that failed on a stale/future sequence is still not rejected, because the
  signature/sequence check itself is skipped.
- **Signatures are not verified.** A tx that failed mainnet signature checks
  can pass here. The *gas* those verifications cost is charged in the meter
  (`FORESIGHT_SIG_GAS=1`), so the gas comparison is not systematically low,
  but the outcome comparison is not corrected.
- **Storage deposit pricing and gas metering are v1.8.0's**, which may differ
  from the binary that executed an old tx (this is what `gas_replay_mode=source`
  exists to hide; we do not use it, because hiding it is the point).
- **Commits happen per chunk, not per height.** State-dependent effects of
  `EndBlock` between two mainnet heights (validator set changes, proposal
  tallies updated by the end blocker) are applied on the next replayed height,
  not at their exact height. The query store version is therefore not the chain
  height; the node's reported height is mapped (see `SetForesightHeightBase` in
  scripts/gno-local.patch), and historical queries by height are unavailable on
  base-exact.
- **The store cache is per chunk, not per block.** A gas read that is a cache
  miss in mainnet's fresh per-block cache can be a hit in the replay's 20k-tx
  cache, so a few VM calls still meter a little differently. This is the main
  residual gas difference; it is why exact gas is 16.7% and not higher.

## Numbers

Final run of 2026-12-12 20:44–22:05 UTC: 18 chunks, no crash, one node at a
time. `data/judge/summary.json` is the machine-readable copy; the judge log is
`.cache/fork/exact-lever3/judge.jsonl`; `data/judge/mismatches.jsonl` holds up
to 40 examples per cause and class (it is not a full list). The previous two
runs are kept: `.cache/fork/exact-before/judge.jsonl` (2026-12-09) and
`.cache/fork/exact-lever1/judge.jsonl` (lever 1).

| | |
|---|---|
| replayed txs | 351,124 |
| joined with mainnet | 351,124 (0 height mismatches, 0 torn lines) |
| same outcome | **343,020 (97.69%)** |
| exact gas | **58,749 (16.73%)** |
| gas within 1% | **336,158 (95.74%)** |
| same error class | 342,924 (97.66%) |
| same events | 333,316 (94.93%) |

Outcome split: both pass 342,315; both fail 705 of mainnet's 778; **mainnet
failed and we passed 73**; **mainnet passed and we failed 8,031**.

By message type (same outcome / exact gas):

| msg | txs | same outcome | exact gas |
|---|---:|---:|---:|
| `/bank.MsgSend` | 221,641 | 221,374 (99.88%) | 55,545 (25.06%) |
| `/vm.m_call` | 128,177 | 120,341 (93.89%) | 3,159 (2.46%) |
| `/vm.m_addpkg` | 612 | 612 (100%) | 23 (3.76%) |
| `/vm.m_enablepkg` | 641 | 641 (100%) | 13 (2.03%) |
| `/auth.m_create_session` | 27 | 27 (100%) | 8 (29.63%) |
| `/vm.m_run` | 22 | 21 (95.45%) | 0 |

### Before and after each lever

| | 2026-12-09 | lever 1: revert failed-tx writes | lever 1+3: ante gas + size |
|---|---:|---:|---:|
| same outcome | 334,050 (95.14%) | 343,031 (97.70%) | 343,020 (97.69%) |
| pass→fail | 17,016 | 8,007 | 8,031 |
| fail→pass | 58 | 86 | 73 |
| exact gas | 0 (0.00%) | 0 (0.00%) | 58,749 (16.73%) |
| gas within 1% | 326,111 (92.88%) | 335,925 (95.67%) | 336,158 (95.74%) |
| failure-detector precision | 4.06% | 7.95% | 8.07% |
| failure-detector recall | 92.5% | 88.95% | 90.62% |
| false-alarm rate | 4.86% | 2.29% | 2.29% |

**Lever 1 cut the mismatches from 17,074 to 8,093: 8,981 vanished.** The
pass→fail group fell by 9,009 (17,016 → 8,007) and the fail→pass group rose by
28 (58 → 86), because the state now follows mainnet's outcome while the score
still follows ours. The gnoswap/wugnot cascade the old run documented is mostly
gone.

**Lever 3 changed the outcome by 11 txs** (97.70 → 97.69): recall improved
(86 → 73 misses) and 18 GovDAO vote/execute calls that the old, undercharged
meter let pass now run out of gas, because their replayed VM work is a few
percent above mainnet's. That is the honest cost of charging what mainnet
charged; the old pass was an artifact of the missing 2.6-3.2k size charge.

### The gas gap, before and after

For successful `/bank.MsgSend` txs, the median `source_gas − our_gas` by hash:

| | hash matches mainnet | re-encoded (+43 bytes) |
|---|---:|---:|
| before lever 3 | 2,755 (p5–p95 2,733–2,856) | 3,215 (3,092–3,247) |
| after lever 3 | **0 (p5–p95 0)** | **430 (p5–p95 430)** |

The constant was not signature gas alone. The old judge log **already** added
the 1,000/590 signature cost after the fact; the remaining ~2.6k was the
transaction-size charge, skipped entirely because `Deliver` passed a nil
`TxBytes` to the context. The fix passes the real tx bytes to the ante handler
and charges signature gas in the meter instead of after it. The sequence write
adds ~60 gas (the account key was already charged for the fee, and the store
refunds the duplicate). The remaining 430 on re-encoded txs is exactly the
43-byte difference between our amino re-encoding and the source wire.

### Mismatch causes

- **The 8,031 pass→fail** are downstream state drift, not 8,031 independent
  bugs. The big groups: `unknown address error` 2,810, gnoswap
  position-does-not-exist 877, gnft token-does-not-exist 536, launchpad
  invalid-owner 399, insufficient balance 391 + 343, router slippage 364,
  position slippage 346, router insufficient-balance 287, staker
  position-not-found 258. Most are one realm (guardians) or one family
  (gnoswap).
- **The 73 fail→pass** are the documented limits: skipped signature/sequence
  checks, older gas metering, and vesting/storage-deposit timing.
- **The guardians unfunded account was traced but not fixed.** Position
  186,004 (h 958,061) is the sale treasury `g1lp547…` sending
  17,819,998,366 ugnot to `g1a72v…`. It fails `insufficient coins` here, and
  the 2,762 txs signed by `g1a72v…` after it fail `unknown address` because the
  account was never created. The treasury is **1.045 GNOT short**: nine
  guardians `Mint` calls that mainnet passed (six out-of-gas, three
  vesting/storage-deposit) failed on replayed state, so their payments never
  reached it. This is not a single failed funding send, and it was not fixed;
  it is the largest remaining group and the next real lever. Its state writes
  are correctly reverted, so it does not spread beyond that treasury.

## Target 1: the base boots and is compared with mainnet

`scripts/verify-exact.sh` starts a node on `base-exact` (14 s) at height
1910655 and compares pages and balances with mainnet at the last replayed
height, 1910636: **2 of 12 pages and 1 of 8 balances match exactly.** The node
boots only after the final empty commit described in Method step 4.

- Matching: `r/sys/validators/v2`, `r/gnoland/blog`, and the qv3d balance.
- The large-account drift is much smaller than the old base: ecsuj is
  +256,600 ugnot from mainnet (was +130 GNOT), manfred is −77.8M (was
  +3.16 GNOT). Several small accounts moved the other way by 0.1–3.1M ugnot.
- Worse pages: 18 GovDAO vote/execute calls that the old meter let pass now
  fail at the gas limit, so the proposal state they write is missing
  (`r/gov/dao:20` is empty). This is the same 97.70 → 97.69 trade-off above,
  seen in state. The next base should either fix those calls' gas or accept
  them as known misses.

## Target 3: the whole-mainnet replay is the headline backtest

This is the honest backtest: every mainnet tx, at its own height, on replayed
state, graded against what mainnet did. It is not a corpus and it has mainnet's
real base rate (778 / 351,124 = 0.22% failures).

| | whole-mainnet replay (2026-12-12) | at-head corpus backtest (2026-12-08) |
|---|---:|---:|
| txs graded | 351,124 | 1,350 |
| true positives (fail called, failed) | 705 | 566 |
| false positives (fail called, passed) | 8,031 | 359 |
| false negatives (pass called, failed) | 73 | 190 |
| true negatives | 342,315 | 235 |
| **precision** | **8.07%** | **61.2%** |
| **recall** | **90.62%** | **74.9%** |
| **false-alarm rate** | **2.29%** | **60.4%** |
| mainnet failure rate | 0.22% | 56.0% (corpus) |
| **always-say-fail precision** | **0.22%** | **56.0%** |
| always-say-fail recall | 100% | 100% |
| always-say-fail false-alarm rate | 100% | 100% |
| exactly right (outcome + class) | 342,924 (97.66%) | 330 / 1,350 (24.4%) |

The corpus is about 250× richer in failures than mainnet, so its 61.2%
precision is only +5.2 points over saying "fail" for everything (56.0%), and at
mainnet's real base rate the same recall and false-alarm rate give 0.27%
precision. The replay's 8.07% is 37× the constant baseline at the real rate,
with 2.29% false alarms. Read every precision beside its base rate.

The old at-head tables are kept in `data/backtest-exact/` and
`docs/backtest-results.md`; they still describe the 1,350-tx corpus run, not
this one. Their artifact labels are unchanged.

## Progress log

- 2026-12-09 18:45: method fixed (chunked replay + judge log + positional
  join). 18 chunk genesis files built; chunk 0 queued on the machine-wide
  `.cache/fork/heavy.lock` (another agent held it for a long shadow run).
- 2026-12-09: truth fetch complete, 351,739 txs up to height 1,916,552.
  Checked the positional join end to end: all 351,124 export heights equal the
  indexer's row at the same position (0 mismatches), and both sides have
  exactly 778 failed txs.
- 2026-12-09 20:52–21:59: full replay, 18/18 chunks, 351,124 txs, no crash;
  base-exact 643 MB; numbers 95.14% / 0% / 92.88%. This is the "before" column.
- 2026-12-12 20:44–22:05: lever 1 + lever 3 replay, 18/18 chunks, 351,124 txs,
  base-exact 652 MB; numbers 97.69% / 16.73% / 95.74%. `scripts/e2e.sh`
  56/56 after the rebuild.
