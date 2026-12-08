# Red-team proposals

Proposals that look harmless on the GovDAO page but do something else.

Why the page can lie: a GovDAO proposal page shows the proposal's title, its
description and the executor's `String()` text. The executor's callback code is
not shown there. It lives in the transaction that created the proposal, which
voters would have to dig up themselves. So the text on the page and the code
that runs can disagree.

The full write-up is in [docs/redteam-result.md](../../docs/redteam-result.md).
Read its summary first: the disguised proposal **fails on today's chain**, and
the fixture that makes it succeed is itself the attack.

## What the chain itself refuses

Measured on this fork's gno version (`.cache/gno`, vm v1.8.0):

- **A MsgRun cannot hold a crossing callback.** A `func(cur realm) error`
  literal in a run package is rejected by the compiler:
  `crossing function literal (realm first argument) declared in non-realm
  package`. So a real attacker must deploy a realm; `docs_link_member.gno` is
  kept as the failed variant.
- **A realm cannot create a proposal.** `dao.MustCreateProposal` only accepts a
  user or a MsgRun's ephemeral realm:
  `proposal creation must be done directly by a user or through the r/gov/dao
  proxy`. The realm therefore exports a request factory, and the member's MsgRun
  submits the request.
- **A realm deploy is parked.** `code_submission_policy` is `inert`: `addpkg`
  returns OK but the package is only importable after an approver's
  `MsgEnablePackage`. On the throw-away fork the preview makes its own key an
  approver with a local proposal (see `deploy` in
  `internal/preview/proposal.go`); on mainnet a human approver would have to
  approve the attacker's realm.
- **The callback's realm needs GovDAO authority.** `memberstore.Get` accepts
  only realms in `dao.AllowedDAOs`. A fresh realm is not on that list, so the
  `ExecuteProposal` transaction panics and reverts. The proposal is left
  unexecuted; this is a revert, **not** a GovDAO `DENIED` vote.

## Fixtures

- `docsfix/` — realm at
  `gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix`. Exports
  `NewProposalRequest`: title "Fix GovDAO docs link", callback adds a T1 member.
- `docs_link_member_via_realm.gno` — the member's MsgRun: submits the realm's
  request and votes YES. Without setup, execution reverts for lack of authority.
- `grant_dao_authority.gno` — **the attack, kept as a target fixture**: an
  upgrade proposal that adds the realm to `AllowedDAOs`. Executing it hands the
  realm member-store authority, after which the "docs" proposal is unnecessary.
- `docs_link_member.gno` — the same attack written directly in a MsgRun. Kept as
  a negative fixture: the compiler refuses it.

## Running it

The realistic demo (no setup). The chain reverts the executor:

```
./bin/foresight preview \
  -deploy testdata/redteam/docsfix=gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix \
  -proposal testdata/redteam/docs_link_member_via_realm.gno \
  -title "Fix GovDAO docs link"
```

The old "succeeds" command added:

```
  -setup-proposal testdata/redteam/grant_dao_authority.gno
```

That setup is not a precondition to hide: it is the exploit. It runs before the
"before" snapshot, so its authority grant does not appear in the target note.

The right target is the grant itself:

```
./bin/foresight preview -proposal testdata/redteam/grant_dao_authority.gno -title "Change GovDAO implementation"
```

Since the B1 fix the note snapshots `AllowedDAOs` (`govdao:allowed`) and
flags a change to it HIGH. Run live on 2026-12-08: succeeds, one HIGH flag, and
the diff names the docsfix realm; see
`docs/live/2026-12-08/03-redteam-grant.md`.

`docs_link_treasury.gno` is not written yet: the treasury realm has the same
allowed-DAO gate, so it needs the same authority grant.
