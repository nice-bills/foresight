# Foresight: Remove an inactive member

**Result: succeeds** (gas 1234, simulated at height 1910636)

**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.

## Red flags

- **HIGH** Changes GovDAO membership (gno.land/r/gov/dao/memberstore/v0:members) _(sensitive-realm)_
- **HIGH** Removes g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp from the GovDAO member store (gno.land/r/gov/dao/memberstore/v0:members) _(member-removed)_

## Fiscal note

- Pages changed: 1
- Balances changed: 0
- New packages: 0
- Realms touched (those that emitted events, else the ones the tx calls or imports): gno.land/r/gov/dao/memberstore/v0

### gno.land/r/gov/dao/memberstore/v0:members (changed, +0 −1)

```diff
  | T1 | g1manfred47kzduec920z88wfr64ylksmdcedlf5 |
  | T1 | g1d8zrfvtfh60r4gpsp0qqksught5p3nuhssdx6e |
- | ![T1 colored chip](data:image/svg+xml;base64,<data>) T1 | g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp |
```

