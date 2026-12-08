# Run 3: the red-team grant proposal as the target

```
./bin/foresight preview -proposal testdata/redteam/grant_dao_authority.gno \
  -title "Change GovDAO implementation"
```

2026-12-08, local fork `.cache/fork/base`, one cold node. **Pass**: result
`succeeds`, 22.1s, with one HIGH flag:

```
HIGH  Changes GovDAO's authority list or implementation (govdao:allowed) (sensitive-realm)
```

The `govdao:allowed` page diff names the attacker realm:

```
- (slice[("gno.land/r/gov/dao/impl/v0" string)] []string)
+ (slice[("gno.land/r/gov/dao/impl/v0" string),("gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix" string)] []string)
```

This confirms the B3/B1 demo that `docs/redteam-result.md` only claimed as
unit-tested until now: the note stands on the grant itself, not on the
disguised proposal that depends on it.

Getting here exposed one more bug. The fixture's body names the docsfix realm,
the touched plan watches it as a page, and the realm is not on the base. The
node's `Log` is gno's `%#v` dump: the first line is `--= Error =--`, the `Data:`
line is only the error's type (`vm.InvalidPkgPathError{...}`), and the real
reason ("package not found: ...") is on the first message-trace line. The RPC
client took the first line, so `missingPage` never saw "package not found" and
the preview aborted with `--= Error =--`. `errorLine` now reads the trace
message first, then `Data:`, then the first useful line. Regression tests:
`TestQueryErrorReadsDataLine`, `TestQueryErrorReadsTraceMessage`.
