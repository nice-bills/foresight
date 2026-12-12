# Foresight

See what a Gno transaction or GovDAO proposal changes before anyone signs it.

Status (2026-12-10): the core is built, unit-tested, run live on a local fork,
and graded against mainnet's own history. The one-command e2e suite passes
56/56: [docs/e2e-results.md](docs/e2e-results.md). There is no UI yet. The live
runs are in [docs/live/2026-12-08/](docs/live/2026-12-08/README.md); the judge
is [docs/mainnet-judge.md](docs/mainnet-judge.md). Runs and grades, one node at
a time:

| Ran live | Result |
|---|---|
| `preview -tx` on 3 real mainnet txs and `-msg-call` | 4/4 succeed; the stand-in key is funded with 100 GNOT |
| halt proposal | 2 HIGH flags, naming the halt height and minimum version |
| authority grant, and the red-team grant as the target | HIGH on `govdao:allowed` |
| moul proposal | validator power 60 → 1, 2 HIGH flags, 21.8 s |
| `preview -warm` (`scripts/bench_preview.sh`) | warm hit 4.17 s wall; cold 21.8-22.2 s (node up 13.9-14.2 s) |
| `watch -once` (not dry), 5 latest proposals | 5/5 previewed, 0 failed, 2m19 s |
| backtest on `base-exact`, 594-tx success control | precision 61.18%; **always-fail baseline 56.00%; 0.27% at mainnet's 0.22% failure rate**; false alarms 60.4%; exactly right 24.4% (old slim base: 53.80%, 56.77%, 0.19%) |
| mainnet judge: 351,124-tx replay at each tx's height | 95.14% same outcome; **VM calls 87.02%**, bank sends 99.82%; 0.00% exact gas, 92.88% within 1% |
| shadow scoreboard, 20 executed proposals | 12/20 outcomes confirmed (a constant "it executes" note also scores 20/20); no page, balance or flag claim confirmed |
| `scripts/e2e.sh` (real binary, real fork) | 56/56 assertions: fixtures, 14 red-team attacks, tx/call, warm, watch, predict, 5 drills |

The reviews that produced those fixes are [docs/review-opus-2.md](docs/review-opus-2.md)
and [docs/review-opus-3.md](docs/review-opus-3.md); [docs/review-opus.md](docs/review-opus.md)
is the first round and is superseded by both.

What exists:

- **Preview** — `foresight preview -proposal <body.gno>`, `-tx <file>`,
  `-msg-call realm,func,args...`. Resets a copy of the mainnet fork, runs the
  transaction or proposal, and prints a markdown + JSON note: outcome and exact
  error, GNOT moved, page diffs, permission/member/validator changes and red
  flags. Built from effects, not from the proposal text.
- **Predict and backtest** — `foresight predict` replays real signed mainnet
  transactions through `.app/simulate`; `foresight backtest` scores them as a
  will-fail confusion matrix, with fork artifacts separated from skill. See
  [docs/backtest.md](docs/backtest.md) and the honest numbers in
  [docs/backtest-results.md](docs/backtest-results.md).
- **Publish** — `foresight publish -note note.json -proposal N -network
  gnoland-1` posts a preview note to the on-chain notes realm, building the
  `Publish` MsgCall with `report.PostMsgCall`, checking the report digest, and
  passing every argument as its own `-args`. It defaults to Onyx testnet, can
  simulate without broadcasting, and reads the password from stdin. See
  [docs/onchain.md](docs/onchain.md) and the live notes in
  [docs/deployments.md](docs/deployments.md).
- **Watch** — `foresight watch` polls mainnet for new GovDAO proposals,
  extracts the creating transaction's body and previews it. Each report shows
  the fork height it ran at against mainnet's head. See
  [docs/watcher.md](docs/watcher.md).
- **Shadow** — `foresight shadow retro` and `watch -shadow <jsonl>` score each
  note's claims against mainnet's own execute transaction and historical native
  state (parameters, validators, balances), one confirmed/wrong/unverifiable
  verdict per claim, with the changes the note missed. See
  [docs/shadow.md](docs/shadow.md).
- **Warm pool** — `foresight preview -warm` skips the cold node start: a warm
  hit was measured at 4.17 s wall against 21.8-22.2 s cold
  ([docs/fast-preview.md](docs/fast-preview.md)).
- **E2E** — `scripts/e2e.sh` builds the binary and runs it on a real local
  fork: every proposal fixture, every scored red-team attack, `-tx`,
  `-msg-call`, the warm pool, the watcher, predict, and the failure drills. It
  asserts note content and writes the pass/fail table to
  [docs/e2e-results.md](docs/e2e-results.md).
- **Red-team corpus** — `testdata/redteam/` holds 14 disguised attacks
  (authority grants, a DAO swap, halts, parameter delegation, a split treasury
  drain, a member add and removal). Each has a `.severity` file naming HIGH and
  the evidence the note must show; [testdata/redteam/README.md](testdata/redteam/README.md)
  lists them all.

Known limits worth reading before trusting a note: there are two bases. The
preview/backtest base is a slim replay (non-governance realms and balances are
not historical). `base-exact` is the full 351,124-tx replay (95.14% same outcome,
87.02% on VM calls), and its state still drifts after the first divergent tx.
GovDAO T1 is replaced by local test keys on both — every proposal note states
that caveat, including a note for a proposal that cannot be created on the fork.
The backtest corpus is about 250× richer in failures than mainnet, so read every
precision next to its always-fail baseline and its at-mainnet-rate number.

More:

- [docs/idea.md](docs/idea.md) — the idea and evidence
- [docs/plan.md](docs/plan.md) — the plan
- [docs/CORE.md](docs/CORE.md) — core spec and progress log
- [docs/corpus.md](docs/corpus.md) — the mainnet corpora and how they are built
- [docs/examples/](docs/examples/) — recorded notes for three real GovDAO proposals
