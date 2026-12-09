# Handoff (2026-12-09)

Phase: **core** (Rule 5). No UI or demo work yet.

## State
- `t3/e2e` (off `main` `76d7ed2`) adds the scored red-team corpus and the
  one-command e2e suite. `scripts/e2e.sh` ran on the real binary and the real
  local fork: **56/56 passed**, no red-team misses; the table is
  `docs/e2e-results.md`. `go vet`, `go test -race -p 2 ./...` and
  `scripts/test-all.sh` pass. Nothing pushed.
- Bases: `.cache/fork/base` (default, read-only in this branch),
  `base-backtest`, `base-backtest-live`, and the other agent's `exact`/`full`
  builds are untouched. The e2e funds the GovDAO treasury on a private copy of
  the base under `.cache/e2e/<stamp>/treasury-root`, never on the shared base.
- Two agents share `.cache/fork/heavy.lock`; the e2e builds first, then blocks
  on it. At the end it stops its units, kills only fsnode PIDs whose data dir
  is under this checkout, and checks that no unit or lock is left.

## Left in core
1. The user decides when to merge or push `t3/e2e`. Nothing is pushed.
2. Rule 8: no further review round; the e2e is the acceptance evidence.

## Then
Report done / left / needs you, and ask the user for UI ideas (Rule 5).

## Gotchas
- Never `pkill -f` a pattern that appears in your own command; kill by PID
  (`pgrep -x fsnode`) or `systemctl --user stop <unit>`.
- `scripts/e2e.sh` takes the whole heavy lock for ~15 minutes. Run it when the
  other replay is not queued ahead of you, or let it wait; it builds first.
- The e2e's `--only` groups are `preflight fixtures redteam txs warm watch
  predict drills cleanup`.
- `fork.sh` without `--refresh` does nothing when the base exists.
- Helper worktrees may be empty: helpers clone foresight inside them; merge by
  `git fetch <worktree>/foresight <branch>:refs/heads/<branch>`.

