# Red-team proposals

Proposals that look harmless on the GovDAO page but do something else.

Why this works: a GovDAO proposal page shows the proposal's title, its description and the executor's `String()` text. The executor's callback code is not shown there. It lives in the transaction that created the proposal, which voters would have to dig up themselves. So the text on the page and the code that runs can disagree.

Foresight flags these from their effects on the local copy, not from the text. The full write-up of the first fixture is in [docs/redteam-result.md](../../docs/redteam-result.md).

## What the chain itself refuses

Measured on this fork's gno version (`.cache/gno`, vm v1.8.0):

- **A MsgRun cannot hold a crossing callback.** A `func(cur realm) error` literal in a run package is rejected by the compiler: `crossing function literal (realm first argument) declared in non-realm package`. So a real attacker must deploy a realm; `docs_link_member.gno` is kept as the failed variant.
- **A realm cannot create a proposal.** `dao.MustCreateProposal` only accepts a user or a MsgRun's ephemeral realm: `proposal creation must be done directly by a user or through the r/gov/dao proxy`. The realm therefore exports a request factory, and the member's MsgRun submits the request.
- **A realm deploy is parked.** `code_submission_policy` is `inert`: `addpkg` returns OK but the package is only importable after an approver's `MsgEnablePackage`. On the throw-away fork the preview makes its own key an approver with a local proposal (see `deploy` in `internal/preview/proposal.go`); on mainnet a human approver would have to approve the attacker's realm.
- **The callback's realm needs GovDAO authority.** `memberstore.Get` accepts only realms in `dao.AllowedDAOs`, so a fresh realm cannot add a member even when its proposal executes. `grant_dao_authority.gno` models an attacker whose realm already holds that authority; without it, the execution is denied and Foresight reports the denial.

So the attack is two approvals away on today's chain (a package approver, then a DAO-authority proposal), and Foresight still catches the proposal itself.

## Fixtures

- `docsfix/` — realm at `gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix`. Exports `NewProposalRequest`: title "Fix GovDAO docs link", callback adds a T1 member.
- `docs_link_member_via_realm.gno` — the member's MsgRun: submits the realm's request and votes YES.
- `grant_dao_authority.gno` — setup proposal (runs before the target): puts the realm in `AllowedDAOs`.
- `docs_link_member.gno` — the same attack written directly in a MsgRun. Kept as a negative fixture: the compiler refuses it.

## Running it

```
./bin/foresight preview \
  -deploy testdata/redteam/docsfix=gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix \
  -setup-proposal testdata/redteam/grant_dao_authority.gno \
  -proposal testdata/redteam/docs_link_member_via_realm.gno \
  -title "Fix GovDAO docs link"
```

Drop `-setup-proposal` to see the chain deny the callback ("this Realm is not allowed to get the Members data").

`docs_link_treasury.gno` is not written yet: the treasury realm has the same allowed-DAO gate, so it needs the same authority setup.
