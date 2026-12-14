# On-chain Foresight

Two packages and one Go helper make a note postable and linkable:

| Piece | Path | What it is |
|---|---|---|
| Realm `notes` (v1) | `gno/r/notes` | Stores fiscal notes and before/after page snapshots, one immutable version per publish; admin + poster allowlist; imports `pagediff/v0` to render page diffs and publisher comparisons on chain. |
| Package `pagediff` | `gno/p/pagediff` | Pure line diff of two rendered pages, with a bounded work cap and a fence-safe markdown block. Imported by `notes/v1`. |
| Go helper | `internal/report/onchain.go` | Turns a `report.Note` into the exact `Publish` arguments for v1 (default, with compacted before/after pages) or v0 (`-realm v0`). It builds, never broadcasts. |

Local language version: `gno = "0.9"`, tested with the gno v1.8.0 toolchain in `.cache/gno`.
`gno/gnowork.toml` marks `gno/` as a Gno workspace so `gno test .` inside `gno/r/notes` resolves the local `gno/p/pagediff` package without adding `[[replace]]` to `gnomod.toml`.

## Realm API

`gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1` (the deploy key's address namespace; live on Onyx testnet, same path convention for mainnet). The previous `notes/v0` realm remains live on Onyx testnet and usable via `foresight publish -realm v0`.

Admin (an `ownable` account, so it can be handed to a multisig):

| Function | Effect |
|---|---|
| `AdminTransfer(cur, newAdmin address) error` | Move admin to `newAdmin`; emits `OwnershipTransfer`. |
| `AdminAddPoster(cur, addr address)` | Allow `addr` to publish. |
| `AdminRemovePoster(cur, addr address)` | Revoke `addr`. Existing notes stay. |

Publishing (admin or an allowlisted poster):

```
Publish(cur, proposal int64, title, network string, simHeight int64,
        forkDigest, verdict, flags, body, digest, pages string) (id, version int)
```

- `proposal`: GovDAO proposal id on the simulated network. Must be > 0.
- `title`: 1–160 chars, one line.
- `network`: simulated chain id, `[a-z0-9._-]`, 1–64 chars (`gnoland-1`, `onyx-1`).
- `simHeight`: chain height of the copy the preview ran at.
- `forkDigest`: 64 lowercase hex chars, sha256 of the fork's base state.
- `verdict`: `succeeds` or `fails`.
- `flags`: red flags separated by newlines (`high: Changes the validator set`), max 20, 300 bytes each.
- `body`: the markdown fiscal note summary (verdict, caveats, red flags, balances), 1–16000 bytes.
- `digest`: 64 lowercase hex chars, sha256 of the canonical report subset.
- `pages`: length-prefixed before/after `Render` text of each changed realm page (empty when no pages changed):

  ```
  <key>\n<beforeLen> <afterLen>\n<beforeBytes><afterBytes>
  ```

  Caps enforced on chain: max 12 pages per note, key 1–200 bytes (unique, single line), max 8000 bytes and 400 lines per side (keeps every page inside `pagediff.MaxCells = 250000`), max 32000 total bytes, and `before != after`. When a page is larger off chain, `internal/report.EncodePages` compacts it to changed hunks with surrounding context and `...` elision markers so `pagediff` still computes the exact diff on chain.

A note series is `(proposal, publisher)`. Publishing again as the same
publisher on the same proposal appends version 2, 3, … and never overwrites:
older versions stay addressable. Cap: 50 versions per series.

The realm cannot re-run a preview, so it does not verify `digest`; it stores
what was claimed. Trust comes from re-running Foresight on the stated fork
and height and comparing digests, and from several publishers posting the
same digest.

### Render paths

| Path | Page |
|---|---|
| `""` | Recent note versions (last 30), admin, counts. |
| `proposal/<id>` | Latest note from each publisher, agreement, version history, and page diffs computed on chain with `pagediff` (capped at 4 distinct results when publishers disagree). |
| `compare/<id>` | Side-by-side publisher comparison when two publishers disagree (different report digests): diffs their bodies and on-chain page diffs with `pagediff` (capped at 6 disagreeing pairs). |
| `note/<id>` | Latest version of one series, with on-chain page diffs. |
| `note/<id>/<version>` | That exact version, permanently, with on-chain page diffs. |
| `posters` | Admin and the poster allowlist. |

gnoweb URLs are absolute in the render (`/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1:proposal/31`)
so a proposal page or gnoscan can link straight to a note:

```
https://<gnoweb>/r/<g1...>/foresight/notes/v1:proposal/31
https://<gnoweb>/r/<g1...>/foresight/notes/v1:note/1/1
https://<gnoweb>/r/<g1...>/foresight/notes/v1:compare/31
```

Every note page prints its own canonical link. Gnoscan's proposal #10 can link
`...:proposal/10`; the page then shows every publisher's latest note and
whether their digests agree.

## Why not `gno.land/p/onbloc/diff/v0`

It exists on chain and is a correct character-level Myers diff. Page diffs
need lines, not characters: a validator page changed by one line would become
hundreds of one-character edits, the output has no markdown form, and the
Myers trace has no work cap, so an adversarial 100 KB page can blow up a
`vm/qrender` gas budget. `pagediff` keeps an LCS over lines, trims common
prefix/suffix, falls back to "all removed, all added" above 250 000 cells,
caps each printed line at 2000 bytes, and escapes fences. Its decision is
recorded in the package doc too.

## Deploying to Onyx (testnet)

Onyx is `-chainid onyx-1`, `-remote https://rpc.onyx.testnets.gno.land:443`.
Faucet: https://faucet.gno.land. A named namespace such as
`gno.land/r/foresight/...` is not currently registrable, so the practical
deploy path is the address namespace: `gno.land/r/<your-g1-address>/foresight/notes/v1`.

1. **Set the admin before uploading.** Edit `InitialAdmin` in
   `gno/r/notes/notes.gno` to the deployer's `g1...` address (or a multisig).
2. **Use the deploy path in three places.** `gno/r/notes/gnomod.toml`
   (`module`), `self` in `gno/r/notes/render.gno`, and `NotesPkgPath` in
   `internal/report/onchain.go`. `go test ./internal/report` fails if they
   drift, so the render links cannot silently point at another package.
3. **Fund the key and deploy.** Never paste a seed into a shared shell.

   ```sh
   source scripts/env.sh
   gnokey query bank/balances/<g1...> -remote https://rpc.onyx.testnets.gno.land:443

   gnokey maketx addpkg \
     -pkgpath gno.land/r/<g1...>/foresight/notes/v1 \
     -pkgdir gno/r/notes \
     -gas-fee 100000ugnot -gas-wanted 80000000 \
     -max-deposit 30000000ugnot \
     -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land:443 \
     foresight
   ```

   The storage deposit is charged automatically (about 100 ugnot per stored
   byte). Add `-max-deposit 30000000ugnot` to cap it.
4. **Allow posters.**

   ```sh
   gnokey maketx call -pkgpath gno.land/r/<g1...>/foresight/notes/v1 \
     -func AdminAddPoster -args g1poster... \
     -gas-fee 10000ugnot -gas-wanted 2000000 \
     -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land:443 foresight
   ```
5. **Post a note with `foresight publish`.** Preview with JSON, then publish
   that exact file. The command builds `notes.Publish` with
   `report.PostMsgCall`, re-checks the report digest, encodes the before/after
   pages for v1 (or uses v0's 9-argument format with `-realm v0`), and passes
   every realm argument to gnokey as its own `-args`; it never retypes the body
   and never puts the password on the command line.

   ```sh
   foresight preview -proposal body.gno -title "Set moul to power 1" -json > note.json
   foresight publish -note note.json -proposal 31 -network gnoland-1 \
     -remote https://rpc.onyx.testnets.gno.land:443 -chainid onyx-1 \
     -key foresight -home ~/.config/foresight-deploy/keys \
     -simulate < ~/.config/foresight-deploy/password   # drop -simulate to send
   ```

   - `-realm` chooses the target notes realm. Default is `notes/v1`; pass
     `-realm v0` (or a full `gno.land/r/.../v0` path) to publish to `notes/v0`.
   - `-network` is the simulated chain id (`gnoland-1` for a mainnet copy),
     not the chain the note is stored on (`onyx-1` for testnet).
   - `preview -json` records `fork_digest`, a sha256 of the fork base state
     (`base/db`, cached at `base.sha256`), and each changed page's normalized
     `before` and `after` text. `-fork-digest D` overrides `fork_digest`; one
     of the two is required, and a made-up digest is refused.
   - `-simulate` runs `gnokey maketx call -simulate only` and broadcasts
     nothing. Without it the command broadcasts and prints the tx hash.
   - Defaults are the Onyx testnet (`https://rpc.onyx.testnets.gno.land:443`,
     chain `onyx-1`), key `foresight`, `-gas-wanted 50000000`, and the deploy
     key home when it exists, so a missing `-remote` cannot reach mainnet.
     Mainnet is explicit.
   - The password is read from stdin and forwarded to gnokey's
     `-insecure-password-stdin`; `publish` prints no password.

   The manual equivalent, for a caller that already has the ten v1 arguments:

   ```sh
   gnokey maketx call -pkgpath <NotesPkgPath> -func Publish \
     -args <proposal> -args <title> -args <network> -args <simHeight> \
     -args <forkDigest> -args succeeds -args <flags> -args <body> \
     -args <digest> -args <pages> \
     -gas-fee 100000ugnot -gas-wanted 50000000 \
     -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land:443 \
     -simulate only foresight
   ```
6. **Check it renders.** Open
   `https://onyx.testnets.gno.land/r/<g1...>/foresight/notes/v1`, then
   `...:proposal/<id>` and `...:compare/<id>`. Published testnet notes and
   their tx hashes are in [docs/deployments.md](deployments.md).

Dependencies: the realm imports `gno.land/p/nt/ownable/v0`,
`gno.land/p/moul/addrset/v0`, and the deployed
`gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0`.
Deploy `p/pagediff` first under the same address namespace before deploying
`r/notes` v1 on a fresh chain.

Cost per note: a typical 3-page note (like proposal #31, ~14 KB storage delta)
locks ~1.43 GNOT of storage deposit plus ~0.03 GNOT gas; the 16 KB body + 32 KB
pages caps are the hard ceiling.

## Tests

`scripts/test-all.sh` runs everything: `go vet ./...`, `go test ./...`, and
`gno test .` in `gno/p/pagediff` and `gno/r/notes`.
