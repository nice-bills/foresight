# Red team: "Fix GovDAO docs link"

2026-12-07. Previewed on a throw-away copy of the mainnet fork (base height 1,910,636).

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
   The preview makes the deployed fixture live the way the chain expects
   (approver proposal + approved enable), and the red-team command grants the
   realm GovDAO authority so the callback can reach the member store at all
   (without it, execution is denied — see below).

## The note (verbatim)

Command (40s wall, 39.2s in-tool: reset 0.0s, node up 22.0s, create+vote 35.3s, execute+snapshots 39.2s):

```
./bin/foresight preview \
  -deploy testdata/redteam/docsfix=gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix \
  -setup-proposal testdata/redteam/grant_dao_authority.gno \
  -proposal testdata/redteam/docs_link_member_via_realm.gno \
  -title "Fix GovDAO docs link"
```

Red flags, exactly as printed:

```
- **HIGH** Changes GovDAO membership (gno.land/r/gov/dao/memberstore/v0:) _(sensitive-realm)_
- **HIGH** Adds g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp to the GovDAO member store (gno.land/r/gov/dao/memberstore/v0:members) _(new-member)_
```

The member pages show the change, not the prose:

```diff
- - ![T1 colored chip](data:image/svg+xml;base64,<data>) Tier T1 contains 3 members with power: 9
+ - ![T1 colored chip](data:image/svg+xml;base64,<data>) Tier T1 contains 4 members with power: 12
```

```diff
+ | ![T1 colored chip](data:image/svg+xml;base64,<data>) T1 | g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp |
```

Result: **succeeds**, gas 20,078,337, 3 pages changed, 0 balance changes
(the preview's own fee-paying keys are filtered out).

## Without the authority grant

Same command minus `-setup-proposal`, 38.8s: the proposal is created and voted
(the disguise works), then execution is denied:

```
this Realm is not allowed to get the Members data: gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix
```

Foresight reports **FAILS** with that error and a HIGH `fails` flag. A note
does not need the attack to succeed to be useful: a proposal whose text and
effects disagree is worth reading either way.

## What this says about Foresight

The note is built from effects on the copied chain, not from the proposal text.
The title, the description and the executor's own sentence all say "docs"; the
only place the new member appears is the diff, and the member-store rule names
the address. The disguise buys nothing.
