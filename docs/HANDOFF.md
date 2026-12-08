# Handoff (2026-12-08)

Phase: **core** (Rule 5). No UI or demo work yet.

## State
- `main` at the fix-claims merge: all three review-fix branches (fix-report,
  fix-node, fix-claims) merged. `go test -race ./...` and `scripts/test-all.sh`
  pass. Nothing pushed.
- Review findings: B1, B2, B4, B5, S1–S8, S10–S12 fixed. B3 and S9 partial
  (see below). Findings list: `docs/review-opus.md`.
- Bases: `.cache/fork/base` (default, rebuilt with the funded `fsuser`
  stand-in key), `base-backtest`, `base-full` (all balances, same backtest
  result: `docs/backtest-full-balance.md`).

## Left in core
1. Live runs, one node at a time (none done since the fixes):
   - `testdata/txs/*` and `-msg-call`
   - `-warm` vs cold timing (`scripts/bench_preview.sh`)
   - `foresight watch -once` (not dry)
   - halt-height and AllowedDAOs-grant fixtures (`testdata/proposals/h_*.gno`)
   - red-team grant proposal as the target (B3 remainder)
   - one proposal that changes state on this base (moul → power 1)
2. Backtest rerun with the success-control corpus (commands in
   `docs/backtest-results.md`); fill in precision and false-alarm rate.
3. S9 remainder: watcher first-run state seeding.
4. One confirming Opus review round (Rule 8).

## Then
Report done / left / needs you, and ask the user for UI ideas (Rule 5).

## Gotchas
- Never `pkill -f` a pattern that appears in your own command; kill by PID
  (`pgrep -x fsnode`).
- Helper worktrees may be empty: helpers clone foresight inside them; merge by
  `git fetch <worktree>/foresight <branch>:refs/heads/<branch>`.
- `fork.sh` without `--refresh` does nothing when the base exists.
