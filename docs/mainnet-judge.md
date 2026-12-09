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

`data/judge/summary.json` is the machine-readable copy; `data/judge/results.jsonl`
is one line per joined tx (gitignored). This table is filled by the run.

| | |
|---|---|
| replayed txs | _(pending)_ |
| joined with mainnet | _(pending)_ |
| same outcome | _(pending)_ |
| exact gas | _(pending)_ |
| gas within 1% | _(pending)_ |
| same error class | _(pending)_ |
| same events | _(pending)_ |

## Progress log

- 2026-12-09 18:45: method fixed (chunked replay + judge log + positional
  join). 18 chunk genesis files built; chunk 0 queued on the machine-wide
  `.cache/fork/heavy.lock` (another agent held it for a long shadow run).
- 2026-12-09: truth fetch complete, 351,739 txs up to height 1,916,552. Checked
  the positional join end to end: all 351,124 export heights equal the
  indexer's row at the same position (0 mismatches), and both sides have
  exactly 778 failed txs.
