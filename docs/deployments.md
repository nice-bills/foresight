# Deployments

Everything here is **testnet only**. No transaction in this repository has
been sent to mainnet (`gnoland-1` / `rpc.gno.land`); mainnet needs the user's
approval first.

## Onyx testnet (`onyx-1`)

| What | Value |
|---|---|
| Chain | `onyx-1` |
| RPC | `https://rpc.onyx.testnets.gno.land` |
| Gnoweb | `https://onyx.testnets.gno.land` |
| Deploy key (public address) | `g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh` |
| Notes realm | `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0` |
| `pagediff` package | `gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0` |

Onyx runs mainnet's `code_submission_policy=inert`: a post-genesis `addpkg`
is stored parked, and only a `PkgApprovers` address may run
`MsgEnablePackage`. The deploy key is **not** an approver.

### Package submissions

| Package | `addpkg` height | Tx hash (hex) | State |
|---|---|---|---|
| `pagediff/v0` | 1813780 | `a259004860d2c99f3341fd4c351277262191f4ff9b9c9e1a0354e41de42385ea` | **live**: passed the checker 2026-12-13 18:47:18Z |
| `notes/v0` (first) | 1813784 | `3b828db36dbb4845d9709707344346758ba826a6b178250bc06cfa9d31cc745e` | parked |
| `notes/v0` (resubmit 1) | 1814120 | `6fc7cf99e73740114a80037f3b4382ff41610dfc1bce2ff62d2cd58f82f3e0b8` | parked |
| `notes/v0` (resubmit 2) | 1815076 | `f181101c145e569c4e047c7be79b0c80082b69a1182275ed276229adec2b59ce` | **live**: passed the checker 2026-12-13 18:47:25Z |

The parked status is the chain's own answer
(`vm/qpkgmeta_json`), for example:

```json
{"path":"gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0",
 "status":"inert","creator":"g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh",
 "height":1814120,"reason":"waiting for a package approver to enable it","pending":true}
```

### Live since 2026-12-13

The checker came back and passed both packages on 2026-12-13. Two notes were
then posted with `foresight publish` on 2026-12-14:

| Proposal | Height | Tx hash (base64) | Note |
|---|---|---|---|
| 31 | 1856272 | `AZ1SU1JX2tlK6xznWQ6C1G5r1Chhq6T6b1O9H0dMH7A=` | id 1, v1 |
| 21 | 1856273 | `dGEQDfsJpNF7rtWPAr+tB+3XU7MgsUHK4nVAETsFAPM=` | id 2, v1 |

Live page: https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0

### Why nothing was published at first (2026-12-12)

The Onyx package-approver oracle is offline:

- `https://gpas.onyx.testnets.gno.land` reports **degraded**, with
  `Last pass 2026-12-12T05:11:28Z`, and does not know the submitted path.
- The Onyx tx-indexer's most recent `enable_package` is at height **1798719**
  (approver `g1yaee4f...`, the gpao oracle). Later submissions, including two
  other developers' `add_package` txs at 1814283/1814324 and the resubmission
  above, were never enabled.
- The two packages above stay `inert`; `qinertpaths` lists them.
- The public status page still lists "Package-Approver Service" as
  operational, but its own checker has not completed a pass in ~16 hours.
- At 21:00Z the status page also reported **RPC downtime**: the RPC endpoint
  answered from lagging/replaying nodes (heights around 1.80–1.81M, block
  times hours behind) and sometimes returned 502. At 21:19Z a caught-up node
  briefly answered: the resubmit landed at height 1815076, then 502s and
  lagging heights returned. The indexer still served the canonical chain,
  which is how the txs above were confirmed.

`gnokey maketx enablepkg` from the deploy key is refused by the chain
(`address g15fy6... is not a pkg approver`). No approver key is available on
this machine. Nothing in this repository can approve the package, and sending
the notes needs the realm enabled first.

### When an approver enables the packages

No code change is needed. Enable both packages with the approver key, or wait
for the oracle to catch up and resubmit if it starts at the tip:

```sh
# from the approver's keybase
gnokey maketx enablepkg \
  -pkgpath gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0 \
  -pkgdir gno/p/pagediff -pkg-height 1813780 \
  -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land approver

gnokey maketx enablepkg \
  -pkgpath gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0 \
  -pkgdir gno/r/notes -pkg-height 1815076 \
  -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land approver
```

Then publish the prepared notes with `foresight publish` (the deploy key is
already the realm admin, so `AdminAddPoster` is not needed):

```sh
foresight publish -note <note.json> -proposal <id> -network gnoland-1 \
  -remote https://rpc.onyx.testnets.gno.land -chainid onyx-1 \
  -key foresight -home ~/.config/foresight-deploy/keys \
  < ~/.config/foresight-deploy/password
```

Once sent, the note pages will be:

```
https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0
https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0:proposal/<id>
```

### Notes prepared for publication

Both ran on `.cache/fork/base` (fork digest
`46d367c2a502bf689e9360972a0c6a3ec01e5df74eb45930adb0a445854f6fc7`) and were
printed with `foresight preview -json`.

| Proposal | Title | Sim height | Report digest |
|---|---|---|---|
| 31 | Set validator moul to voting power 1 (GovDAO #31 on fork) | 1910659 | `e9ea1e34c3ca6c7b03a8691792b0e16b15284ec580b7f15e494533f4b9e20b33` | [note-moul-power-1.json](deployments/note-moul-power-1.json) |
| 21 | Set the run_submitters allowlist (fails at creation on the fork) | 1910656 | `db1a8cb89c5157e59fc1cf5cc6b62e1f0f649a025b6c3d75ed0d0a3fb3d37d69` | [note-run-submitters-21.json](deployments/note-run-submitters-21.json) |
