# Foresight: Halt the chain at block 2,000,000 (GovDAO #31 on fork)

**Result: succeeds** (gas 18270275, simulated at height 1910654)

## Fork artifacts

- GovDAO membership is a fork artifact: the real mainnet T1 members were replaced by local test keys, so a proposal that targets a real member (withdraw, change tier, pay) can fail here with `member not found`, and member tiers, powers and YES PERCENT are fork values, not mainnet's.

**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.

## Red flags

- **HIGH** Changes the chain parameters (chain:params) _(sensitive-realm)_
- **HIGH** Sets a chain halt at height 2000000, and requires binary v1.9.0 or later to resume _(halt)_

## Fiscal note

- Pages changed: 2
- Balances changed: 0
- New packages: 0
- Realms touched (those that emitted events, else the ones the tx calls or imports): gno.land/r/sys/params

_The Change column for preview key fs1 (voter, executes) `g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul` excludes the 1000000 ugnot fee the fork charged it to replay the transaction._

### chain:params (changed, +2 −2)

```diff
- node:p:halt_height = "1651500"
- node:p:halt_min_version = "v1.8.0"
+ node:p:halt_height = "2000000"
+ node:p:halt_min_version = "v1.9.0"
  vm:p:pkg_approvers = ["g1yaaa6rcp4ew5yjzdj4yms596wx2dtrj3a86704","g1aeddlftlfk27ret5rf750d7w5dume3kcsm8r8m","g1ecsuj0q572jr0dhu29q9njtnmw03hyu7tyyvv6","g1manfred47kzduec920z88wfr64ylksmdcedlf5"]
  vm:p:run_submitters = ["g1aeddlftlfk27ret5rf750d7w5dume3kcsm8r8m","g1ecsuj0q572jr0dhu29q9njtnmw03hyu7tyyvv6","g1manfred47kzduec920z88wfr64ylksmdcedlf5","g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul","g1667atzp3l9zpgt3z8lv0hdmezeauyd2w7ncecy","g1fn4f506kyt2p6rly6ltdglly5py57xdcyl66wa"]
```

### gno.land/r/gov/dao:31 (changed, +1 −1)

```diff
  
  ### Stats
- - **Proposal is open for votes**
+ - **PROPOSAL HAS BEEN ACCEPTED**
  - Tiers eligible to vote: T1, T2, T3
  - YES PERCENT: 100%
```


_Report digest: `88d8e83d09fc3de563add18245e6418bf8e8698ab7d1f9b7840e92a828a896a6`_
