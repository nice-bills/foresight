# Draft PR: `gnokey -simulate-report`

**Status:** draft only. Nothing was pushed, opened or posted. The patch in
[`gnokey-simulate-report.patch`](./gnokey-simulate-report.patch) applies to gno
`v1.8.0`.

**Proposed title:** `feat(gnokey): add -simulate-report to print what a simulation changes`

## Why

`gnokey maketx ... -simulate only` answers "what would this cost". It does not
answer "what would this change". Today the change is there, but only as raw
event JSON:

```
EVENTS: [{"type":"ProposalCreated","attrs":[...],"pkg_path":"gno.land/r/gov/dao"},
{"bytes_delta":2945,"fee_delta":{"denom":"ugnot","amount":294500},"pkg_path":"gno.land/r/gov/dao"}, ...]
```

That is the exact question GovDAO authors ask before broadcasting a proposal.
Mainnet GovDAO proposal #9 carries a note in its own body: a bug in upstream's
add-validator script was found with `gnokey maketx run -simulate only`, with
nothing broadcast.

- Proposal page: <https://gno.land/r/gov/dao:9>
- The proposal body, including that note, is in the public tx export:
  <https://github.com/gnolang/tx-exports/blob/main/mainnet.gno.land/backup_0485497-0490270.jsonl>
- Upstream's own gas-estimation guide shows `-simulate only` output as gas plus
  raw events:
  <https://github.com/gnolang/gno/blob/master/docs/resources/gas-fees.md#gas-estimation>

Foresight's [plan](../plan.md) lists this as an upstream goal: previews
should become part of Gno, not stay in a separate tool.

## What the patch does

Adds an opt-in `-simulate-report` flag to `gnokey maketx`:

- only valid together with `-simulate only` (with `-simulate test` the
  transaction is broadcast, so a preview would describe a replaced state);
- after a successful simulation, prints storage bytes and fees grouped by
  package, coins moved by bank transfers, and realm-emitted events;
- reads the events the `.app/simulate` response already carries, so there is
  no node, ABCI or consensus change;
- leaves the existing output untouched. Gas, the aggregate storage delta and
  the raw `EVENTS` line still print as before.

The flag lives in `MakeTxCfg`. Printing is done in `gno.land/pkg/keyscli`
through a new `BaseOptions.OnSimulateReport` hook, because the event types
(`chain.StorageDepositEvent`, `bank.TransferEvent`) sit on opposite sides of
the `tm2`/`gnovm` boundary and `tm2` must not import `gnovm`.

Not included: before/after `Render` of touched realms. `.app/simulate` runs
against an immutable snapshot and discards it, so `vm/qrender` can only see the
pre-transaction state. Rendering the "after" page needs the node to keep the
simulated state queryable; that is a separate, larger change.

## Example output

Simulating the creation of a GovDAO `AddMember` proposal against a local replay
of mainnet GovDAO state. Nothing was broadcast:

```
SIMULATION REPORT (nothing was broadcast; gas fee 1000000ugnot)
STORAGE CHANGES
  gno.land/r/gov/dao: +2945 bytes, 294500ugnot locked
  gno.land/r/gov/dao/impl/v0: +4188 bytes, 418800ugnot locked
  gno.land/r/gov/dao/memberstore/v0: +36392 bytes, 3639200ugnot locked
COINS MOVED
  (none)
REALM EVENTS
  gno.land/r/gov/dao: ProposalCreated (id="35")
```

A plain send, same flag:

```
SIMULATION REPORT (nothing was broadcast; gas fee 1000000ugnot)
STORAGE CHANGES
  (none)
COINS MOVED
  g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul -> g1667atzp3l9zpgt3z8lv0hdmezeauyd2w7ncecy: 123ugnot
REALM EVENTS
  (none)
```

Attribute values are quoted with `%q`, and package paths, event types and
addresses go through a printable-text check, so realm-supplied text cannot
move the terminal cursor or inject escape sequences.

## Tests run

From the clone at gno `v1.8.0`, with `source scripts/env.sh` (Go 1.25):

```
go test ./gno.land/pkg/keyscli/...
ok   github.com/gnolang/gno/gno.land/pkg/keyscli

go test ./tm2/pkg/crypto/keys/client/...
ok   github.com/gnolang/gno/tm2/pkg/crypto/keys/client

SEQ_TS=1 go test ./gno.land/pkg/integration -run 'TestTestdata/gnokey_simulate' -count=1
ok   github.com/gnolang/gno/gno.land/pkg/integration

go vet ./gno.land/pkg/keyscli/... ./tm2/pkg/crypto/keys/client/...
go build ./gno.land/cmd/gnokey
```

New tests:

- `gno.land/pkg/keyscli/root_test.go`: per-package storage aggregation,
  transfer events, realm events, empty output, withheld refunds, control-
  character escaping.
- `tm2/pkg/crypto/keys/client/maketx_test.go`: `-simulate-report` is accepted
  only with `-simulate only` and only when a printer is installed.
- `gno.land/pkg/integration/testdata/gnokey_simulate.txtar`: end-to-end
  `addpkg -simulate only -simulate-report` prints the report, and the account
  sequence is unchanged, so nothing was broadcast.

## Diff

```
 gno.land/adr/prxxxx_simulate_report.md             |  65 +++
 gno.land/pkg/integration/testdata/gnokey_simulate.txtar | 19 +
 gno.land/pkg/keyscli/root.go                       | 122 +++++++
 gno.land/pkg/keyscli/root_test.go                  | 127 +++++++
 tm2/pkg/crypto/keys/client/common.go               |   5 +
 tm2/pkg/crypto/keys/client/maketx.go               |  26 +-
 tm2/pkg/crypto/keys/client/maketx_test.go          |  56 ++++
```

## Follow-ups

- Render touched realms before and after, once `.app/simulate` can expose the
  simulated snapshot.
- Report net balance changes per address. Bank transfer events cover realm
  `banker` calls and `MsgSend`; gas and storage-deposit movements are shown
  separately and are not in that event stream.
- Decide whether other state-changing event types (for example new module
  events) should get their own report section.
