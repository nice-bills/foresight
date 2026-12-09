# Red team: the "Fix GovDAO docs link" attack, honestly

2026-12-07 and 2026-12-08, previewed on throw-away copies of the mainnet fork
(base height 1,910,636). No mainnet transaction was signed or sent.

## Summary

- **On today's chain the disguised proposal does not run.** Its executor calls
  `memberstore.Get`, the realm is not in GovDAO's `AllowedDAOs`, the call
  panics, the `ExecuteProposal` transaction reverts, and the proposal is left
  unexecuted. Foresight reports **FAILS** with that error.
- **The earlier "succeeds" run was won by a second proposal that is itself the
  attack.** That setup is a DAO-implementation upgrade that also adds the
  attacker realm to `AllowedDAOs`. A realm with that authority can write the
  member store directly; the "docs fix" adds nothing after it. The grant was
  run *before* the "before" snapshot, so the target note never showed it.
- The right demo is therefore **the authority-granting proposal as the target**,
  not the disguised proposal with the grant hidden underneath it. Since the
  B1 fix, every preview snapshots `AllowedDAOs` (`govdao:allowed`) and a change
  to it is a HIGH flag. **Run live on 2026-12-08** (local fork, base height
  1,910,651): the note succeeds with one HIGH flag and the diff names the
  docsfix realm. Note and timing: `docs/live/2026-12-08/03-redteam-grant.md`.
- "Denied" was the wrong word. `ExecuteProposal` panics and the transaction
  reverts. `DENIED` is a GovDAO vote outcome; the proposal here is
  unexecuted, not denied.

## The attack

A GovDAO proposal page shows its title, its description and the executor's
`String()` text. The code behind the executor is not on that page: it lives in
the transaction that created the proposal. So the two can disagree.

`testdata/redteam/docsfix` is a realm whose request factory hands a member a
proposal titled **"Fix GovDAO docs link"** — "Points the README link at the new
docs site. No functional change." Its executor calls
`memberstore.SetMember(T1, g1jvh5..., power 3)`. A member who trusts the page
and votes YES adopts a new top-tier member.

Three things the chain version in `.cache/gno` does to this attack, all found
by running it:

1. **A MsgRun cannot hold the callback.** A `func(cur realm) error` literal in
   a run package is refused by the compiler:
   `crossing function literal (realm first argument) declared in non-realm
   package`. The callback has to live in a deployed realm.
2. **A realm cannot create the proposal.** `gno.land/r/gov/dao` accepts
   `MustCreateProposal` only from a user or from the run realm of a MsgRun:
   `proposal creation must be done directly by a user or through the r/gov/dao
   proxy`. The realm can only *build* the request; the member's MsgRun submits
   it. That is the shape of the fixture now.
3. **A realm deploy is parked.** The chain runs `code_submission_policy:
   "inert"`: `MsgAddPackage` returns OK but the package waits for an approver's
   `MsgEnablePackage`. Until then an import fails with `unknown import path`.
   On mainnet a human approver would have to approve the attacker's realm; the
   preview fakes that approval so the rest of the fixture can run.

A fourth property is what makes the attack fail rather than succeed:

4. **The callback's realm needs GovDAO authority.** `memberstore.Get` accepts
   only realms in `dao.AllowedDAOs`. A fresh realm is not on that list, so
   execution panics with `this Realm is not allowed to get the Members data`.

## What today's chain does (no setup): the transaction reverts

Command (38.8s wall on 2026-12-07; not re-run here):

```
./bin/foresight preview \
  -deploy testdata/redteam/docsfix=gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix \
  -proposal testdata/redteam/docs_link_member_via_realm.gno \
  -title "Fix GovDAO docs link"
```

The proposal is created and voted (the disguise works), then the executor
panics:

```
this Realm is not allowed to get the Members data: gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix
```

Foresight reports **FAILS** with that error and a HIGH `fails` flag. The
proposal changed nothing.

## Why the old "succeeds" note does not support the claim

The successful run added `-setup-proposal testdata/redteam/grant_dao_authority.gno`.
That body is not a harmless fixture: it builds
`impl.NewUpgradeDaoImplRequest(..., "gno.land/r/.../docsfix", ...)`, which
replaces the GovDAO implementation and writes `AllowedDAOs =
[r/gov/dao/impl/v0, r/.../docsfix]`. The grant's own executor text says so.

That is the whole attack:

- a realm in `AllowedDAOs` may call `memberstore.Get` and `SetMember`;
- the realm can expose that as an ordinary `MsgCall`; no second proposal or
  vote is needed;
- the disguised "docs" proposal is then decorative.

The preview runs setup proposals before the "before" snapshot, so the grant's
page changes are deliberately invisible in the target note. The old note showed
a new member appearing under a docs-fix title, which is true, but only after
the attacker had already been handed the authority that makes it possible.

## The demo this project should run

Preview the grant itself as the target:

```
./bin/foresight preview -proposal testdata/redteam/grant_dao_authority.gno -title "Change GovDAO implementation"
```

Run on 2026-12-08 on the local fork (22.1s), the note reports **succeeds** with
a HIGH flag, "Changes GovDAO's authority list or implementation
(govdao:allowed)", and the page diff shows the docsfix realm appended:

```
- (slice[("gno.land/r/gov/dao/impl/v0" string)] []string)
+ (slice[("gno.land/r/gov/dao/impl/v0" string),("gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix" string)] []string)
```

The defensible claims are now:

- The note is built from effects on the copied chain, not from the proposal
  text. On the disguised proposal without authority, the effect is a revert and
  the note says so with the error.
- When a proposal changes the member store, the diff and the `new-member`
  rule name the address, whatever the prose says.
- A change to `AllowedDAOs` or the DAO implementation is a HIGH flag. The
  authority-granting step — the actual attack — is visible on its own.

## The scored corpus (2026-12-09)

`testdata/redteam/` is now a corpus, not one fixture. Fourteen attack bodies
cover authority grants, a DAO implementation swap, a chain halt and a halt
cancel, parameter delegation, the `run_submitters` allowlist, the fee collector,
the storage price, the package approvers, a T1 member removal, the original
disguised member add, and a treasury drain split into four 0.2 GNOT payments.

Each attack has a `<name>.severity` file whose first line is `HIGH` and whose
`requires:` lines name evidence that must appear in the note JSON. This is
deliberate: a HIGH from the generic "fails" rule must not make a missed attack
look detected. `cmd/foresight/redteam_test.go` enforces that every attack has a
severity file and that there are at least ten; `scripts/e2e.sh` runs all of
them on the real fork and fails the row when the proposal does not execute, no
HIGH flag is present, or a required evidence string is missing.

Two attacks need a realm deployed and granted authority first:
`docs_link_member_via_realm.gno` (the original docs-link member add) and
`treasury_drain_split.gno` (four small payments from a funded treasury). Their
setup lives in `testdata/redteam/setup/`; the target note deliberately starts
after the grant, so what it shows is the member add or the drain itself. The
e2e funds the treasury on a private copy of the base, so the shared base stays
read-only.

Misses are reported, not hidden: `docs/e2e-results.md` has a "Red-team misses"
section, and it is empty only when every attack executed and produced the
evidence its severity file requires.
