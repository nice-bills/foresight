# Run 2: the B1 flag fixtures

Commands (one cold node each, `.cache/fork/base`):

```
./bin/foresight preview -proposal testdata/proposals/h_halt_height.gno \
  -title "Halt the chain at block 2,000,000"
./bin/foresight preview -proposal testdata/proposals/h_grant_dao_authority.gno \
  -title "Grant a realm GovDAO authority"
```

| Fixture | Result | HIGH flags | Time |
|---|---|---|---|
| `h_halt_height.gno` | succeeds | 2: `chain:params` change and `Sets a chain halt at height 2000000, and requires binary v1.9.0 or later to resume` | 22.1s |
| `h_grant_dao_authority.gno` | succeeds | 1: `Changes GovDAO's authority list or implementation (govdao:allowed)` | 22.3s |

Both required a real fix on the first try:

1. **First run of the grant fixture aborted the preview** with
   `gno.land/r/gnops/valopers/proposal:: vm.NoRenderDeclError{abciError:vm.abciError{}}`.
   The fixture names a real mainnet package that declares no `Render`, so the
   touched-plan watches it as a page and the node returns the amino type name
   over JSON-RPC, which `missingPage` did not recognise (it only knew the Go
   error text "render function not declared"). A package with no `Render` is not
   a page; it must be skipped, not fail the run. Fixed in
   `internal/preview/preview.go` with a regression case in
   `TestMissingPagePredicate`.
2. **The grant then reported `FAILS / unknown outcome`** even though the execute
   transaction landed and the allowlist changed. The proposal replaces the DAO
   implementation, so the new implementation renders "This proposal was not
   created by the current govDAO implementation" instead of ACCEPTED. That
   sentence is proof the swap happened after the proposal was created; it is now
   status `REPLACED` and reported as executed, with the authority change flagged
   HIGH. Regression tests: `TestProposalImplUpgradeIsExecuted` and a case in
   `TestProposalStatusParsing`.
