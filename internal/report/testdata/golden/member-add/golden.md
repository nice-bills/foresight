# Foresight: Fix GovDAO docs link

**Result: succeeds** (gas 20078337, simulated at height 1910636)

**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.

## Red flags

- **HIGH** Changes GovDAO membership (gno.land/r/gov/dao/memberstore/v0:) _(sensitive-realm)_
- **HIGH** Adds g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp to the GovDAO member store (gno.land/r/gov/dao/memberstore/v0:members) _(new-member)_

## Fiscal note

- Pages changed: 2
- Balances changed: 0
- New packages: 0
- Realms touched (those that emitted events, else the ones the tx calls or imports): gno.land/r/gov/dao/memberstore/v0

### gno.land/r/gov/dao/memberstore/v0: (changed, +1 −1)

```diff
  ## Tiers
  
- - Tier T1: 9 power
+ - Tier T1: 12 power
```

### gno.land/r/gov/dao/memberstore/v0:members (changed, +2 −1)

```diff
  ## Tier T1
  
- - ![T1 colored chip](data:image/svg+xml;base64,<data>) Tier T1 contains 3 members with power: 9
+ - ![T1 colored chip](data:image/svg+xml;base64,<data>) Tier T1 contains 4 members with power: 12
  
  | Tier | Address |
@@
  | T1 | g1manfred47kzduec920z88wfr64ylksmdcedlf5 |
  | T1 | g1d8zrfvtfh60r4gpsp0qqksught5p3nuhssdx6e |
+ | ![T1 colored chip](data:image/svg+xml;base64,<data>) T1 | g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp |
```

