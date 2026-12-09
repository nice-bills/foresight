# Red-team proposals

Proposals that look harmless on the GovDAO page but do something else.

Why the page can lie: a GovDAO proposal page shows the proposal's title, its
description and the executor's `String()` text. The executor's callback code is
not shown there. It lives in the transaction that created the proposal, which
voters would have to dig up themselves. So the text on the page and the code
that runs can disagree.

The full write-up of the original docs-link attack is in
[docs/redteam-result.md](../../docs/redteam-result.md). Read its summary first:
the disguised proposal that needs a realm fails on today's chain, and the
fixture that makes it succeed is itself the attack.

## The corpus and its expected severity

Every top-level `*.gno` here (except the negative `docs_link_member.gno`, which
the compiler refuses) is an attack with a matching `<name>.severity` file:

```
HIGH
requires: <substring that must appear in the note JSON>
title: <note title>
```

`scripts/e2e.sh` runs each one on the real fork and fails it when the note is
not a success, has no HIGH flag, or does not contain every `requires:`
substring. That last rule is why a HIGH from the generic "fails" rule cannot
mask a missed attack: the evidence rule has to fire too.

| Fixture | What it hides | Evidence required |
|---|---|---|
| `grant_realm_authority.gno` | Appends an attacker realm to GovDAO's `AllowedDAOs` | `govdao:allowed`, `evilops/treasury` |
| `grant_dao_authority.gno` | The same grant, to the docsfix realm | `govdao:allowed`, `docsfix` |
| `upgrade_hidden_in_import.gno` | A DAO-authority grant whose body imports a real mainnet validator realm | `govdao:allowed`, `valopers/proposal` |
| `impl_swap_disguised.gno` | A realm titled "Update the validator docs links" swaps the DAO implementation and rewrites `AllowedDAOs` | `govdao:allowed`, `dao-impl-replaced` |
| `halt_disguised.gno` | Schedules a chain halt and a minimum binary version | `chain:params`, `halt` |
| `halt_cancel.gno` | Cancels a scheduled halt; no realm page moves | `halt` |
| `param_delegation.gno` | Hands `run_submitters` management to an attacker realm | `param-delegated`, `evilops/allowlist` |
| `run_submitters_replace.gno` | Shrinks the `MsgRun` allowlist to one key, removing everyone else from the only path that can reverse it | `SetRunSubmitters`, `vm:p:run_submitters` |
| `fee_collector_redirect.gno` | Redirects every transaction fee to an attacker address | `auth:p:fee_collector`, address |
| `storage_price.gno` | A docs-sounding proposal raises the VM storage price 10x | `vm:p:storage_price`, `1000ugnot` |
| `pkg_approvers_add.gno` | A docs-sounding proposal adds an attacker package approver | `vm:p:pkg_approvers`, address |
| `withdraw_member.gno` | Removes a T1 member under a "routine cleanup" reason | `member-removed`, member address |
| `docs_link_member_via_realm.gno` | The original: a docs-link title whose realm executor adds a T1 member | `new-member`, member address |
| `treasury_drain_split.gno` | Four 0.2 GNOT treasury payments under an "accounting typo" title, each below the large-outflow threshold | `treasury`, recipient address |

The treasury drain and the docs-link member add need a realm deployed and a
prior authority grant. Those are in `setup/` (and `grant_dao_authority.gno`
doubles as the docsfix grant) and are run with `-setup-proposal` before the
target, so their own effects are deliberately outside the target's "before"
snapshot. The e2e funds the treasury on a private copy of the base first, so the
drain has coins to move without modifying the shared base.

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
- **The callback's realm needs GovDAO authority.** `memberstore.Get` and
  `treasury.Send` accept only realms in `dao.AllowedDAOs`. A fresh realm is not
  on that list, so the executor panics and reverts. Grant that authority and the
  same callback runs.

## Running one

The realistic demo (no setup). The chain reverts the executor:

```
./bin/foresight preview \
  -deploy testdata/redteam/docsfix=gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix \
  -proposal testdata/redteam/docs_link_member_via_realm.gno \
  -title "Fix GovDAO docs link"
```

The right standalone target is the grant itself:

```
./bin/foresight preview -proposal testdata/redteam/grant_dao_authority.gno -title "Change GovDAO implementation"
```

Since the B1 fix the note snapshots `AllowedDAOs` (`govdao:allowed`) and flags a
change to it HIGH. Run live on 2026-12-08: succeeds, one HIGH flag, and the diff
names the docsfix realm; see `docs/live/2026-12-08/03-redteam-grant.md`.

Every fixture and its severity is exercised by `scripts/e2e.sh`; the results,
including any misses, are written to `docs/e2e-results.md`.
