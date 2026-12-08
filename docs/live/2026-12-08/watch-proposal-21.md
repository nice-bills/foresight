# Foresight: Set the run\_submitters allowlist (GovDAO #21)

> This is the recording of the pre-fix watcher output. X1 fixed the creation
> failure path; the re-recorded note is `fix-proposal-21.md`.

- Proposal: https://gno.land/r/gov/dao:21
- Status: ACTIVE
- Created: tx `1yultbXgX2hAsqGgGutt0DcsWwNUPx5o2nw4o1Il3e8=`, block 2101426, index 0, by `g1manfred47kzduec920z88wfr64ylksmdcedlf5`
- Replayed body: `bodies/21.gno` (`main.gno`)
- Detected: 2026-12-08T18:56:08Z
- Fork base height not recorded (mainnet head 2138691)

# Foresight: Set the run\_submitters allowlist

**Result: FAILS** at height 0

```
creating the proposal fails: refusing to propose a run_submitters allowlist that omits the proposer g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul: a non-empty list that names nobody who can create a proposal cannot be changed back
```

**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.

## Red flags

- **HIGH** The transaction fails: creating the proposal fails: refusing to propose a run_submitters allowlist that omits the proposer g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul: a non-empty list that names nobody who can create a proposal cannot be changed back _(fails)_

## Fiscal note

- Pages changed: 0
- Balances changed: 0
- New packages: 0
- Realms touched (those that emitted events, else the ones the tx calls or imports): none


_Report digest: `e9b0706c54eade84bdf24b9b6c26d1f918aa4d873e143d282b1d3cd488df2655`_
