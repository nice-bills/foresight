# Foresight: New T1 Member Proposal (GovDAO #17)

- Proposal: https://gno.land/r/gov/dao:17
- Status: ACCEPTED
- Created: tx `KZMDq4u1PChQ/aErYfH2upO3IN3CbYPbFp8btr7pMJ8=`, block 1620009, index 0, by `g1manfred47kzduec920z88wfr64ylksmdcedlf5`
- Replayed body: `bodies/17.gno` (`alexis-t1.gno`)
- Detected: 2026-12-08T18:54:08Z
- Fork base: 1910655 (mainnet head 2138691: 228036 blocks behind)

> **Stale base.** The fork is 228036 blocks behind mainnet (warning above 1000). Anything that changed on mainnet in those blocks is not in this preview.

# Foresight: New T1 Member Proposal (GovDAO #31 on fork)

**Result: succeeds** (gas 20304050, simulated at height 1910655)

## Fork artifacts

- GovDAO membership is a fork artifact: the real mainnet T1 members were replaced by local test keys, so a proposal that targets a real member (withdraw, change tier, pay) can fail here with `member not found`, and member tiers, powers and YES PERCENT are fork values, not mainnet's.

**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.

## Red flags

- **HIGH** Changes GovDAO membership (gno.land/r/gov/dao/memberstore/v0:) _(sensitive-realm)_
- **HIGH** Adds g1mpkp5lm8lwpm0pym4388836d009zfe4maxlqsq to the GovDAO member store (gno.land/r/gov/dao/memberstore/v0:members) _(new-member)_

## Fiscal note

- Pages changed: 3
- Balances changed: 1
- New packages: 0
- Realms touched (those that emitted events, else the ones the tx calls or imports): gno.land/r/gov/dao/memberstore/v0

| Address | Denom | Before | After | Change |
|---|---|---|---|---|
| preview key fs1 (voter, executes) `g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul` | ugnot | 999951808181 | 999950691081 | -117100 |

_The Change column for preview key fs1 (voter, executes) `g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul` excludes the 1000000 ugnot fee the fork charged it to replay the transaction._

### gno.land/r/gov/dao/memberstore/v0: (changed, +1 −1)

```diff
  # Memberstore Govdao v0
  [\> Go to Members list \<](/r/gov/dao/memberstore/v0:members)
- - ![T1 colored chip](data:image/svg+xml;base64,<data>) Tier T1 contains 3 members with power: 9
+ - ![T1 colored chip](data:image/svg+xml;base64,<data>) Tier T1 contains 4 members with power: 12
  - ![T2 colored chip](data:image/svg+xml;base64,<data>) Tier T2 contains 0 members with power: 0
  - ![T3 colored chip](data:image/svg+xml;base64,<data>) Tier T3 contains 0 members with power: 0
```

### gno.land/r/gov/dao/memberstore/v0:members (changed, +1 −0)

```diff
  | ![T1 colored chip](data:image/svg+xml;base64,<data>) T1 | g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul |
  | ![T1 colored chip](data:image/svg+xml;base64,<data>) T1 | g1fn4f506kyt2p6rly6ltdglly5py57xdcyl66wa |
+ | ![T1 colored chip](data:image/svg+xml;base64,<data>) T1 | g1mpkp5lm8lwpm0pym4388836d009zfe4maxlqsq |
  
```

### gno.land/r/gov/dao:31 (changed, +2 −2)

```diff
  
  ### Stats
- - **Proposal is open for votes**
+ - **PROPOSAL HAS BEEN ACCEPTED**
  - Tiers eligible to vote: T1
- - YES PERCENT: 100%
+ - YES PERCENT: 75%
  - NO PERCENT: 0%
  - ABSTAIN PERCENT: 0%
```


_Report digest: `238a4a01b7571063c259722bbbfb355f6f39c9595d337a17ed14a0b5329c2eea`_
