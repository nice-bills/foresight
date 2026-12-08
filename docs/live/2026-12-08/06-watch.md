# Run 6: `foresight watch -once`, not dry

```
./bin/foresight watch -once -pages 1 -out .cache/watch-live2
```

2026-12-08 18:54-18:56. Fresh state (5 latest proposals: #17-#21), mainnet
head 2,138,691, fork height 1,910,654-1,910,655 (228,036 blocks behind, so every
report carries the stale-base warning). **Pass**: `checked 5: 5 new, 5
extracted, 5 previewed, 0 failed, 0 skipped`, 2m19s wall, one node at a time,
none left running.

> **Reproducing today.** This run predates the S3 seeding merge, so a fresh
> state treated all five as new. On the current code the same command seeds the
> closed proposals and previews the open ones; to reproduce this run exactly,
> use `foresight watch -once -pages 1 -backfill 5`.

Read first: `internal/watch` never signs or broadcasts to mainnet. It reads
`vm/qrender`, `block_results` and the tx-indexer, then hands each body to
`preview.Runner` (`RunnerPreviewer`), which runs the local fork only. The
run's own output agrees: every preview says "on fork"; no mainnet tx hash was
submitted.

| # | Title | Note |
|---|---|---|
| 17 | New T1 Member Proposal | succeeds; HIGH membership + `new-member g1mpkp5...` |
| 18 | New T1 Member Proposal | succeeds; HIGH membership + `new-member g1gzhj...` |
| 19 | set_halt | FAILS: `halt_height 1651500 must be greater than the current block height 1910655` — an earlier halt proposal (block 1,632,349) replayed at today's fork height; expected state drift, not a tool error |
| 20 | Add 10 validators | succeeds (no validator diff: already applied at the base) |
| 21 | Set the run_submitters allowlist | FAILS at creation: the body's list omits the fork's signer fs1, and the local guard refuses to propose an allowlist that names nobody who can propose. Fork artifact of the member swap; mainnet's proposer is manfred. This recording predates X1: the fixed note, with the fork caveat and a fork height, is `fix-proposal-21.md`. |

Reports saved: `watch-proposal-17.md`, `watch-proposal-21.md`; raw log
`06-watch.txt`.
