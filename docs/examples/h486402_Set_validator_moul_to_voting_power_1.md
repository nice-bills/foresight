# Foresight: Set validator moul to voting power 1 (GovDAO #31 on fork)

**Result: succeeds** (gas 28571120, simulated at height 1910642)

## Red flags

- **HIGH** Changes the consensus validator set (chain:validators) _(sensitive-realm)_
- **HIGH** Changes the validator set (gno.land/r/sys/validators/v0:) _(sensitive-realm)_

## Fiscal note

- Pages changed: 3
- Balances changed: 0
- Realms touched (events, or imports when no events): gno.land/r/sys/validators/v0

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


_Report digest: `57dc2b98288a069423935f3f4e93c5147b55c6276c07f9dcbdb67bf3bfa4dccc`_
