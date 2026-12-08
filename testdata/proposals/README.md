# Proposal fixtures

MsgRun bodies that create and pre-vote a GovDAO proposal. They are inputs to
`foresight preview -proposal <file>`, not Go tests.

| File | What executing it changes |
|---|---|
| `h486402_Set_validator_moul_to_voting_power_1.gno` | validator moul's power to 1 (the emergency brake) |
| `h720843_Set_validator_Mithrandir_to_voting_power.gno` | Mithrandir's power to 60 |
| `h1674267_valset_NewValidatorProposalRequest.gno` | adds ten validators at power 20 |
| `h_halt_height.gno` | `node:p:halt_height` to 2,000,000 and `node:p:halt_min_version` to v1.9.0; emits `set_halt` |
| `h_grant_dao_authority.gno` | appends `gno.land/r/gnops/valopers/proposal` to GovDAO's `AllowedDAOs` |

The first three have recorded notes in [docs/examples](../../docs/examples/).
The last two are the B1 regression fixtures: their only effects are state no
realm renders. A preview must show them as HIGH findings (the `chain:params`
page, the `govdao:allowed` page, and the `set_halt` event with its height and
minimum version), not as "succeeds, Pages changed: 0".

No note for the last two is recorded in `docs/examples/`: this pass did not
start a node (the fix was verified with the fake chain in
`internal/preview` and the report tests). Run them on a free fork with:

```
./bin/foresight preview -proposal testdata/proposals/h_halt_height.gno \
  -title "Halt the chain at block 2,000,000"
./bin/foresight preview -proposal testdata/proposals/h_grant_dao_authority.gno \
  -title "Grant a realm GovDAO authority"
```
