# Backtest results: real mainnet transactions, 2026-12-07

The chain is the judge: 778 real transactions that failed on mainnet were replay-simulated
on a local fork through `foresight predict`, then scored against what mainnet actually said.
Nothing was broadcast anywhere; the simulation is a read-only `.app/simulate` query.

| | |
|---|---|
| corpus | `data/corpus/failed.jsonl`, 778 txs, heights 26,202–1,908,255 |
| fork | `.cache/fork/base-backtest`, slim replay through 1,910,636, GovDAO T1 swapped to local keys |
| fork height when predicting | 1,910,654 (the node keeps producing blocks during the run) |
| predicted | 775 / 778 (99.6%) |
| **exactly right** (outcome and error kind) | **52 / 775 (6.7%)** |
| right outcome (pass/fail) | 608 / 775 (78.5%) |
| said "fail", was right | 608 / 608 (100%) |
| said "pass", was wrong | 167 |
| said "fail", was wrong | 0 |
| wall time | base build: ~1 min genesis + 80 s replay; predict 49 s, govdao 2 s, node up 20 s (71 s total) |

Read the two rates together: Foresight was **never wrong when it said a transaction would
fail**, but it only caught 78.5% of the failures, and only 6.7% for exactly the same reason.
The gap is state drift, not a modelling error: at head the fork usually fails earlier in the
call path (a swap expired, a balance moved) rather than at the original line.

## Per error class

`Right outcome` = the fork also said this transaction fails. `Exact` = same error class too.

| What mainnet said | Txs | Right outcome | Exact |
|---|---:|---:|---:|
| `vesting-locked` | 345 | 224 | 20 |
| `out-of-gas` | 290 | 260 | 23 |
| `storage-deposit` | 46 | 45 | 0 |
| `panic:send at least #ugnot for the bid, got #ugnot` | 36 | 36 | 0 |
| `insufficient-coins` | 15 | 0 | 0 |
| `panic:nothing revealed` | 13 | 13 | 0 |
| `panic:[GNOSWAP-POOL-#] zero liquidity` | 7 | 7 | 0 |
| `panic:already paid out` | 3 | 3 | 0 |
| `panic:pad: Transfer # more WUGNOT to pad then Buy` | 3 | 3 | 0 |
| `panic:[GNOSWAP-POSITION-#] slippage failed` | 2 | 2 | 0 |
| `panic:access restricted: not moderator` | 2 | 2 | 2 |
| `panic:internal error` | 2 | 2 | 2 |
| `panic:[GNOSWAP-ROUTER-#] transaction expired` | 2 | 2 | 2 |
| 9 one-off classes (`nothing to withdraw`, `member not found`, `insufficient balance`, `pool is closed`, …) | 9 | 9 | 3 |

## Not predicted (3 of 778)

| Why | Txs | Why exactly |
|---|---:|---|
| `code-bearing` | 1 | `MsgAddPackage` at 408,521: simulate verifies signatures, and the historical sequence is gone |
| `session` | 1 | `auth.m_create_session` at 1,580,046: the fork already replayed the session creation |
| `pre-execution` | 1 | 230,697: a vesting account holds 5,241 ugnot at genesis and 72,208 at the fork height; the 181,470 ugnot fee stops it in the ante handler |

The earlier smoke run lost 36 of the first 105 transactions to `unknown address error` because
gentrim trimmed accounts. The new base adds the 58 corpus signers that have no genesis balance
(`scripts/corpus_signers.py` → `gentrim -extra-balances`), and **all 105 of the first slice are
now predicted** (was 69/105), 94 with the right outcome.

## Examples Foresight would have caught before broadcast

Real hash, height, mainnet error and the simulated error are the same class; gas is the fork's.

| Height | Tx (base64 sha256, truncated) | Call | Mainnet said | Foresight said |
|---:|---|---|---|---|
| 26,202 | `3uhfVa/+1oJQ…` | `r/gnoland/blog.ModAddPost` by a non-moderator, 2 msgs in one tx | `access restricted: not moderator` | `access restricted: not moderator` (9,155,426 gas vs 9,155,584 on mainnet) |
| 50,852 | `pSBPX5ELUuGl…` | `r/…/gems5/campaign.SetApprovedConsumer` | `internal error` | `internal error` |
| 112,782 | `W7dEv+/JWSgw…` | `r/gov/dao.MustVoteOnProposalSimple(5, YES)` by a non-member | `member not found` | `member not found` |
| 289,351 | `vOXKeWsx7A4v…` | `r/gnoswap/gns.Transfer` of 133 GNOT | `insufficient balance` | `insufficient balance` |
| 507,306 | `OUXDidVvETcU…` | `r/…/bubblerumble3.Withdraw` | `nothing to withdraw` | `nothing to withdraw` |

The first one is the strongest: same caller, same two-message body, same gas to within 158
units, and the permission error that mainnet rejected at 26,202 is reproduced at the fork head, 1,910,654.

## Where this score is not fair to Foresight

These classes cannot be judged by a fork whose head is 1.88M blocks after the transaction.
The numbers above count them anyway, which pulls the exact rate down.

- **Vesting (345 txs, the largest class).** Locks that were active at the transaction's height
  have expired at head: 121 of 345 now pass. 224 still fail but for another reason. Only 20
  keep the original `vesting-locked` error.
- **Balances (15 `insufficient-coins`).** All 15 now pass: at head the account has coins or the
  lock has expired, where at the transaction's height it did not.
- **Out of gas (290).** Gas at the margin: 23 exact; 30 now pass; the rest fail differently.
  A near-limit OOG flips on a few hundred gas of state difference.
- **Storage deposit (46).** The fork fails all but one, but never with the same error
  (deposit price and storage size are at head).
- **Time and rounds.** `transaction expired` (2/2 caught) happens because the fork's block time
  is now, not the transaction's; `nothing revealed` (13) is commit/reveal round state at head.
- **Gnoswap and other realms.** The slim replay keeps governance only, so pool, position and
  game state are genesis-era. The 36 bid transactions are the clearest case: all 36 fail as
  predicted, but with `no such pool` (the realm was never replayed) instead of mainnet's
  `send at least X ugnot for the bid`, so none count as exact.
- **What the base changes.** Balances are genesis-era plus two top-ups: the 3 local test keys
  and the 58 corpus signers (1,000 GNOT each, the same convention `make_replay --slim` uses).
  That makes the accounts exist; it does not pretend the balance is the historical one.
- **Fair comparison next.** A full replay (`scripts/fork.sh --full`) or one fork per height
  epoch, and reporting the last slice of the corpus, is the honest way to read these classes.
  Keeping all 3.26M genesis balances was tried (`.cache/fork/base-allbal`) and is not usable on
  this 10 GB box: the node needs >5 GB RSS, stopped answering RPC, and the replay took 5m20s
  against 80 s trimmed.

## GovDAO corpus (not a fair judge, reported for completeness)

`data/corpus/govdao.jsonl`, 69 transactions. 48 predicted, 21 `MsgRun` skipped as
`code-bearing`; 1 exact, 1 right outcome. The 47 misses are the known limit: the fork's T1 was
swapped to local keys and proposals 1–30 are already voted on and executed at head, so a
historical "success" vote simulates as `member not found` or `proposal already executed`.
That corpus is judged by `foresight preview` (`internal/preview`), which re-runs the proposal
body from a local member key.

## Reproduce

```sh
source scripts/env.sh
python3 -I scripts/corpus_signers.py -fixed-balance 1000000000000ugnot -out .cache/fork/corpus_bal.txt
scripts/fork.sh --base .cache/fork/base-backtest --genesis .cache/fork/genesis_backtest.json \
  --unit foresight-fork-backtest --extra-balances .cache/fork/corpus_bal.txt
scripts/predict-run.sh --base .cache/fork/base-backtest \
  --genesis .cache/fork/genesis_backtest.json --unit foresight-predict --restart
```

Raw output: `data/backtest/failed.preds.jsonl` (775), `data/backtest/failed.preds.jsonl.skipped.jsonl` (3),
`data/backtest/*.table.md`, `data/backtest/timings.txt`.
