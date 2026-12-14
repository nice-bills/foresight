# Ambitious core (2026-12-09)

Still the core phase. No UI. Goal: Foresight's claim stops being "a preview on a
rough copy" and becomes "a copy that reproduces mainnet's own history, graded
by mainnet itself".

**Status (2026-12-12).** Targets 1, 2, 4 and 5 are done, and shadow mode has a
first scoreboard (not yet a live service). Target 2 landed at **97.69% same
outcome** over all 351,124 transactions, short of the 99% it aimed at, with
every miss carrying a stated cause in [mainnet-judge.md](mainnet-judge.md). The
sections below are the 2026-12-09 starting point, kept as written.

## Why the backtest is weak today
Precision 53.80%, false-alarm rate 88.5% (`docs/backtest-results.md`). That
corpus is 56.77% failures, so a constant "fail" scores 56.77% there, and at
mainnet's real 0.22% failure rate the same recall and false-alarm rate give
0.19% precision. Read every precision with those two numbers. The causes are
the fork, not the rules:
- `realm-state-not-replayed` (268 hits): the slim fork replays 1,867 of 351,124 txs.
- `deadline-passed-at-head` (184 hits): every old tx runs at today's clock.
- The 2026-11-29 full replay stopped at 33,000 of 351,298 txs (`.cache/fork/full.log`).

## Targets (unreasonable on purpose)
1. **Exact-state fork.** Finish the full 351k-tx replay. Kills the
   realm-state artifact.
2. **Mainnet as the judge.** Replay every mainnet tx in order at its own height
   and time, with real gas and failed txs run (not skipped), and compare each
   result to mainnet: outcome, gas used, events. Target: 99%+ same outcome
   across all 351k txs; every mismatch explained in a list.
3. **Shadow mode.** The watcher previews each new mainnet proposal before it
   executes, then scores the note against what mainnet did. A live scoreboard
   no one can argue with.
4. **E2E suite.** One command (`scripts/e2e.sh`) that runs the real binary on a
   real node: every fixture, every red-team attack, watch, warm pool, -tx,
   -msg-call, plus failure drills (node killed mid-run, port taken, stale warm
   slot, corrupt state, network down). Asserts flags and outcomes, not only
   "exit 0".
5. **Red-team corpus.** 10+ disguised attacks (authority grants, halts, param
   delegation, treasury drains split into small sends, impl swaps, upgrades
   hidden in imports). Every one must be flagged HIGH, or the miss is written down.

## Rules
- One node at a time (10 GB RAM): every node-heavy step takes `flock .cache/fork/heavy.lock`.
- No mainnet transactions. Read-only RPC only.
- Honest numbers: publish what is measured, including misses.
