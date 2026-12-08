# Foresight: Set validator moul to voting power 1 (GovDAO #31 on fork)

**Result: succeeds** (gas 28571120, simulated at height 1910654)

## Fork artifacts

- GovDAO membership is a fork artifact: the real mainnet T1 members were replaced by local test keys, so a proposal that targets a real member (withdraw, change tier, pay) can fail here with `member not found`, and member tiers, powers and YES PERCENT are fork values, not mainnet's.

**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.

## Red flags

- **HIGH** Changes the consensus validator set (chain:validators) _(sensitive-realm)_
- **HIGH** Changes the validator set (gno.land/r/sys/validators/v0:) _(sensitive-realm)_

## Fiscal note

- Pages changed: 3
- Balances changed: 0
- New packages: 0
- Realms touched (those that emitted events, else the ones the tx calls or imports): gno.land/r/sys/validators/v0

_The Change column for preview key fs1 (voter, executes) `g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul` excludes the 1000000 ugnot fee the fork charged it to replay the transaction._

### chain:validators (changed, +1 −1)

```diff
  g1d8yk4e5y30499z72h87cdm3qexqqkvezmlwtdh power 20
  g1d8zrfvtfh60r4gpsp0qqksught5p3nuhssdx6e power 20
- g1g0yrmdhney8pcaf9rfut4604equz604pszdsyt power 60
+ g1g0yrmdhney8pcaf9rfut4604equz604pszdsyt power 1
  g1h97x8geqqwhh0prepcwrqskcd35g6gy5s39eny power 60
  g1kjl5lu2uljft4nh8w6vqjggcnl63fkvuguqy0k power 20
```

### gno.land/r/gov/dao:31 (changed, +1 −1)

```diff
  
  ### Stats
- - **Proposal is open for votes**
+ - **PROPOSAL HAS BEEN ACCEPTED**
  - Tiers eligible to vote: T1, T2, T3
  - YES PERCENT: 100%
```

### gno.land/r/sys/validators/v0: (changed, +1 −1)

```diff
  - #3: g1re5g2h0mzwg8keladjvqu75l7ee8c0a6qc985v (20)
  - #4: g1d8yk4e5y30499z72h87cdm3qexqqkvezmlwtdh (20)
- - #5: g1g0yrmdhney8pcaf9rfut4604equz604pszdsyt (60)
+ - #5: g1g0yrmdhney8pcaf9rfut4604equz604pszdsyt (1)
  - #6: g1m8g9l55w0hz6c8r7wwlda78u25h5rh6yupju46 (20)
  - #7: g1x6gcfcrp4anz3hvjuemk5da0rqa99g0d8y3n83 (1000000)
```


_Report digest: `234de955caf2df1ebe6ddad39f63eb40cf2efee572aa6588835795dbeeb751ec`_
