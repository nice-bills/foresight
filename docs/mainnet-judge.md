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
   hash, success, gas, error and the four event shapes. The join to our replay
   is by tx hash (sha256 of the amino-encoded body), never by position.
3. **Replay.** A local patch to the gno build (scripts/gno-local.patch) adds two
   switches to the genesis replay: `FORESIGHT_REPLAY_FAILED=1` executes failed
   txs instead of skipping them, and `FORESIGHT_JUDGE_OUT` appends one JSON line
   per tx (our outcome, gas, error, events, next to the source metadata). The
   replay runs with `gas_replay_mode` unset — the real VM gas meter, not
   `source` — and each tx's header height/time is the tx's own, as the hardfork
   replay format already does.
4. **Resumability.** `scripts/replay-exact.sh` splits the history into 18
   chunks of 20k txs and runs `bin/fsreplay` once per chunk on the same data
   dir: chunk 0 does InitGenesis, later chunks skip it (`FORESIGHT_RESUME=1`)
   and commit once. A crash costs one chunk. `.cache/fork/exact/progress.tsv`
   lists the committed chunks; re-running the script continues after it.
5. **Score.** `scripts/judge.py` dedupes the judge log by hash (a resumed chunk
   re-executes its txs), joins with the truth and computes same outcome, exact
   gas, same error class and same events per tx. Every joined tx counts.

## Numbers

Filled in by the run; `data/judge/summary.json` is the machine-readable copy.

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

- 2026-12-09: method fixed (chunked replay + judge log + hash join). Building
  the 18 chunk genesis files, then the replay.
