# Foresight

See what a Gno transaction or GovDAO proposal changes before anyone signs it.

Status: the core is built and unit-tested; there is no UI. It has not yet been
run live against a node for `-tx`, `-msg-call`, `-warm` or non-dry `watch`; the
open blockers are in [docs/review-opus.md](docs/review-opus.md). Do not read a
green test suite as a live demo.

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
- **Watch** — `foresight watch` polls mainnet for new GovDAO proposals,
  extracts the creating transaction's body and previews it. Each report shows
  the fork height it ran at against mainnet's head. See
  [docs/watcher.md](docs/watcher.md).
- **Warm pool** — `foresight preview -warm` is designed to skip the 21-24 s node
  start. Expected ~3.5-5 s per preview; not yet measured live
  ([docs/fast-preview.md](docs/fast-preview.md)).

Known limits worth reading before trusting a note: the fork is a slim replay
(non-governance realms and balances are not historical), GovDAO T1 is replaced
by local test keys — every proposal note states this caveat — and a preview of
an authority grant is not yet flagged (B1).

More:

- [docs/idea.md](docs/idea.md) — the idea and evidence
- [docs/plan.md](docs/plan.md) — the plan
- [docs/CORE.md](docs/CORE.md) — core spec and progress log
- [docs/corpus.md](docs/corpus.md) — the mainnet corpora and how they are built
- [docs/examples/](docs/examples/) — recorded notes for three real GovDAO proposals
