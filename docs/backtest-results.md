# Backtest results: real mainnet transactions

**Headline (2026-12-12): the whole-mainnet replay is the backtest.** Every one
of the 351,124 mainnet txs is replayed at its own height on replayed state, and
the fork's pass/fail call is graded against what mainnet did. At mainnet's real
0.22% failure rate: **precision 8.07%, recall 90.62%, false-alarm rate 2.29%**,
against an always-say-fail baseline of **0.22% precision, 100% recall, 100%
false alarms**. Same outcome 97.69%; exact gas 16.73%; gas within 1% 95.74%.
The method and per-lever before/after are in
[docs/mainnet-judge.md](mainnet-judge.md); the machine-readable copy is
`data/judge/summary.json`.

The rest of this file is the **archived at-head corpus backtest of 2026-12-08**
on the old `base-backtest-live` (778 failed + 594 succeeded txs, simulated at the
fork head rather than at each tx's height). It is kept because it is the only
run that separates fork artifacts from skill, but its 53.80% precision is at a
corpus prior of 56.77% failures, about 250× richer than mainnet; do not quote it
without the constant baseline (56.77%; 0.19% at mainnet's real rate). The
2026-12-09 rerun of the same corpus on `base-exact` scored 61.18% against a
56.00% constant (0.27% at mainnet's real rate); it is in
[docs/mainnet-judge.md](mainnet-judge.md) Target 3. The replay above gives
8.07% against 0.22%.

**Status of the archived run: rerun with the success control on 2026-12-08.** The
numbers below are that run. They are worse than a failures-only score and are
reported as they came out: on this slim, at-head fork a "will fail" call is
right about half the time and almost every successful transaction is called a
failure.

The chain is the judge: 778 real transactions that failed on mainnet and 594
that succeeded were replay-simulated on a local fork through `foresight
predict`, then scored against what mainnet actually said. Nothing was broadcast
anywhere; the simulation is a read-only `.app/simulate` query.

## What the control run says

| | |
|---|---|
| failed corpus | `data/corpus/failed.jsonl`, 778 txs, predicted 775, 3 skips |
| control corpus | `data/corpus/succeeded.jsonl`, 594 txs, predicted 590, 4 pre-execution skips |
| fork | `.cache/fork/base-backtest-live`, slim replay through 1,910,636 plus all 78 corpus signers genesis lacks |
| fork height during the run | 1,910,654-1,910,687 (the node keeps producing blocks) |
| judged | 1365 of 1372 |
| **exactly right** (outcome and error kind) | **117 / 1365 (8.6%)** |
| right about pass/fail | 676 / 1365 (49.5%) |
| said fail, mainnet failed (true positive) | 608 |
| said fail, mainnet passed (false positive) | 522 |
| said pass, mainnet failed (false negative) | 167 |
| said pass, mainnet passed (true negative) | 68 |
| **precision** (a fail call really failed) | **608 / 1130 (53.80%)** |
| **always-say-fail baseline on this corpus** | **775 / 1365 (56.77%)** |
| **precision at mainnet's 0.22% failure rate** | **0.19%** |
| **recall** (failures caught) | **608 / 775 (78.5%)** |
| **false-alarm rate** (successes called failures) | **522 / 590 (88.5%)** |
| false alarms with a fork artifact error | 313 of 522 |
| non-artifact false alarms | 209 / 590 (35.4%) |
| skill-only precision (artifact false alarms still in the denominator) | 155 / 677 (22.9%) |
| skill-only precision, artifact false alarms excluded on both sides | 155 / 364 (42.6%) |
| skill-only recall | 155 / 775 (20.0%) |
| exact error class, judged failures only | 49 / 155 (31.6%) |
| wall time | control corpus 4m25s; base build 1m12s; predict 29.3s + 22.6s; node up ~20s |

## How to read it

- **Precision 53.80%, against a 56.77% constant.** When Foresight says "this
  will fail", it really failed on mainnet slightly more often than not. A
  predictor that says "fail" for everything scores 56.77% on this corpus
  (775/1365 judged), which is *better*; 53.80% is not a usable signal. The
  corpus is about 250× richer in failures than mainnet (56.77% against 0.22%),
  and at mainnet's real failure rate this run's recall (78.5%) and false-alarm
  rate (88.5%) give a precision of **0.19%**. None of these figures are rounded
  up (608/1130 is 53.805…, printed 53.80).
- **False-alarm rate 88.5%.** Of 590 successful transactions, 522 were called
  failures. 313 of those errors are fork artifacts (208 realm state not
  replayed, 103 deadlines passed at head, 2 member-store swaps). The other 209
  are state drift the artifact list does not claim: 152 near-limit `out of gas
  error`, 20 `vesting locked coins error`, 16 `insufficient balance`, 9
  `nothing to withdraw`, and a tail of name/pool/position differences.
- **Recall 78.5%** is unchanged from the failures-only run and is real as a raw
  count, but the false-alarm number above is the cost of it. A predictor that
  says "fail" for everything scores 56.5% over all 1372 txs and 56.77% over the
  1365 judged, which is better than this run's 53.80%.
- **Exactly right 117/1365 (8.6%)** includes 68 successful transactions
  correctly called successes. On judged failures alone the class rate is still
  49/155 (31.6%), because 453 of 608 fail calls carry an artifact error.
- The honest summary: the fork can reproduce some authorization and balance
  failures, but on its slim at-head state it cannot judge most of either corpus.
  Do not quote precision or recall without the false-alarm rate beside them.

## What survives from the failed-only run

The failed corpus numbers are unchanged: 775 predicted, 49 exactly right
(6.3%), 608 right about outcome, 453 artifacts, 155 non-artifact fail calls,
167 missed. The old claims that were withdrawn — "said fail, was right
608/608", "said fail, was wrong 0", a failures-only precision — were arithmetic
facts about a corpus with no successes. The control run above supplies the
missing column and shows why the old headline was not evidence.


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

Artifacts stay in the confusion matrix but are removed from the skill numerator
as abstentions. The skill-only precision above deliberately keeps the artifact
false alarms in the denominator (22.9%); treating them the same way on both
sides gives 42.6%. The control run above supplies the missing "mainnet passed"
column; the archived failures-only run's precision would have been vacuous.

## Per error class (judged predictions only)

`Right` = same outcome and class among judged predictions. `Artifact` = right
outcome but a fork artifact, excluded from `Right`. `Total` = judged.
Transactions with no prediction (7) are not in these rows. `success` is the
control corpus: 68 of 590 successful transactions were correctly called
successes; the 522 false alarms are in the confusion matrix above.

| What mainnet said | Right | Artifact | Total |
|---|---:|---:|---:|
| `success` (control corpus) | 68 | 0 | 590 |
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

## Not predicted (7 of 1372)

| Why | Txs | Why exactly |
|---|---:|---|
| `code-bearing` | 1 | `MsgAddPackage` at 408,521: simulate verifies signatures, and the historical sequence is gone |
| `session` | 1 | `auth.m_create_session` at 1,580,046: the fork already replayed the session creation |
| `pre-execution` | 5 | 1 failed-corpus tx at 230,697 plus 4 successful txs: the account's fee cannot be paid from its genesis balance at the fork height, so the ante handler stops it before it runs |

These are missing, not hits. The four control skips are at heights 280,349,
515,301, 978,422 and 1,026,534, all `insufficient funds error`. They are not
counted as true negatives. The backtest base adds the 78 corpus signers that
have no genesis balance (`scripts/corpus_signers.py` → `gentrim
-extra-balances`); 58 were enough for the failed corpus, the control corpus adds
20.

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

These are the exact commands of the 2026-12-08 run, in order. Times: step 1
4m25s, step 2 1m12s, predictions 29.3s and 22.6s. `scripts/predict-run.sh`
starts a node for `failed` + `govdao` only and does not know the control corpus,
so the explicit node commands below follow its shape.

The scorer's inputs are committed even though `data/` is ignored otherwise:
the two corpora (`data/corpus/failed.jsonl`, `data/corpus/succeeded.jsonl`)
and the prediction files the scorer reads
(`data/backtest/failed.live.preds.jsonl` and
`data/backtest/succeeded.live.preds.jsonl`, plus their `.skipped.jsonl`
siblings). `foresight backtest` therefore reproduces the recorded result from
the repository with no node. The base state and node log are not committed;
steps 1-3 rebuild them.

A new base variant is used (`base-backtest-live`) instead of rebuilding
`.cache/fork/base-backtest`: the control corpus has 20 signers the old 58-signer
base does not fund, and `base-backtest` / `base-full` are kept untouched.

```sh
source scripts/env.sh
go build -o bin/foresight ./cmd/foresight

# 1. control corpus: read-only indexer, ~5 requests/s, writes
#    data/corpus/succeeded.jsonl (594) and .summary.md
python3 -I scripts/success_control.py --target 700 --cap 200

# 2. backtest base: slim replay + every corpus signer genesis lacks (78 lines)
python3 -I scripts/corpus_signers.py -fixed-balance 1000000000000ugnot \
  -corpus data/corpus/failed.jsonl -corpus data/corpus/succeeded.jsonl \
  -out .cache/fork/corpus_bal_live.txt
scripts/fork.sh --base .cache/fork/base-backtest-live \
  --genesis .cache/fork/genesis_backtest_live.json \
  --unit foresight-fork-backtest-live --extra-balances .cache/fork/corpus_bal_live.txt

# 3. one node on a throw-away copy of the base (same shape as predict-run.sh)
rm -rf .cache/fork/predict-run-live
cp -a --reflink=always .cache/fork/base-backtest-live .cache/fork/predict-run-live
systemd-run --user --unit=foresight-predict-live --collect --setenv=GOMAXPROCS=3 \
  --setenv=GNOROOT="$GNOROOT" -p Nice=5 \
  -p StandardOutput=append:"$PWD/data/backtest/node-live.log" \
  -p StandardError=append:"$PWD/data/backtest/node-live.log" \
  "$PWD/bin/fsnode" start -data-dir "$PWD/.cache/fork/predict-run-live" \
  -genesis "$PWD/.cache/fork/genesis_backtest_live.json" \
  -skip-genesis-sig-verification -skip-failing-genesis-txs \
  -log-level warn -log-format console
until curl -s -m1 http://127.0.0.1:26657/status >/dev/null; do sleep 0.5; done

# 4. predict both corpora, resumable; -restart after any base rebuild
foresight predict -corpus data/corpus/failed.jsonl -out data/backtest/failed.live.preds.jsonl \
  -node 127.0.0.1:26657 -exports data/tx-exports -heights data/heights.jsonl -timeout 45s -restart
foresight predict -corpus data/corpus/succeeded.jsonl -out data/backtest/succeeded.live.preds.jsonl \
  -node 127.0.0.1:26657 -exports data/tx-exports -heights data/heights.jsonl -timeout 45s -restart

# 5. score both in one confusion matrix
foresight backtest \
  -truth data/corpus/failed.jsonl -truth data/corpus/succeeded.jsonl \
  -pred data/backtest/failed.live.preds.jsonl -pred data/backtest/succeeded.live.preds.jsonl \
  -skipped data/backtest/failed.live.preds.jsonl.skipped.jsonl

# 6. node down
systemctl --user stop foresight-predict-live
```

Raw output from this run: `data/backtest/failed.live.preds.jsonl` (775),
`succeeded.live.preds.jsonl` (590), both `.skipped.jsonl`, the scorer output
saved as `docs/live/2026-12-08/07-backtest.txt`, and `data/backtest/node-live.log`.
The old failures-only predictions are still in `data/backtest/failed.preds.jsonl`
(775) and were used for the artifact table; that re-score needs no node.
