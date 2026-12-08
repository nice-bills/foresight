# Re-record: proposal #21 after the X1 fix (2026-12-08)

`./bin/foresight preview -proposal .cache/watch-live2/bodies/21.gno -title "Set the run_submitters allowlist"`,
cold, `.cache/fork/base`, 13.6s total. Node stopped; no mainnet write.

What changed from `watch-proposal-21.md`: the note now reports the fork height
(1910651, not 0), carries the membership caveat, adds the fork-only-creation
caveat, and still flags the failure HIGH. The raw note follows.

---

# Foresight: Set the run_submitters allowlist

**Result: FAILS** at height 1910651

```
creating the proposal fails: refusing to propose a run_submitters allowlist that omits the proposer g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul: a non-empty list that names nobody who can create a proposal cannot be changed back
```

## Fork artifacts

- GovDAO membership is a fork artifact: the real mainnet T1 members were replaced by local test keys, so a proposal that targets a real member (withdraw, change tier, pay) can fail here with `member not found`, and member tiers, powers and YES PERCENT are fork values, not mainnet's.
- Creation failed on a fork-only precondition: the error names a local test key or a member the member swap replaced, so the same body can be created on mainnet. This note is not a prediction that the proposal fails.

**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.

## Red flags

- **HIGH** The transaction fails: creating the proposal fails: refusing to propose a run_submitters allowlist that omits the proposer g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul: a non-empty list that names nobody who can create a proposal cannot be changed back _(fails)_

## Fiscal note

- Pages changed: 0
- Balances changed: 0
- New packages: 0
- Realms touched (those that emitted events, else the ones the tx calls or imports): none


_Report digest: `db1a8cb89c5157e59fc1cf5cc6b62e1f0f649a025b6c3d75ed0d0a3fb3d37d69`_
