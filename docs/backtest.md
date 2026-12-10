# Backtest: the outside judge

Foresight's claim is that it can say what a transaction will do before it is
signed. The outside judge is the chain itself: take real mainnet transactions,
run them through Foresight, and compare with what mainnet actually did.

Two corpora (see `docs/corpus.md`):

| corpus | what | how it is used |
|---|---|---|
| `data/corpus/failed.jsonl` | 778 transactions that failed on mainnet (hash, height, per-block index, error, gas used) | prediction target |
| `data/corpus/succeeded.jsonl` | a stratified sample of successful mainnet transactions, same message types, realms and height range | control: supplies the "mainnet passed" column of the confusion matrix |
| `data/corpus/govdao.jsonl` | 69 GovDAO transactions, with the export file/line of each body | prediction target, mostly skipped (see below) |

The scorer already exists: `foresight backtest -truth A -pred B` prints the hit
rate. This document describes the other half, `foresight predict`, which
produces B without starting a node.

## 1. What `predict` does

```
corpus line ──► signed std.Tx JSON ──► gnokey broadcast -dry-run ──► .app/simulate
                (tx-exports)             (signed body, no broadcast)   (fork node)
                                                                          │
preds.jsonl ◄── success / error / gas ◄───────────────────────────────────┘
```

For each transaction:

1. **Locate the signed body.** `govdao.jsonl` records the export file and line.
   `failed.jsonl` records the block height and the per-block transaction index;
   `data/heights.jsonl` is one row per export line in export order, so the k-th
   transaction of a height is the k-th line of that height in the export.
   `internal/predict` validates that every height falls inside the file name's
   block range; a stale `heights.jsonl` is a hard error, not a silent mismatch.
   Checked against all 778 corpus lines: 777 map to a body that matches the
   indexer's message list field-for-field (caller, realm, function, args,
   sender/recipient). The 778th is the one transaction the indexer cannot
   decode (`UnexpectedMessage`); its body is the `/auth.m_create_session` tx at
   the right height and index, and it is skipped for being a session.
2. **Simulate it.** The signed body is handed to `gnokey broadcast -dry-run`,
   which sends it to the node as an `.app/simulate` ABCI query. Nothing is
   broadcast and no key is needed.
3. **Write a prediction or a skip.** Predictions go to `-out` as JSONL. A
   transaction the fork cannot judge goes to `<out>.skipped.jsonl` with a reason
   and is left out of the prediction file, so the scorer counts it as missing
   rather than as a lucky hit.

### Why `broadcast -dry-run` and not `maketx -simulate only`

`gnokey maketx ... -simulate only` composes and signs a *new* transaction. It
would need our own key (changing the caller, which is what many Gno checks are
about), and it would use the key's current sequence. The transaction we want to
judge is already signed and we do not hold its key.

`.app/simulate` is the ABCI query that takes a signed transaction and runs it
against a cache of state without committing. `gnokey broadcast -dry-run` is a
thin, already-maintained wrapper around it:

- it keeps the transaction's **original `gas_wanted`**, so an out-of-gas
  transaction is metered against the same limit it really had;
- it blanks signatures for messages whose authorization does not depend on the
  signer, which the node skips verifying in simulate mode anyway (the signature
  length is preserved, so gas for tx size does not move);
- it decodes the Amino-binary `ResponseDeliverTx` for us. Calling
  `.app/simulate` directly would mean re-encoding the body and decoding that
  response in this module, which would pull the whole gno module in as a
  dependency for no gain.

The one thing the wrapper cannot do is documented under *fidelity limits*:
**code-bearing messages** (`MsgRun`, `MsgAddPackage`, `MsgEnablePackage`) make
the node verify the signature even when simulating, and a historical signature
is over the account's sequence at that height, which a fork at head no longer
has.

## 2. Running it

Prerequisites:

- a fork node is already running and answering on `-node`. **Do not start a
  second node**; simulation is a read-only query and shares the one the other
  agents use. `scripts/predict-run.sh` starts one from a chosen base, runs both
  corpora and prints the tables; it is the recommended entry point.
- a base that can answer the corpus. The default slim base only replays
  governance transactions, so balance/vesting/storage failures are judged
  against genesis-era balances and the result says nothing about mainnet. The
  **backtest base** keeps the slim replay but adds every corpus signer that has no
  genesis balance (`scripts/corpus_signers.py -corpus data/corpus/failed.jsonl
  -corpus data/corpus/succeeded.jsonl` → `gentrim -extra-balances`), which
  stops them failing in the ante handler
  with `unknown address error`. Include the control corpus in that list, or its
  fresh-key successes never reach the "mainnet passed" column. See
  `docs/backtest-results.md`. A full fork (`scripts/fork.sh --full`) is closer
  still, and is the only base where the non-governance realms exist.
- the node must allow code execution queries: `allow_code_execution = true`
  under `[rpc]` in its `config.toml`. A refusal aborts the run with an
  `unreachable` error; it is never reported as a transaction failure.
- `bin/gnokey` (v1.8.0 in this repo) and Go on `PATH` (`source scripts/env.sh`).

Build once and predict:

```sh
source scripts/env.sh
go build -o bin/foresight ./cmd/foresight

# one command: node up from a base, predict both corpora, score, node down
scripts/predict-run.sh --base .cache/fork/base-backtest \
  --genesis .cache/fork/genesis_backtest.json --restart

# the predict call the script runs (the node is started by scripts/predict-run.sh)
foresight predict \
  -corpus data/corpus/failed.jsonl \
  -out data/backtest/failed.preds.jsonl \
  -node 127.0.0.1:26657 \
  -exports data/tx-exports \
  -heights data/heights.jsonl \
  -timeout 45s
```

Flags worth knowing:

| flag | default | meaning |
|---|---|---|
| `-out` | `predictions.jsonl` | prediction file; **resumed** if it exists |
| `-skips` | `<out>.skipped.jsonl` | skip log |
| `-restart` | false | delete both files first |
| `-limit N` | 0 | predict the first N still-pending transactions |
| `-concurrency` | 1 | keep at 1: the node is shared, and one query at a time is the memory-cheap choice |
| `-timeout` | 45s | per transaction; a timeout is a skip, not a prediction |
| `-v` | false | one line per transaction |
| `-gnokey` | `bin/gnokey` | binary to use |
| `-exports` / `-heights` | `data/tx-exports`, `data/heights.jsonl` | where the signed bodies live |

The run is resumable. Re-running the same command after Ctrl-C, a crash or a
timeout continues with the transactions that have no prediction and no skip. A
partially written final line is truncated on the next open. **After rebuilding
the fork, use `-restart` or a new `-out`**: predictions from different fork
heights must not be mixed in one file.

Then score:

```sh
foresight backtest \
  -truth data/corpus/failed.jsonl \
  -truth data/corpus/succeeded.jsonl \
  -pred data/backtest/failed.preds.jsonl \
  -pred data/backtest/succeeded.preds.jsonl \
  -skipped data/backtest/failed.preds.jsonl.skipped.jsonl
```

`-truth` and `-pred` are repeatable, so the failed and success-control corpora
are scored in one confusion matrix. Scoring a failures-only truth is what the
first version did: it makes "will fail" precision 100% by construction, because
there is no row of transactions that passed. The output is the matrix, the
artifact table, the per-class table and a **Not predicted** table grouped by
skip reason and by what mainnet actually said.

## 3. Prediction format

One JSON object per line; the first five fields are exactly what
`internal/backtest` reads, the rest is provenance:

```json
{"hash":"3uhfVa/+1oJQ7M7nOTmZLP6TAl87USpRGgNgBkLXi8w=","height":26202,"success":false,
 "error":"access restricted: not moderator","gas_used":9155426,"gas_wanted":50000000,
 "class":"panic:access restricted: not moderator","fork_height":1910907,"tx_index":0}
```

`hash` is the base64 sha256 the corpus and the indexer use, so no conversion is
needed between truth and prediction.

## 4. Skip reasons

A skip is not a result. It means the fork could not judge this transaction, and
the honest report shows it as missing.

| reason | why |
|---|---|
| `code-bearing` | `MsgRun` / `MsgAddPackage` / `MsgEnablePackage`: the node verifies the signature in simulate mode, and the historical sequence is gone. Covers the 21 GovDAO proposal bodies and 1 failed transaction. |
| `session` | `auth.m_create_session`: the fork already replayed the session creation, so re-running it fails with `session key already exists` regardless of what the original transaction did. |
| `signature` | the simulation itself was rejected on signature verification (detected from the log, not guessed). |
| `pre-execution` | the simulation used zero gas: the node rejected the transaction in the ante handler, before the message ran. Usually an account, balance or sequence that has moved since the transaction's height. Every transaction in `failed.jsonl` used gas on mainnet, so a zero-gas simulation is never a real prediction. |
| `tx-not-found` | the body is not in the export (or the export and `heights.jsonl` disagree). |
| `bad-body` | gnokey could not decode the export body (an unknown message type). |
| `timeout` | the per-transaction deadline expired. |

Two failures are **not** skips: a node that stops answering (`unreachable`) or
a gnokey that returns no verdict for any other reason (`no-result`) aborts the
run and writes nothing. That keeps the hash pending, so re-running after the
node is back retries it instead of silently recording "not judged".

## 5. Fork fidelity limits

These are properties of the design, not bugs in a particular run.

### 5.1 Simulation is always at the fork's head

`BaseApp.Simulate` takes the last committed block header and loads that version
of the store; the `height` field of the ABCI query is echoed back but not used
(`tm2/pkg/sdk/helpers.go`, `baseapp.go:handleQueryApp`). So **a transaction from
height 58,236 is judged against the state at 1,910,907**, not against the state
it saw. Consequences:

- **vesting-locked**: a vesting lock that was active at the transaction's height
  has often expired at head, so the transaction now passes. This is the largest
  failed class (345 of 778 in the 2026-12-07 run).
- **insufficient-coins / insufficient-balance**: balances at head are not the
  balances at the transaction's height.
- **storage-deposit**: the deposit depends on the current storage size and the
  payer's balance.
- **gnoswap pools**: liquidity, positions and prices at head.
- **nothing revealed**: commit/reveal round state at head.
- **time-dependent realms**: the fork's block time is *now*, not the
  transaction's timestamp. Gnoswap's `transaction expired` failures are purely
  this: the deadline in the transaction is in the past relative to head.
- **gas at the margin**: out-of-gas failures were typically a fraction of a
  percent over the limit. Small state differences move the measured gas by a
  few hundred to a few thousand and flip the outcome. A near-miss OOG is
  inherently unstable.

A fork rebuilt to the end of the export (the last row of `data/heights.jsonl`,
1916411 when this was written; the corpus's newest failed transaction is at
1908255) is much closer than a slim or older fork, but it is still after every
transaction in it. The backtest base's node also keeps making blocks while it
runs (one per second, no peers), so a 49 s run judges later transactions ~50
blocks further from the corpus height; the head at the start of the run is what
every prediction records as `fork_height`.

### 5.2 The slim fork is not a fair judge for this corpus

The default `scripts/fork.sh` builds a slim fork: it keeps deploys, enables,
`MsgRun`s and calls into `r/gov`, `r/sys` and `r/gnops`, and drops bank sends
and calls into other realms. Balances are genesis-era. Running the failed
corpus against it measures the replay filter, not Foresight. Use the backtest
base (slim + corpus signers) to get every transaction judged, or `--full` for
real balances and realms.

### 5.3 Trimmed accounts

`gentrim` keeps balances only for addresses that appear in transactions plus
the local test keys. An address that mainnet had (a fresh key, a bot, a faucet
payout) can be absent at head; a simulation then stops in the ante handler with
`unknown address error`. That is reported as `pre-execution`, not scored.

Measured twice: on the full fork at height 1910655, **36 of the first 105** failed
transactions stopped with `unknown address error` for their signer. Fixing that:
`scripts/corpus_signers.py` collects the corpus callers that have no genesis
balance (58 addresses for `failed.jsonl`) and `gentrim -extra-balances` funds
them, so the accounts exist. On the backtest base, all 105 are predicted and
only 1 of 778 skips is `pre-execution` (a vesting account whose genesis balance
is below its fee).

`gentrim -keep-all-balances` copies all 3.26M genesis balances instead of
trimming. It builds, but it is not usable on a 10 GB box: the node's RSS reached
5.3 GB, RPC stopped answering under memory pressure, and the replay took 5m20s
against 60 s trimmed. The genesis of that attempt is kept at `.cache/fork/genesis_allbal.json`
(the base was discarded); rebuilding needs `scripts/fork.sh --keep-balances
--base .cache/fork/base-allbal --genesis .cache/fork/genesis_allbal.json`.

### 5.4 Code-bearing messages and the GovDAO corpus

The node verifies signatures for `MsgRun`/`MsgAddPackage`/`MsgEnablePackage`
even when simulating (`RequireSigForSimulate` in `gno.land/pkg/gnoland/app.go`).
A historical signature is over the signer's sequence at the transaction's
height, which the fork has advanced. So the 21 GovDAO proposal bodies
(`MsgRun`) are skipped as `code-bearing`. The other 48 GovDAO lines are
`MsgCall` votes/executes; they simulate, but their proposal ids and vote state
are at head, so most outcomes say more about the fork than about the
transaction. The GovDAO corpus is judged by the preview runner instead, which
re-runs the proposal body from a local GovDAO member key (`foresight preview`,
`internal/preview`): that answers "would this proposal body do what its author
intended on this fork", not "did this exact signed transaction succeed".

The member store is a fork artifact too: every real T1 member was replaced by
a local test key, so a historical vote by a real member fails with
`member not found` no matter what it said on mainnet, and a proposal that
targets a real member previews as a failure. Proposal notes now state this in
a "Fork artifacts" section (review S5); do not read those failures as a
judgement about the proposal.

It can still be scored with the same command, without a conversion step:
`backtest.Result` reads the nested `result{success,error}` and `tx_hash` of
`govdao.jsonl`. On the backtest base that gives 48/69 predicted (21
`code-bearing` skips); the one exact match is `member not found`, which the T1
swap guarantees, so after artifact exclusion it is 0/48 exact and 47 false
alarms (29 of them artifacts). Proposals 1–30 are also already voted on at
head. See `docs/backtest-results.md`.

## 6. Measuring honestly

The headline "X of N" is meaningless without its denominator. The backtest
prints four things, and the report should publish all four:

1. **The will-fail confusion matrix** — true/false positives and negatives, with
   precision (of the transactions we said would fail, how many did), recall (of
   the failures, how many we caught) and the false-alarm rate over successful
   transactions. A failed corpus alone cannot produce this: "always say fail"
   scores 100%. The control corpus (`data/corpus/succeeded.jsonl`, built by
   `scripts/success_control.py`) supplies the "mainnet passed" column.
2. **Fork artifacts, separately** — a prediction whose failure is produced by
   the fork rather than by the transaction. These sit in the matrix but are
   removed from the skill numbers, because a fork that has no pools will always
   say `no such pool`.
3. **Exact hit rate** — outcome and error class match. Per-class rows show
   `Right`, `Artifact` and `Total`, and that is where the fidelity story lives.
4. **Not predicted** — the skip table, by reason and by mainnet's class. These
   transactions are excluded from both rates. Counting them as "would have
   caught it" would inflate the score, so they never enter `preds.jsonl`.

### 6.1 The artifact list is narrow and written down

`backtest.Artifact` classifies an error against this list. The list names
failure modes the fork creates by construction, is written down before scoring
a run, and is deliberately narrow: a class cannot be excused after the fact,
and anything not on it is a judgement.

| kind | matched errors | why it is not skill |
|---|---|---|
| `deadline-passed-at-head` | `transaction expired`, `deadline` | the fork's block time is the run time, so a future deadline at the transaction's height is past at head |
| `realm-state-not-replayed` | `no such`, `does not exist`, `call Init first`, `expected poolPath`, `requested data not found`, `unknown import path`, `unknown package`, `unknown realm` | the slim replay keeps governance and drops other realm calls, so pools, positions, pad and game state are genesis-era or absent |
| `govdao-member-swap` | `member not found` | every real T1 member was withdrawn and replaced with the local test keys, so an old vote by a real member fails by construction (docs/review-opus.md S5) |

Anything else is treated as a real judgement, even when it is wrong. An
artifact prediction is an **abstention** in the skill numbers: it is removed
from the numerator, and a false alarm still counts in the denominator, so
excluding artifacts can only lower precision.

### 6.2 Reading a run

- Publish the **fork height** (every prediction records it) and the corpus
  height range. The gap is the main uncertainty.
- Publish the artifact count next to the matrix. A "right outcome" number that
  is mostly artifacts is not a result.
- The scorer prints a warning when no successful transaction was judged;
  precision and the false-alarm rate are then describing the failed corpus
  only, not a "will fail" claim.
- Judge a class only if it is not in the artifact list above. The list names
  construction modes; it is not extended after seeing a score.
- For a fair comparison, rebuild the fork with `scripts/fork.sh --full` and
  report the result for the **last** slice of the corpus (transactions close to
  the fork height), or one fork per height epoch if that is affordable. The
  first transactions (height ~26k) are judged across 1.88M blocks of drift and
  will mostly fail for the reasons above.

### A measured smoke run (not a headline)

On 2026-12-07, against the full fork at height 1,910,907, the first 12 failed
transactions were predicted end-to-end:

```
predicted 12/12, skipped 0, 1.1s
backtest: exactly right 3/12 (25%), right outcome 7/12 (58%)
mainnet classes: vesting-locked 5, out-of-gas 4, access restricted 2, internal error 1
```

The two access-restricted transactions and the internal-error one matched
exactly. All five vesting-locked and all four out-of-gas transactions were from
heights 58k–87k, 1.82M blocks before the fork, and the report above is exactly
what the limits predict: locks expired (now pass), and near-limit gas flipped.
The 7 "right outcome" calls were not separated into real hits and artifacts;
the run predates the artifact classifier, so it is an illustration, not a score.

### The full-corpus run

On 2026-12-07 the whole 778-transaction corpus was predicted on the backtest
base (775 predicted, 3 skipped, 49 s). Re-scored with the artifact classifier,
the defensible numbers are **exactly right 49/775 (6.3%)**, and 453 of the 608
"right outcome" calls are fork artifacts, leaving 155 failures the fork could
actually judge (49 exact, 31.6%). The success control was predicted on
2026-12-08: 590 of 594 predicted, precision 53.80%, false-alarm rate 88.5%
(always-say-fail on the combined corpus: 56.77%; at mainnet's real 0.22%
failure rate: 0.19%)
(313 of the 522 false alarms are artifacts). Details, the matrix and the exact
commands are in `docs/backtest-results.md`.

## 7. Known gaps

- The corpus has base64 hashes; a run against a different chain must keep that
  key or the scorer matches nothing (it reports them as missing, not as hits).
- One failed transaction is `UnexpectedMessage` to the indexer; the export
  still has its body (`/auth.m_create_session`), so it is skipped as `session`
  rather than failing to decode.
- `failed.jsonl` has one `MsgAddPackage`; it is skipped as `code-bearing`.
- A failures-only corpus cannot measure a "will fail" claim. Publish precision
  and the false-alarm rate only from a run that includes
  `data/corpus/succeeded.jsonl`; `scripts/success_control.py` builds it against
  the same strata and height range as `failed.jsonl`.
- Gas is recorded but not scored. A future scorer could compare gas used, but
  the fork's state drift moves gas by design.
