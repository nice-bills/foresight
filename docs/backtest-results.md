# Backtest results: real mainnet transactions

**Status: superseded pending a rerun with the success control.** The numbers
below come from the 2026-12-07 run, which scored the failed corpus alone. That
run could not measure a "will fail" claim and mixed skill with fork artifacts.
This document keeps what survives, marks what is withdrawn, and gives the exact
rerun. No node was started to write it; the archived predictions were re-scored
with the current scorer.

The chain is the judge: 778 real transactions that failed on mainnet were
replay-simulated on a local fork through `foresight predict`, then scored
against what mainnet actually said. Nothing was broadcast anywhere; the
simulation is a read-only `.app/simulate` query. A control corpus of successful
mainnet transactions has been sampled (see below) but not predicted yet, so
precision, recall and the false-alarm rate are **pending**.

## What can be said today

| | |
|---|---|
| failed corpus | `data/corpus/failed.jsonl`, 778 txs, heights 26,202–1,908,255 |
| control corpus | `data/corpus/succeeded.jsonl`, 594 successful txs, 46 of 55 strata, heights 30,841–1,896,463 (built, not yet predicted) |
| fork | `.cache/fork/base-backtest`, slim replay through 1,910,636, GovDAO T1 swapped to local keys |
| fork height when predicting | 1,910,654 (the node keeps producing blocks during the run) |
| predicted | 775 / 778 (99.6%) |
| **exactly right** (outcome and error kind) | **49 / 775 (6.3%)** |
| right about pass/fail | 608 / 775 (78.5%) |
| of those, fork artifacts (not skill) | **453** |
| fail calls with a non-artifact error | 155 |
| exactly right among those (conditional) | 49 / 155 (31.6%) |
| missed failures (said pass) | 167 |
| said "fail", was right | 608 / 608: **withdrawn, true by construction** (no successes in the corpus) |
| said "fail", was wrong | 0: **withdrawn, same reason** |
| precision / recall / false-alarm rate | **pending the control run** |
| wall time | base build: ~1 min genesis + 80 s replay; predict 49 s, govdao 2 s, node up 20 s |

The only headline number here is **49/775 (6.3%) exactly right**. The old
52/775 was inflated by three predictions whose error was a fork artifact
(two `transaction expired`, one `member not found`) that happened to match
mainnet's class. The old 608/775 "right outcome" is real as a raw count but is
mostly the fork failing for its own reasons: 453 of 608 are artifacts, leaving
155 fail calls that were not. The 49/155 conditional rate says how often those
calls also had the right error class; it is not the headline and is not
comparable to 49/775, because it is conditioned on Foresight producing a
non-artifact error in the first place.

Skips in the control corpus will be listed by reason and are never counted as
true negatives; the control run publishes its own skip table. A successful
transaction that Foresight calls a failure is a false alarm and must be
classified as real or artifact before any precision is quoted: the first
control run is also an audit of the artifact list, not just a score.

## Why the old headline was not evidence

`data/corpus/failed.jsonl` contains only failed transactions. A predictor that
says "fail" every time scores 778/778 on outcome and 100% precision. That is
how "said fail, was right 608/608" and "said fail, was wrong 0" were produced:
they are arithmetic facts about the corpus, not skill.

The artifact split re-scores the same archived predictions with the classifier
in `backtest.Artifact`: three failure modes the fork creates by construction,
not a per-transaction excuse list (documented in `docs/backtest.md` §6.1):

| Artifact | Hits | Meaning |
|---|---:|---|
| `realm-state-not-replayed` | 268 | the slim fork never replayed that realm (pools, positions, pad, games) |
| `deadline-passed-at-head` | 184 | the fork's clock is the run time, not the transaction's |
| `govdao-member-swap` | 1 | every real T1 member was withdrawn and replaced with local keys |
| **total** | **453** | |

Artifacts stay in the confusion matrix but are removed from the skill numbers
as abstentions. The archived run's truth has no successful transactions, so the
"mainnet passed" column of the matrix is zero and a failures-only precision is
vacuous; precision, recall against successes and the false-alarm rate are
pending the control run.

## Per error class (judged predictions only)

`Right` = same outcome and class among judged predictions. `Artifact` = right
outcome but a fork artifact, excluded from `Right`. `Total` = judged.
Transactions with no prediction (3) are not in these rows.

| What mainnet said | Right | Artifact | Total |
|---|---:|---:|---:|
| `vesting-locked` | 20 | 143 | 345 |
| `out-of-gas` | 23 | 195 | 290 |
| `storage-deposit` | 0 | 43 | 46 |
| `panic:send at least #ugnot for the bid, got #ugnot` | 0 | 36 | 36 |
| `insufficient-coins` | 0 | 0 | 15 |
| `panic:nothing revealed` | 0 | 13 | 13 |
| `panic:[GNOSWAP-POOL-#] zero liquidity` | 0 | 7 | 7 |
| `panic:pad: Transfer # more WUGNOT to pad then Buy` | 0 | 3 | 3 |
| `panic:already paid out` | 0 | 3 | 3 |
| `panic:[GNOSWAP-POSITION-#] slippage failed` | 0 | 2 | 2 |
| `panic:[GNOSWAP-ROUTER-#] transaction expired` | 0 | 2 | 2 |
| `panic:access restricted: not moderator` | 2 | 0 | 2 |
| `panic:internal error` | 2 | 0 | 2 |
| `panic:insufficient balance` | 1 | 0 | 1 |
| `unauthorized` | 0 | 1 | 1 |
| `panic:Insufficient balance: # available, # needed.` | 0 | 1 | 1 |
| `panic:nothing to withdraw` | 1 | 0 | 1 |
| `panic:send at least #ugnot, got #ugnot` | 0 | 1 | 1 |
| `panic:pool is closed` | 0 | 1 | 1 |
| `panic:consensus pubkey type is not allowed for validators` | 0 | 0 | 1 |
| `panic:member not found` | 0 | 1 | 1 |
| `panic:[GNOSWAP-ROUTER-#] insufficient balance for swap` | 0 | 1 | 1 |

Two corrections to the old text, both review findings:

- **`nothing revealed` does not come from commit/reveal round state on the
  fork.** The fork answers `no such pool` because the game realm was never
  replayed. All 13 are artifacts.
- **The 112,782 example (`member not found`) is withdrawn.** The T1 swap
  guarantees that error for every real member, so it is not evidence the exact
  failure was reproduced.

## Not predicted (3 of 778)

| Why | Txs | Why exactly |
|---|---:|---|
| `code-bearing` | 1 | `MsgAddPackage` at 408,521: simulate verifies signatures, and the historical sequence is gone |
| `session` | 1 | `auth.m_create_session` at 1,580,046: the fork already replayed the session creation |
| `pre-execution` | 1 | 230,697: a vesting account holds 5,241 ugnot at genesis and 72,208 at the fork height; the 181,470 ugnot fee stops it in the ante handler |

These are missing, not hits. The earlier smoke run lost 36 of the first 105
transactions to `unknown address error`; the backtest base adds the 58 corpus
signers that have no genesis balance (`scripts/corpus_signers.py` →
`gentrim -extra-balances`), and all 105 of the first slice are now predicted.
The old count of 94 right outcomes for that slice predates the artifact split,
so it is not repeated as a result.

## Examples that survive the artifact split

Real hash, height, mainnet error and the simulated error are the same class;
gas is the fork's. Both are among the 155 non-artifact fail calls.

| Height | Tx (base64 sha256, truncated) | Call | Mainnet said | Foresight said |
|---:|---|---|---|---|
| 26,202 | `3uhfVa/+1oJQ…` | `r/gnoland/blog.ModAddPost` by a non-moderator, 2 msgs in one tx | `access restricted: not moderator` | `access restricted: not moderator` (9,155,426 gas vs 9,155,584 on mainnet) |
| 50,852 | `pSBPX5ELUuGl…` | `r/…/gems5/campaign.SetApprovedConsumer` | `internal error` | `internal error` |

The first is the strongest: same caller, same two-message body, same gas to
within 158 units, and the permission error that mainnet rejected at 26,202 is
reproduced at the fork head, 1,910,654. It is an authorization check, the class
least sensitive to state drift.

## Why the fork cannot judge most of the corpus

The fork is a slim replay through 1,910,636: governance state is faithful, but
non-governance realm state is genesis-era or absent and balances are top-ups,
not history. Simulation also always runs at head (`.app/simulate` ignores the
query height). So:

- **Vesting (345 txs).** Locks active at the transaction's height have often
  expired at head; 20 keep the original class, 143 fail with an artifact, the
  rest pass or fail differently.
- **Out of gas (290).** Gas is at the margin: 23 exact, 195 answer with an
  artifact, 30 now pass, the rest fail differently. A near-limit OOG flips on a
  few hundred gas of state difference.
- **Storage deposit (46).** Deposit price and storage size are at head: 43
  artifacts, none exact.
- **Balances (15 `insufficient-coins`).** All 15 now pass: the backtest base
  funds corpus signers with 1,000 GNOT, and genesis balances are not history.
- **Gnoswap, games, pads.** The realms were never replayed, so their pool,
  position and game state do not exist. These produce the 268
  `realm-state-not-replayed` artifacts.
- **What the base changes.** Balances are genesis-era plus two top-ups: the 3
  local test keys and every corpus signer without a genesis balance (1,000 GNOT
  each, the same convention `make_replay --slim` uses). The control corpus's
  signers must be in that list too, or successful txs from fresh keys would be
  skipped as `pre-execution` and never reach the "mainnet passed" column. The
  top-up makes accounts exist; it does not make the balance historical, and a
  generous balance can only make a false alarm less likely, not more.
- **Fair comparison next.** A full replay (`scripts/fork.sh --full`) or one
  fork per height epoch, and reporting the last slice of the corpus, is the
  honest way to read these classes. Keeping all 3.26M genesis balances was
  tried (`.cache/fork/base-allbal`) and is not usable on this 10 GB box: the
  node needed >5 GB RSS, stopped answering RPC, and the replay took 5m20s
  against 80 s trimmed.

The authority to judge a class comes from the artifact list, not from a good
score: an error that the fork can produce by construction is an abstention.

## GovDAO corpus (not a fair judge, reported for completeness)

`data/corpus/govdao.jsonl`, 69 transactions. 48 predicted, 21 `MsgRun` skipped
as `code-bearing`. Re-scored with the artifact split: 1 right outcome but **0
exact**, 47 false alarms (29 of them artifacts). The only exact-looking match
was `member not found`, which the T1 swap guarantees, so it is an abstention,
not a hit. The fork's T1 is local keys and proposals 1–30 are already voted on
and executed at head, so a historical "success" vote also simulates as
`proposal already executed`.
That corpus is judged by `foresight preview` (`internal/preview`), which re-runs
the proposal body from a local member key; proposal notes now state the
member-store limit themselves (review S5).

## Reproduce

These are the exact commands. They were **not** run to write this document:
step 1 (the control corpus) was, steps 2–6 need a node and were not started.
`scripts/predict-run.sh` starts a node for `failed` + `govdao` only and does not
know the control corpus, so the explicit node commands below follow its shape.

```sh
source scripts/env.sh
go build -o bin/foresight ./cmd/foresight

# 1. control corpus: read-only indexer, ~5 requests/s, writes
#    data/corpus/succeeded.jsonl and .summary.md
python3 -I scripts/success_control.py --target 700 --cap 200

# 2. backtest base: slim replay + every corpus signer genesis lacks (~3 min)
python3 -I scripts/corpus_signers.py -fixed-balance 1000000000000ugnot \
  -corpus data/corpus/failed.jsonl -corpus data/corpus/succeeded.jsonl \
  -out .cache/fork/corpus_bal.txt
scripts/fork.sh --base .cache/fork/base-backtest --genesis .cache/fork/genesis_backtest.json \
  --unit foresight-fork-backtest --extra-balances .cache/fork/corpus_bal.txt

# 3. one node on a throw-away copy of the base (same command predict-run.sh uses)
rm -rf .cache/fork/predict-run
cp -a --reflink=always .cache/fork/base-backtest .cache/fork/predict-run
systemd-run --user --unit=foresight-predict --collect --setenv=GOMAXPROCS=3 \
  --setenv=GNOROOT="$GNOROOT" -p Nice=5 \
  -p StandardOutput=append:"$PWD/data/backtest/node.log" \
  -p StandardError=append:"$PWD/data/backtest/node.log" \
  "$PWD/bin/fsnode" start -data-dir "$PWD/.cache/fork/predict-run" \
  -genesis "$PWD/.cache/fork/genesis_backtest.json" \
  -skip-genesis-sig-verification -skip-failing-genesis-txs \
  -log-level warn -log-format console
until curl -s -m1 http://127.0.0.1:26657/status >/dev/null; do sleep 0.5; done

# 4. predict both corpora, resumable; -restart after any base rebuild
foresight predict -corpus data/corpus/failed.jsonl -out data/backtest/failed.preds.jsonl \
  -node 127.0.0.1:26657 -exports data/tx-exports -heights data/heights.jsonl -timeout 45s -restart
foresight predict -corpus data/corpus/succeeded.jsonl -out data/backtest/succeeded.preds.jsonl \
  -node 127.0.0.1:26657 -exports data/tx-exports -heights data/heights.jsonl -timeout 45s -restart

# 5. score both in one confusion matrix
foresight backtest \
  -truth data/corpus/failed.jsonl -truth data/corpus/succeeded.jsonl \
  -pred data/backtest/failed.preds.jsonl -pred data/backtest/succeeded.preds.jsonl \
  -skipped data/backtest/failed.preds.jsonl.skipped.jsonl

# 6. node down
systemctl --user stop foresight-predict
```

Publish from the rerun: the matrix, precision, recall, false-alarm rate, the
artifact table, the per-class table and the skip table. Do not quote
`608/608` or a failures-only precision as a result.

Raw output from the archived run: `data/backtest/failed.preds.jsonl` (775),
`data/backtest/failed.preds.jsonl.skipped.jsonl` (3),
`data/backtest/*.table.md`, `data/backtest/timings.txt`. The re-score used to
write the artifact table above is the `foresight backtest` command in step 5
with only the failed corpus; it is reproducible without a node.
