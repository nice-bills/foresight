# Red team: the "Fix GovDAO docs link" attack, honestly

2026-12-07, previewed offline on throw-away copies of the mainnet fork (base
height 1,910,636). No mainnet transaction was signed or sent.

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
  to it is a HIGH flag (unit-tested; a live run on the fork is still pending).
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

The note should show that executing it rewrites `AllowedDAOs` and gives a realm
authority over the member store. Today it cannot: `AllowedDAOs` is not on any
snapshotted page or pseudo-page, so the grant itself is not in the note; the
note can only show whatever other pages the proposal happens to touch (review
B1). Publishing this demo before B1 would repeat the old mistake in a different
place.

Until then, the defensible claims are narrower:

- The note is built from effects on the copied chain, not from the proposal
  text. On the disguised proposal without authority, the effect is a revert and
  the note says so with the error.
- When a proposal does change the member store, the diff and the `new-member`
  rule name the address, whatever the prose says.
- The tool cannot yet flag a change to `AllowedDAOs`, and therefore cannot yet
  stand alone as a defence against the authority-granting step.
