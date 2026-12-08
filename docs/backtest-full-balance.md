# Backtest on a fork that keeps every balance (Dec 8)

**Result: the same numbers as the trimmed fork.** Keeping all 3.26M genesis balances changed nothing.

| Fork base | Predicted | Exactly right | Right outcome | Said pass, failed |
|---|---|---|---|---|
| `base-backtest` (slim + 58 funded corpus signers) | 775 / 778 | 52 | 608 | 167 |
| `base-full` (slim + every genesis balance) | 775 / 778 | 52 | 608 | 167 |

Per-class rows are the same too (vesting-locked 20/345, out-of-gas 23/290, storage-deposit 0/46, ...).

## What this tells us
- Missing balances were not why the predictions missed. The misses come from **state drift**:
  the fork simulates at head (vesting locks expired since, realm state that the slim replay never
  ran, gas near the limit), not at the transaction's own height.
- So the honest next step for a fairer backtest is replaying non-governance realms or forking per
  height epoch, not more balances. The trimmed base stays the default (2 min vs 17 min to build).

## How it was built
- First two attempts stalled: the node finished loading genesis, then never made a first block.
  The cause was a too-tight memory cap (Go heap limit 5 GiB, cgroup MemoryHigh 5.5 GB): the live
  heap sat at the cap, so the process spent its time collecting garbage.
- Third attempt: `FSNODE_GOMEMLIMIT=8GiB FSNODE_MEMORY_HIGH=infinity FSNODE_MEMORY_MAX=9800M
  FSNODE_MEMORY_SWAP_MAX=14G scripts/fork.sh --keep-balances --refresh --base .cache/fork/base-full
  --genesis .cache/fork/genesis_fullbal.json --unit foresight-fork-full --extra-balances .cache/fork/corpus_bal.txt`
- Genesis load 1020 s at ~4–5 GB RSS (with other work running on the 10 GB machine), first block
  right after; base is 2.0 GB on disk. Replay content is the same 1,867 txs up to block 1,910,636.
- Backtest: `scripts/predict-run.sh --base .cache/fork/base-full --genesis .cache/fork/genesis_fullbal.json
  --unit foresight-predict-full --out data/backtest-full --restart` (same memory env): 34 s for the
  778 failed txs, 60 s total with node start. Tables in `data/backtest-full/`.
