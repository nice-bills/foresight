# Example notes

Three GovDAO proposals from `testdata/proposals/`, each previewed on a fresh
copy of the fork with `./bin/foresight preview -proposal ... -title ...`.
Each file here is the note exactly as the tool printed it, on 2026-12-07.

Node up is the dominant cost: reset is a reflink copy (0.1s), then the node
takes ~21–24s to replay into blocks. Times are cumulative marks inside the run;
wall time is the whole command.

| Proposal | Wall | reset | node up | create+vote | execute+snapshots | Note |
|---|---|---|---|---|---|---|
| h1674267 — Add 10 validators to the valset | 30.6s | 0.0s | 23.5s | 26.5s | 30.4s | [h1674267_valset_NewValidatorProposalRequest.md](h1674267_valset_NewValidatorProposalRequest.md) |
| h486402 — Set validator moul to voting power 1 | 30.1s | 0.0s | 23.2s | 26.2s | 30.0s | [h486402_Set_validator_moul_to_voting_power_1.md](h486402_Set_validator_moul_to_voting_power_1.md) |
| h720843 — Set validator Mithrandir to voting power 60 | 28.5s | 0.0s | 21.4s | 24.4s | 28.3s | [h720843_Set_validator_Mithrandir_to_voting_power.md](h720843_Set_validator_Mithrandir_to_voting_power.md) |

## What the notes show

- **moul → power 1** (the proposal live on mainnet now) is the clean,
  load-bearing one: two HIGH flags, the consensus validator set and the
  `r/sys/validators/v0` page both show power 60 → 1, and nothing else moved.
  Balanced delta 0 because the preview's own voting keys are filtered out.
- **Mithrandir → power 60** is a no-op on this fork: Mithrandir already sits at
  60 (proposal 14 executed on mainnet), so only the proposal page changes. The
  note says so instead of inventing a validator diff.
- **Add 10 validators** is also a no-op on this fork: those ten validators are
  already in the set at height 1,910,636, so replaying the proposal changes
  nothing. A backtest against the fork is not the same as a backtest against the
  chain at proposal time — the fork is state after later proposals.

No note contains a page diff caused by the "Valset at height N" line any more;
see `normalizePage` in `internal/report/normalize.go`. Notes recorded after
2026-12-08 also carry one line saying member tiers, YES percentages and
validator powers are the fork copy's values; these three were recorded before
that line existed and are left as printed.
