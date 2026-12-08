# Run 4: a proposal that changes state on this base (moul -> power 1)

```
./bin/foresight preview -proposal testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno \
  -title "Set validator moul to voting power 1"
```

2026-12-08, local fork `.cache/fork/base`, one cold node. **Pass**: succeeds,
21.8s wall (node up 13.9s), 3 pages changed, and the validator set really moved:

```
 HIGH  Changes the consensus validator set (chain:validators)
 HIGH  Changes the validator set (gno.land/r/sys/validators/v0:)
-g1g0yrmdhney8pcaf9rfut4604equz604pszdsyt power 60
+g1g0yrmdhney8pcaf9rfut4604equz604pszdsyt power 1
```

Nothing else moved (balances changed: 0). This is the demo proposal from
`docs/examples/README.md`; it still behaves as recorded there.
