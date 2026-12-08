# Handoff (2026-12-08)

Phase: **core** (Rule 5). No UI or demo work yet.

## State
- `t3/fix-review-2` is the second-review branch off `main` (`a6ca1dc`). Every
  finding in `docs/review-opus-2.md` is fixed or marked won't-fix there, each
  code fix has a regression test, and that file ends with a "Fix status"
  section. `go vet`, `go test -race`, `gofmt -l` and `scripts/test-all.sh`
  pass. Nothing pushed.
- Live re-records on `.cache/fork/base`, one node at a time, none left
  running: proposal #21's failed creation now carries the fork caveats and a
  height (`docs/live/2026-12-08/fix-proposal-21.md`), and proposal #17 shows
  the fee-excluded change column with the storage residual named
  (`docs/live/2026-12-08/fix-proposal-17-fee.md`).
- `main` at `a6ca1dc`: all earlier branches (`fix-report`, `fix-node`,
  `fix-claims`, `live-runs`, `watch-seed`) merged, 0 commits ahead.
- Bases: `.cache/fork/base` (default, funds the `fsuser` stand-in key),
  `base-backtest`, `base-backtest-live` (78 corpus signers), `base-full` (all
  balances). Unchanged by this branch.

## Left in core
1. Merge or push `t3/fix-review-2` — the user decides when; nothing is pushed.
2. Nothing else known. The second review's two blockers and every should-fix
   and nit are closed; Rule 8 says no third review round.

## Then
Report done / left / needs you, and ask the user for UI ideas (Rule 5).

## Gotchas
- Never `pkill -f` a pattern that appears in your own command; kill by PID
  (`pgrep -x fsnode`) or `systemctl --user stop <unit>`.
- The cold-node claim is machine-wide and keyed by port
  (`$XDG_RUNTIME_DIR/foresight-26657.lock`, or `/tmp/foresight-<uid>-26657.lock`);
  `fork.sh`, `preview.sh`, `predict-run.sh` and the Go preview all take it, so a
  build blocks previews for its whole run.
- Helper worktrees may be empty: helpers clone foresight inside them; merge by
  `git fetch <worktree>/foresight <branch>:refs/heads/<branch>`.
- `fork.sh` without `--refresh` does nothing when the base exists.
- `data/` is gitignored except the tracked corpora and backtest predictions
  (`git add -f` was used for those); they are what makes the scorer reproducible.
