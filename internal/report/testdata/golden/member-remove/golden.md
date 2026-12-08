# Foresight: Remove an inactive member

**Result: succeeds** (gas 1234, simulated at height 1910636)

## Red flags

- **HIGH** Changes GovDAO membership (gno.land/r/gov/dao/memberstore/v0:members) _(sensitive-realm)_
- **HIGH** Removes g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp from the GovDAO member store (gno.land/r/gov/dao/memberstore/v0:members) _(member-removed)_

## Fiscal note

- Pages changed: 1
- Balances changed: 0
- Realms touched (events, or imports when no events): gno.land/r/gov/dao/memberstore/v0

### gno.land/r/gov/dao/memberstore/v0:members (changed, +0 −1)

```diff
  | T1 | g1manfred47kzduec920z88wfr64ylksmdcedlf5 |
  | T1 | g1d8zrfvtfh60r4gpsp0qqksught5p3nuhssdx6e |
- | ![T1 colored chip](data:image/svg+xml;base64,<data>) T1 | g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp |
```

