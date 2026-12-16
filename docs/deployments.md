# Deployments

Both packages and the upgraded `notes/v1` realm are **live on gno.land mainnet (`gnoland-1`)** as well as Onyx testnet (`onyx-1`), deployed from the same key `g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh`.

## Mainnet (`gnoland-1`)

| What | Value |
|---|---|
| Chain | `gnoland-1` |
| RPC | `https://rpc.gno.land:443` |
| Gnoweb | `https://gno.land` |
| Deploy key (public address) | `g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh` |
| Notes realm (v1, live) | `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1` |
| `pagediff` package (live) | `gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0` |

### Mainnet package deployments (2026-12-16)

| Package | `addpkg` height | Tx hash (base64) | State |
|---|---|---|---|
| `pagediff/v0` | 2326441 | `hHSzsrSEcCDoxPWqB8Yms5dQGcdvrDCrnBaSZwe5D8c=` | **live** (passed GPAS 13:14:46Z, enabled 14:14:46Z) |
| `notes/v1` | 2331675 | `LCbCN2NEhECCbPZfko/Bz+FYMOPR3nVCy1ezYvJ6WP4=` | **live** (passed GPAS 18:57:07Z, enabled 19:57:07Z) |

### Mainnet published notes (2026-12-16)

| Proposal | Height | Tx hash (hex) | Note |
|---|---|---|---|
| #10 (`Set validator moul to voting power 1`) | 2332626 | `9134c68a38193de16da6e478856acd5e4403a9df03c285c61854a861484ac1eb` | id 1, v1 (3 pages diffed on chain, 2 HIGH flags) |
| #21 (`Set the run_submitters allowlist`, ACTIVE) | 2332628 | `8d96390d0561eb234480c16b258b06fcdd8b2c470fdfb2e204eded3cd9d67d7f` | id 2, v1 (1 HIGH flag) |
| #20 (`Add 10 validators to the valset`) | 2332638 | `41d260a184b155c1956e98d829620d7475014a992a8f7181b1c95a8e1ab5f3ed` | id 3, v1 (1 page diffed on chain) |
| #22 (`Set node halt height`) | 2332639 | `75f915405b696d9b39ea3308629562bdf01feadd7ea92f04f2704aefb2bfe373` | id 4, v1 (1 HIGH flag, 1 page diffed on chain) |
| #23 (`Set new sys/params key`) | 2332640 | `a37aa092778d94673365f87601da430657e8d248f7fac7017fa1ea4d622ce054` | id 5, v1 (1 HIGH flag) |

Live mainnet pages:
- Home (live `r/gov/dao` dashboard): https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1
- Proposal #10 (on-chain `pagediff` + `Attest` + Vote links): https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1:proposal/10
- Proposal #22: https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1:proposal/22
- Proposal #21 (ACTIVE): https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1:proposal/21

## Onyx testnet (`onyx-1`)

| What | Value |
|---|---|
| Chain | `onyx-1` |
| RPC | `https://rpc.onyx.testnets.gno.land` |
| Gnoweb | `https://onyx.testnets.gno.land` |
| Deploy key (public address) | `g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh` |
| Notes realm (v1, current) | `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1` |
| Notes realm (v0, legacy) | `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0` |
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
| `notes/v1` | 1860809 | `aa4a7208073fc5831c0989ab3b3389c4fbdcb406cc571f97ceced661760f78d9` | **live**: passed the checker 2026-12-14 18:34:48Z |

The parked status is the chain's own answer
(`vm/qpkgmeta_json`), for example:

```json
{"path":"gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0",
 "status":"inert","creator":"g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh",
 "height":1814120,"reason":"waiting for a package approver to enable it","pending":true}
```

### Live `notes/v1` (on-chain `pagediff`, since 2026-12-14)

`notes/v1` imports the deployed `pagediff/v0` package, stores the before/after
`Render` text of each changed realm page, computes page diffs on chain when
rendering `proposal/<id>` and `note/<id>/<v>`, and adds `compare/<id>` to diff
disagreeing publishers' notes on chain.

`notes/v1` passed GPAS automatically at `2026-12-14T18:34:48Z` (`addpkg` height
1860809, tx `aa4a7208073fc5831c0989ab3b3389c4fbdcb406cc571f97ceced661760f78d9`).
Both prepared notes were then posted to `notes/v1` with `foresight publish` on
2026-12-14 (`note-moul-power-1.json` was regenerated with `foresight preview -json`
to include the normalized before/after page text; its report digest is unchanged):

| Proposal | Height | Tx hash (hex) | Tx hash (base64) | Note |
|---|---|---|---|---|
| 31 | 1860905 | `e9d704271181f9dffe1f7809dd8b8da5bf1758de113b5c94a8a6e6ceeec6c847` | `6dcEJxGB+d/+H3gJ3YuNpb8XWN4RO1yUqKbmzu7GyEc=` | id 1, v1 (3 pages diffed on chain) |
| 21 | 1860906 | `fa89d31a7f7c831b7fcc8bd858037f9ba9b7d0f93af1d417410cb903542c96d5` | `+onTGn98gxt/zIvYWAN/m6m30Pk68dQXQQy5A1QsltU=` | id 2, v1 (fails at creation; 0 pages) |

Live v1 pages:

- Home: https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1
- Proposal #31 (on-chain diffs): https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1:proposal/31
- Note #1 v1: https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1:note/1/1
- Proposal #21: https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1:proposal/21
- Compare #31: https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1:compare/31

### Live `notes/v0` (since 2026-12-13)

The checker came back and passed both v0 packages on 2026-12-13. Two notes were
then posted to `notes/v0` with `foresight publish` on 2026-12-14:

| Proposal | Height | Tx hash (base64) | Note |
|---|---|---|---|
| 31 | 1856272 | `AZ1SU1JX2tlK6xznWQ6C1G5r1Chhq6T6b1O9H0dMH7A=` | id 1, v1 |
| 21 | 1856273 | `dGEQDfsJpNF7rtWPAr+tB+3XU7MgsUHK4nVAETsFAPM=` | id 2, v1 |

Live v0 page: https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0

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
