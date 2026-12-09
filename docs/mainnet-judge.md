# Mainnet as the judge

Status: **in progress** (2026-12-09). This file records the method, the numbers
as they land, and every mismatch with a stated cause.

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
   the switches to the genesis replay: `FORESIGHT_REPLAY_FAILED=1` executes
   failed txs instead of skipping them, `FORESIGHT_RESUME=1` continues on a
   committed data dir, and `FORESIGHT_JUDGE_OUT` appends one JSON line per
   historical tx (our outcome, gas, error, events, next to the source
   metadata). `FORESIGHT_SIG_GAS=1` adds back the signature-verification gas
   the replay skips: 590 ugnot-gas for ed25519 and 1000 for secp256k1, the
   values in mainnet's `auth.params`. `FORESIGHT_JUDGE_OFFSET` (the chunk's
   first global position) and `FORESIGHT_JUDGE_CHUNK` are recorded on every
   line. The replay runs with `gas_replay_mode` unset — the real VM gas meter,
   not `source` — and each tx's header height/time is the tx's own, as the
   hardfork replay format already does.
4. **Resumability.** `scripts/replay-exact.sh` splits the history into 18
   chunks of 20k txs and runs `bin/fsreplay` once per chunk on the same data
   dir: chunk 0 does InitGenesis, later chunks skip it (`FORESIGHT_RESUME=1`)
   and commit once. A crash costs one chunk. `.cache/fork/exact/progress.tsv`
   lists the committed chunks; re-running the script continues after it. At
   the end the replayed app DB takes its consensus shape (state.db +
   blockstore.db) from a `scripts/fork.sh` base — same one local validator,
   same chain id, a committed block at 1910654 — and `fsreplay -patch-state`
   rewrites the state's AppHash to the replayed one. `base-full` is preferred
   when present; `base` is the same shape and is the fallback on a clean
   rebuild (`FSNODE_EXACT_SHAPE` overrides).
5. **Join.** By replay position, not by tx hash. A re-serialized
   `MsgAddPackage` body does not always reproduce mainnet's hash (only 14 of
   100 checked bodies at height 9,671 did), but the export order is the chain
   order: `make_replay.py` already proves every body's height lies in its
   export file's block range, and the indexer dump is ordered by (height,
   index). Each judge line carries `off` (txs before this chunk) plus `ix`, so
   `off+ix` is the global position; the height is cross-checked against the
   indexer's row.
6. **Score.** `scripts/judge.py` dedupes by position (a resumed chunk
   re-executes its txs), joins with the truth and computes same outcome, exact
   gas, same error class and same events per tx. Every joined tx counts.

## What the replay cannot reproduce, by construction

These are named before the score, not after, and they are *not* excluded from
the numbers:

- **Account sequences are not advanced.** The hardfork replay skips signature
  verification, and with it the ante handler's sequence increment. A mainnet tx
  that failed on a stale/future sequence is therefore not reproduced; the tx
  executes and may pass.
- **Signatures are not verified.** A tx that failed mainnet signature checks
  can pass here. The *gas* those verifications cost is added back per
  signature (`FORESIGHT_SIG_GAS=1`) so the gas comparison is not systematically
  low, but the outcome comparison is not corrected.
- **Storage deposit pricing and gas metering are v1.8.0's**, which may differ
  from the binary that executed an old tx (this is what `gas_replay_mode=source`
  exists to hide; we do not use it, because hiding it is the point of the judge).
- **Commits happen per chunk, not per height.** State-dependent effects of
  `EndBlock` between two mainnet heights (validator set changes, proposal
  tallies updated by the end blocker) are applied on the next replayed height,
  not at their exact height. The query store version is therefore not the chain
  height; the node's reported height is mapped (see `SetForesightHeightBase` in
  scripts/gno-local.patch), and historical queries by height are unavailable on
  base-exact.

## Numbers

Run of 2026-12-09 20:52–21:59 UTC: 18 chunks, no crash, one node at a time.
`data/judge/summary.json` is the machine-readable copy; `data/judge/results.jsonl`
is one line per joined tx (gitignored, 45 MB); `data/judge/mismatches.jsonl`
holds capped examples of every cause.

| | |
|---|---|
| replayed txs | 351,124 |
| joined with mainnet | 351,124 (0 height mismatches, 0 torn lines) |
| same outcome | **334,050 (95.14%)** |
| exact gas | **0 (0.00%)** |
| gas within 1% | **326,111 (92.88%)** |
| same error class | 333,774 (95.06%) |
| same events | 324,129 (92.31%) |

Outcome split: both pass 333,330; both fail 720 of mainnet's 778; **mainnet
failed and we passed 58**; **mainnet passed and we failed 17,016**.

By message type (same outcome): `/bank.MsgSend` 221,237/221,641 (99.82%),
`/vm.m_addpkg` 594/612 (97.06%), `/vm.m_enablepkg` 623/641 (97.19%),
`/vm.m_call` 111,543/128,177 (87.02%), sessions 31/31.

### Mismatch causes

- **The 58 fail→pass** are the documented limits of skipping signatures and
  sequences, plus v1.8.0 gas: 36 out-of-gas, 17 vesting-locked, 3 launchpad
  bid, 2 storage-deposit. The first is height 67,460 (out-of-gas): mainnet ran
  out, the newer meter does not, so the tx lands and its state changes do not
  roll back.
- **The 17,016 pass→fail** are downstream state drift, not 17,016 independent
  bugs. They start at height 139,559 (`[GNOSWAP-POOL-007] zero liquidity`,
  ours 73.6M gas against mainnet's 165M: the position the call needs does not
  exist here). The biggest groups are `unknown address error` 2,851,
  gnoswap position-not-exist 1,873, router slippage 1,759, insufficient
  balance 1,663 + 939, gnoswap token-not-exist 1,179, launchpad deposit 874.
  Once one realm write diverges, the position/liquidity/token ids and
  balances it created drift and every later call that reads them can fail.
- **Exact gas is 0% for a mechanical reason.** `BaseApp.Deliver` re-serializes
  each tx, so `TxBytes` (and therefore the 10-gas-per-byte size charge) is not
  mainnet's wire bytes. The difference is nearly constant: median
  `src_gas - ours` is 3,030, and 91% of successes are within 3,100. That is
  the skipped signature verification (590 ed25519 / 1000 secp256k1; the
  `FORESIGHT_SIG_GAS` correction is committed but this run's binary predates
  it) plus about 244 bytes of re-serialization at 10 gas/byte. 92.88% are
  within 1%, so the meter itself tracks mainnet; the constant offset is the
  re-encoding, not a VM regression.

## Target 1: the base boots and is compared with mainnet

`scripts/verify-exact.sh` starts a node on `base-exact` (23 s) at height
1910656 and compares pages and balances with mainnet at the last replayed
height, 1910636: **7 of 12 pages and 5 of 8 balances match exactly.**

- Matching: GovDAO pages (`r/gov/dao:0`, `:20`, member store + members), valset,
  valopers, blog; balances for the aeddi, m0rgan, gzhj, mpkp and qv3d accounts.
- Differing: `r/gov/dao:` 827 vs 844 bytes, and `r/gnoland/wugnot`,
  `r/sys/users`, `r/gnoswap/gns` same length but different content — realm
  state written by the drifted calls above. Three balances differ by the same
  drift: manfred +3.2 GNOT, ecsuj +130 GNOT, y7h659 +14.5k ugnot.
- The consensus shape comes from `.cache/fork/base`; a base built by the
  current `fork.sh` ends at 1910655, so the last chunk must be committed with
  `FSNODE_EXACT_HEIGHT=1910655` (this run set the height base on the finished
  data dir instead of re-executing chunk 17).

## Target 3: backtest on base-exact vs the old base

`scripts/predict-run.sh --base .cache/fork/base-exact --genesis
.cache/fork/genesis_exact.json --out data/backtest-exact --corpora "failed
succeeded" --restart` (148 s including node start). Both corpora are simulated
at the exact-state head 1910656–9, still at head rather than each tx's height.

| | old `base-backtest-live` | `base-exact` |
|---|---:|---:|
| judged | 1,365 | 1,350 |
| exactly right (outcome + class) | 117 (8.6%) | **330 (24.4%)** |
| right about pass/fail | 676 (49.5%) | **801 (59.3%)** |
| precision | 53.8% | **61.2%** |
| recall | 78.5% | 74.9% |
| false-alarm rate | 88.5% | **60.4%** |
| skill-only precision | 22.9% | **45.0%** |
| skill-only recall | 20.0% | **38.9%** |

22 transactions are not predicted on base-exact (18 pre-execution
storage-deposit, 2 pad, 1 code-bearing, 1 session) against 7 on the old base,
so the two runs are close but not identical in coverage. The old numbers are
in `docs/backtest-results.md`; the new tables are in `data/backtest-exact/`.
Artifacts still dominate the remaining false alarms: 189 deadline-passed-at-head
and 82 realm-state-not-replayed.

## Progress log

- 2026-12-09 18:45: method fixed (chunked replay + judge log + positional
  join). 18 chunk genesis files built; chunk 0 queued on the machine-wide
  `.cache/fork/heavy.lock` (another agent held it for a long shadow run).
- 2026-12-09: truth fetch complete, 351,739 txs up to height 1,916,552. Checked
  the positional join end to end: all 351,124 export heights equal the
  indexer's row at the same position (0 mismatches), and both sides have
  exactly 778 failed txs.
- 2026-12-09 20:52–21:59: full replay, 18/18 chunks, 351,124 txs, no crash;
  base-exact 643 MB; judge numbers above. State was deleted at 20:25 and
  rebuilt from public sources (`docs/rebuild-cache.md` on main). The run used
  the pre-`off`/sig-gas binary that was in this worktree's `bin/`; the judge
  line's `off` is zero-and-omitted for chunk 0 and present for chunks 1–17, so
  the positional join is complete (351,124 unique positions).
