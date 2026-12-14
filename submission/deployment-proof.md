# Deployment proof

## Current state (checked 2026-12-14)

**Live on testnet (onyx-1).**
- `notes/v1` (imports `pagediff`, computes page diffs on chain): `addpkg` at height 1860809, tx `qkpyCAc/xYMcCYmrOzOJxPvctAbMVx+Xzs7WYXYPeNk=`. The package checker passed it at 2026-12-14T18:34:48Z.
- Notes on v1: proposal 31 at height 1860905 (tx `6dcEJxGB+d/+H3gJ3YuNpb8XWN4RO1yUqKbmzu7GyEc=`), proposal 21 at height 1860906 (tx `+onTGn98gxt/zIvYWAN/m6m30Pk68dQXQQy5A1QsltU=`).
- Live: https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1 and the on-chain diff page https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1:proposal/31
- `pagediff/v0` and `notes/v0` passed the checker on 2026-12-13 (18:47:18Z, 18:47:25Z) and stay live. Two notes on v0: proposal 31 at 1856272 (tx `AZ1SU1JX2tlK6xznWQ6C1G5r1Chhq6T6b1O9H0dMH7A=`), proposal 21 at 1856273 (tx `dGEQDfsJpNF7rtWPAr+tB+3XU7MgsUHK4nVAETsFAPM=`).
- Screenshots: [testnet-notes-home.png](../docs/screenshots/testnet-notes-home.png), [testnet-note-31.png](../docs/screenshots/testnet-note-31.png).

The sections below are the earlier record from 2026-12-12, kept as it happened.

## Earlier record (2026-12-12)

Checked 2026-12-12, 21:02 to 21:07 UTC. Short version: both testnet deploys were sent and reported successful. Neither could be read then. The testnet's package checker had not approved them, and the testnet RPC was also returning errors during these checks.

## Testnet: onyx-1 (chain id `onyx-1`, RPC `https://rpc.onyx.testnets.gno.land:443`)

| Piece | Path | Tx hash (base64) | Height | Source in repo |
|---|---|---|---|---|
| `pagediff` package | `gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0` | `h+0m1SkMh6ZPB0CnGDuTgYADu5xLoQcPCqAoD4xPjNo=` | 1813708 | [gno/p/pagediff](../gno/p/pagediff) |
| `notes` realm | `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0` | `DMu4igAZ5bFhv8dvG91cnTsV/ohVC0yElfIj2xKf18s=` | 1813710 | [gno/r/notes](../gno/r/notes) |

Both transactions were reported successful when sent (heights and status as given to this pack's author). The node could not confirm that today; see the checks. Deployer address (public): `g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh`.

Hex form of the hashes, for the RPC `/tx` URL:
- pagediff: `0x87ed26d5290c87a64f0740a7183b93818003bb9c4ba1070f0aa0280f8c4f8cda`
- notes: `0x0ccbb88a0019e5b161bfc76f1bdd5c9d3b15fe88550b4c8495f223db129fd7cb`

(Made with `python3 -c "import base64,sys;print(base64.b64decode(sys.argv[1]).hex())" <hash>`.)

### Checks run today

| # | Command | Result |
|---|---|---|
| 1 | `source scripts/env.sh; gnokey query vm/qfile -data gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0 -remote https://rpc.onyx.testnets.gno.land:443` | Failed: `abci_query ... status code 502`, then on a retry `context deadline exceeded`. No answer about the package either way. |
| 2 | Same command, path `.../foresight/notes/v0` | Failed twice: `context deadline exceeded`, then `status code 502`. No answer either way. |
| 3 | `curl https://rpc.onyx.testnets.gno.land/tx?hash=0x87ed26d5…8cda` (pagediff) | `HTTP 502 Bad Gateway`. |
| 4 | `curl https://rpc.onyx.testnets.gno.land/tx?hash=0x0ccbb88a…d7cb` (notes) | `HTTP 502 Bad Gateway`. |
| 5 | `curl https://rpc.onyx.testnets.gno.land/block?height=1813708` | `HTTP 502 Bad Gateway`. |
| 6 | `curl https://rpc.onyx.testnets.gno.land/status` | Answered with node info. The node is up; abci queries and `/tx` lookups were failing. |
| 7 | `curl -o /dev/null -w '%{http_code}' https://onyx.testnets.gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0` | `404` ("Page not found"). |
| 8 | `curl https://gpas.onyx.testnets.gno.land` | Page loads. Banner: "degraded: The checker's last pass is out of date: these statuses may be stale. Last pass 2026-12-12T05:11:28Z." Our deployer address (`g15fy6ukj6…`) does not appear anywhere in the page. |

In plain words:
- **Not confirmed by the chain today.** I could not read either tx or either file, because the testnet RPC returned 502 and timeouts. The heights and "success" come from the deploy log, not from today's checks.
- **Not live.** The realm page returns 404. The testnet uses a package checker (GPAS) that must approve a new package before it runs. It has not passed anything since 2026-12-12 05:11Z.
- **Re-run before submitting.** Run checks 1 to 4 and 7 again. The pack is ready only when checks 1, 2 and 7 succeed (files returned, page renders). Replace the table above with the new results then.

## Mainnet (gno.land)

**TODO. Not deployed.** The mainnet wallet is empty as of 2026-12-12 (`docs/rejection-checklist.md`). The plan is to deploy the same two paths with the same key once it is funded and the owner approves. Nothing was sent to mainnet for this pack.

| Piece | Path | Tx hash | Height | Check |
|---|---|---|---|---|
| `pagediff` | TODO (expected `gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0`) | TODO | TODO | TODO |
| `notes` | TODO (expected `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1`) | TODO | TODO | TODO |

The two lines the hackathon wants at the top of Details (fill in after the deploy; check that the page loads first):
- Mainnet deployment link: TODO (expected `https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1`)
- Mainnet realm or package path: TODO (expected `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1`)

## What the Gno code does
- `notes` realm: stores fiscal notes as immutable versions and renders pages. Only an admin and an allowlist can publish. It does not re-run a preview; it stores what was claimed. See `docs/onchain.md`.
- `pagediff` package: a bounded line diff of two rendered pages that prints a fence-safe Markdown block.
- Both pass `gno test` locally (v1.8.0 toolchain). The v1 notes realm imports `pagediff` and computes the page diffs on chain when a page renders.
- Two notes are posted on the testnet realm (2026-12-14). None on mainnet yet.

## Later submissions (2026-12-12)
While waiting for approval, the publish helper re-submitted both packages from the same key: `pagediff` at height 1813780, and `notes` at heights 1813784, 1814120 and 1815076. All are parked under the inert policy. The full list with tx hashes is in [docs/deployments.md](../docs/deployments.md). The latest `notes` submission (1815076) is the one an approver would enable.
