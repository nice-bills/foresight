# Replay findings (fork of mainnet on a local node)

Log of what works / what was measured. Newest at the bottom. Machine: 10 GB RAM (1-2 GB free,
another process eats ~7 cores), btrfs disk.

## 1. How the fork is built

`gnogenesis fork generate` was read (`.cache/gno/contribs/gnogenesis/internal/fork`). It wants
txs **with** height/signer metadata (it fetches them from an RPC, 1.9M blocks) and loads the whole
58 MB genesis in RAM. We use our own pipeline instead, which only needs tx-exports + the public indexer:

1. `scripts/fetch_heights.py` -> `data/heights.jsonl`: per tx `[block_height, ok, gas_used, gas_wanted]`
   from the tx-indexer (71 requests of 5000 rows, ~10 min). tx-exports have **no heights and no
   success flag**.
2. `scripts/make_replay.py` -> `.cache/fork/replay.jsonl`: joins the two; checks every height is inside
   its export file's block range (351,124 txs, 0 mismatches; 778 failed = exactly the 778 in
   `data/corpus/failed.jsonl`).
3. `scripts/gentrim` (Go): streams the mainnet genesis (balances trimmed to the 6.4k addresses seen in
   txs + our 3 test keys), swaps the validator set for our single local validator, sets
   `gas_replay_mode=source`, `initial_height=1910637`, appends the replay txs and the member-swap txs.
4. `gnoland start -genesis ... -skip-genesis-sig-verification -skip-failing-genesis-txs`; InitChain
   replays every tx.

### Why heights matter (first failed attempt)
Replaying the raw export (timestamps only, no heights) diverged immediately: 407 of 2993 txs failed vs
35 on mainnet. Causes: package deploys run in **inert mode** (parked until `MsgEnablePackage`) only when
`ctx.BlockHeight() > 0`, so every redeploy hit "package already exists"; vesting locks, stake-history
realms etc. depend on height; failed mainnet txs must be skipped (`failed:true`) because in `source`
gas mode nothing runs out of gas anymore.
With heights + `failed` flags: first 2993 txs -> 0 failures, 35 skipped (= mainnet's 35).

### Local patch
`scripts/gno-replay-progress.patch` (apply in `.cache/gno`): logs replay progress every 1000 txs.
Without it InitChain is silent for the whole replay.

## 2. Accounts the slim replay never creates (2026-12-07)

The slim replay drops bank sends, so an address funded after genesis has no account at
head and its transactions stop in the ante handler with `unknown address error`. Measured on
the slim base: 58 of the 319 corpus callers have no genesis balance, and they cover 161 of
the 778 failed corpus lines (38 of the first 105).

Fix that works: `scripts/corpus_signers.py` lists those addresses and
`gentrim -extra-balances` funds them (1e12 ugnot, the same top-up `make_replay --slim`
already gives replay signers). Result on the backtest base: replay unchanged (1,867 txs,
5 failures, 8 skipped, 60 s) and 775 of 778 corpus txs predicted; the first 105 (of which 69
were predicted before) now have no skip at all.

Two fixes that do not work:

- `gentrim -keep-all-balances` (all 3.26M genesis balances, no allowlist). Genesis 321 MB,
  InitChain 5m20s, node RSS 5.3 GB on a 10 GB box, and the RPC stopped answering while the
  machine swapped. The base is not usable here.
- giving the 58 signers their *head* balance (7.99e5 to 2e8 ugnot) instead of a top-up. The
  first try also duplicated the line `-topup` had already written for the same address, so the
  genesis array held two lines for one address; the replay then failed 98 extra txs (103 vs 5),
  mostly `insufficient funds`, because an earlier tx's fee was larger than that head balance.
  `gentrim` now drops a second balance line for an address, and the base uses the fixed 1e12
  top-up.
