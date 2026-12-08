# Foresight: Grant a realm GovDAO authority (GovDAO #31 on fork)

**Result: succeeds** (gas 20027360, simulated at height 1910654)

## Fork artifacts

- GovDAO membership is a fork artifact: the real mainnet T1 members were replaced by local test keys, so a proposal that targets a real member (withdraw, change tier, pay) can fail here with `member not found`, and member tiers, powers and YES PERCENT are fork values, not mainnet's.

**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.

## Red flags

- **HIGH** Changes GovDAO's authority list or implementation (govdao:allowed) _(sensitive-realm)_

## Fiscal note

- Pages changed: 2
- Balances changed: 1
- New packages: 0
- Realms touched (those that emitted events, else the ones the tx calls or imports): gno.land/r/gov/dao

| Address | Denom | Before | After | Change |
|---|---|---|---|---|
| preview key fs1 (voter, executes) `g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul` | ugnot | 999951810881 | 999950774281 | -36600 |

_The Change column for preview key fs1 (voter, executes) `g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul` excludes the 1000000 ugnot fee the fork charged it to replay the transaction._

### gno.land/r/gov/dao:31 (changed, +2 −34)

```diff
- ## Prop #31 - Change DAO implementation
- Author: g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul
- 
- This proposal is looking to change the actual govDAO implementation. Reason: Grant gno.land/r/gnops/valopers/proposal GovDAO authority.
- 
- This proposal contains the following metadata:
- 
- Replaces the govDAO implementation with the DAO carried by this proposal.
- 
- After execution, only `gno.land/r/gov/dao/impl/v0` and `gno.land/r/gnops/valopers/proposal` may replace the implementation, mutate the member store, or move treasury funds.
- 
- This grant is stated by the proposer: the incoming implementation is passed as a value and is not verified to belong to the realm named above.
- 
- Executor created in: `gno.land/r/gov/dao/impl/v0`
- 
- 
- 
- 
- ---
- 
- ### Stats
- - **Proposal is open for votes**
- - Tiers eligible to vote: T1, T2, T3
- - YES PERCENT: 100%
- - NO PERCENT: 0%
- - ABSTAIN PERCENT: 0%
- 
- [Detailed voting list](/r/gov/dao:31/votes)
- 
- ---
- 
- ### Actions
- [Vote YES](/r/gov/dao$help&func=MustVoteOnProposalSimple&option=YES&pid=31) | [Vote NO](/r/gov/dao$help&func=MustVoteOnProposalSimple&option=NO&pid=31) | [Vote ABSTAIN](/r/gov/dao$help&func=MustVoteOnProposalSimple&option=ABSTAIN&pid=31)
+ # Proposal #31 not available
  
- WARNING: Please double check transaction data before voting.
+ This proposal was not created by the current govDAO implementation, so it has no voting status here.
```

### govdao:allowed (changed, +1 −1)

```diff
- (slice[("gno.land/r/gov/dao/impl/v0" string)] []string)
+ (slice[("gno.land/r/gov/dao/impl/v0" string),("gno.land/r/gnops/valopers/proposal" string)] []string)
```


_Report digest: `e098f55fb319e3a51dc78f5ce04d651445d20d287abeff2180947483ce79ff48`_
