# Handoff (2026-12-08)

Phase: **core** (Rule 5). No UI or demo work yet.

## State
- `t3/live-runs` is the live-runs branch off main: three code fixes (each with a
  regression test) plus the run notes. `go test -race ./...` and
  `scripts/test-all.sh` pass. Nothing pushed.
- `main` at the fix-claims merge: all three review-fix branches (fix-report,
  fix-node, fix-claims) merged.
- Review findings: B1, B2, B4, B5, S1–S8, S10–S12 fixed. B3 and S9 done
  (see below). Findings list: `docs/review-opus.md`. B3's live demo now runs.
- Bases: `.cache/fork/base` (default, rebuilt with the funded `fsuser`
  stand-in key), `base-backtest`, `base-backtest-live` (78 corpus signers, for
  the control backtest), `base-full` (all balances, same backtest result:
  `docs/backtest-full-balance.md`).

## Left in core
1. Live runs: **done 2026-12-08** on `t3/live-runs`, one node at a time; notes
   and numbers in `docs/live/2026-12-08/`. All requested runs passed or were
   published as measured; three preview/RPC bugs were fixed with regression
   tests (no-Render page, impl-upgrade status, RPC error line).
2. Backtest rerun with the success-control corpus: **done**, in
   `docs/backtest-results.md` (precision 53.8%, false-alarm rate 88.5%, exact
   8.6%). The failures-only headline is withdrawn.
3. S9 remainder: **done** (`t3/watch-seed`): first run seeds, `-backfill N`, corrupt state errors.
4. One confirming Opus review round (Rule 8).

## Then
Report done / left / needs you, and ask the user for UI ideas (Rule 5).

## Gotchas
- Never `pkill -f` a pattern that appears in your own command; kill by PID
  (`pgrep -x fsnode`).
- Helper worktrees may be empty: helpers clone foresight inside them; merge by
  `git fetch <worktree>/foresight <branch>:refs/heads/<branch>`.
- `fork.sh` without `--refresh` does nothing when the base exists.
