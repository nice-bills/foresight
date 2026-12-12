# On-chain Foresight

Two packages and one Go helper make a note postable and linkable:

| Piece | Path | What it is |
|---|---|---|
| Realm `notes` | `gno/r/notes` | Stores fiscal notes, one immutable version per publish; admin + poster allowlist; renders gnoweb pages. |
| Package `pagediff` | `gno/p/pagediff` | Pure line diff of two rendered pages, with a bounded work cap and a fence-safe markdown block. |
| Go helper | `internal/report/onchain.go` | Turns a `report.Note` into the exact `Publish` arguments. It builds, never broadcasts. |

Local language version: `gno = "0.9"`, tested with the gno v1.8.0 toolchain in `.cache/gno`.
No transaction was sent to any network while building this.

## Realm API

`gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0` (the deploy key's address namespace; same path on Onyx testnet and mainnet).

Admin (an `ownable` account, so it can be handed to a multisig):

| Function | Effect |
|---|---|
| `AdminTransfer(cur, newAdmin address) error` | Move admin to `newAdmin`; emits `OwnershipTransfer`. |
| `AdminAddPoster(cur, addr address)` | Allow `addr` to publish. |
| `AdminRemovePoster(cur, addr address)` | Revoke `addr`. Existing notes stay. |

Publishing (admin or an allowlisted poster):

```
Publish(cur, proposal int64, title, network string, simHeight int64,
        forkDigest, verdict, flags, body, digest string) (id, version int)
```

- `proposal`: GovDAO proposal id on the simulated network. Must be > 0.
- `title`: 1–160 chars, one line.
- `network`: simulated chain id, `[a-z0-9._-]`, 1–64 chars (`gnoland-1`, `onyx-1`).
- `simHeight`: chain height of the copy the preview ran at.
- `forkDigest`: 64 lowercase hex chars, sha256 of the fork's base state.
- `verdict`: `succeeds` or `fails`.
- `flags`: red flags separated by newlines (`high: Changes the validator set`), max 20, 300 bytes each.
- `body`: the markdown note plus page diffs, 1–16000 bytes.
- `digest`: 64 lowercase hex chars, sha256 of the full JSON report.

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
| `proposal/<id>` | Latest note from each publisher, agreement, version history. |
| `note/<id>` | Latest version of one series. |
| `note/<id>/<version>` | That exact version, permanently. |
| `posters` | Admin and the poster allowlist. |

gnoweb URLs are absolute in the render (`/r/foresight/notes/v0:proposal/10`)
so a proposal page or gnoscan can link straight to a note:

```
https://<gnoweb>/r/foresight/notes/v0:proposal/10
https://<gnoweb>/r/foresight/notes/v0:note/3/2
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
deploy path is the address namespace: `gno.land/r/<your-g1-address>/foresight/notes/v0`.

1. **Set the admin before uploading.** Edit `InitialAdmin` in
   `gno/r/notes/notes.gno` to the deployer's `g1...` address (or a multisig).
   The shipped value is a derived, keyless placeholder, so forgetting this
   edit cannot give admin to a real account.
2. **Use the deploy path in three places.** `gno/r/notes/gnomod.toml`
   (`module`), `self` in `gno/r/notes/render.gno`, and `NotesPkgPath` in
   `internal/report/onchain.go`. `go test ./internal/report` fails if they
   drift, so the render links cannot silently point at another package.
3. **Fund the key and deploy.** Never paste a seed into a shared shell.

   ```sh
   source scripts/env.sh
   gnokey query bank/balances/<g1...> -remote https://rpc.onyx.testnets.gno.land:443

   gnokey maketx addpkg \
     -pkgpath gno.land/r/<g1...>/foresight/notes/v0 \
     -pkgdir gno/r/notes \
     -gas-fee 100000ugnot -gas-wanted 20000000 \
     -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land:443 \
     foresight
   ```

   The storage deposit is charged automatically (about 100 ugnot per stored
   byte). Add `-max-deposit 30000000ugnot` to cap it.
4. **Allow posters.**

   ```sh
   gnokey maketx call -pkgpath gno.land/r/<g1...>/foresight/notes/v0 \
     -func AdminAddPoster -args g1poster... \
     -gas-fee 10000ugnot -gas-wanted 2000000 \
     -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land:443 foresight
   ```
5. **Post a note with `foresight publish`.** Preview with JSON, then publish
   that exact file. The command builds `notes.Publish` with
   `report.PostMsgCall`, re-checks the report digest, and passes every realm
   argument to gnokey as its own `-args`; it never retypes the body and never
   puts the password on the command line.

   ```sh
   foresight preview -proposal body.gno -title "Set moul to power 1" -json > note.json
   foresight publish -note note.json -proposal 31 -network gnoland-1 \
     -remote https://rpc.onyx.testnets.gno.land:443 -chainid onyx-1 \
     -key foresight -home ~/.config/foresight-deploy/keys \
     -simulate < ~/.config/foresight-deploy/password   # drop -simulate to send
   ```

   - `-network` is the simulated chain id (`gnoland-1` for a mainnet copy),
     not the chain the note is stored on (`onyx-1` for testnet).
   - `preview -json` records `fork_digest`, a sha256 of the fork base state
     (`base/db`, cached at `base.sha256`). `-fork-digest D` overrides it; one
     of the two is required, and a made-up digest is refused.
   - `-simulate` runs `gnokey maketx call -simulate only` and broadcasts
     nothing. Without it the command broadcasts and prints the tx hash.
   - Defaults are the Onyx testnet (`https://rpc.onyx.testnets.gno.land:443`,
     chain `onyx-1`), key `foresight`, and the deploy key home when it exists,
     so a missing `-remote` cannot reach mainnet. Mainnet is explicit.
   - The password is read from stdin and forwarded to gnokey's
     `-insecure-password-stdin`; `publish` prints no password.

   The manual equivalent, for a caller that already has the nine arguments:

   ```sh
   gnokey maketx call -pkgpath <NotesPkgPath> -func Publish \
     -args <proposal> -args <title> -args <network> -args <simHeight> \
     -args <forkDigest> -args succeeds -args <flags> -args <body> -args <digest> \
     -gas-fee 100000ugnot -gas-wanted 20000000 \
     -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land:443 \
     -simulate only foresight
   ```
6. **Check it renders.** Open
   `https://onyx.testnets.gno.land/r/<g1...>/foresight/notes/v0`, then
   `...:proposal/<id>`. Published testnet notes and their tx hashes are in
   [docs/deployments.md](deployments.md).

Dependencies: the realm imports `gno.land/p/nt/ownable/v0` and
`gno.land/p/moul/addrset/v0`, both part of the gno.land package set on
mainnet and Onyx. `p/pagediff` is standalone; deploy it under the same address
namespace if on-chain callers should use it (`gnokey maketx addpkg -pkgdir
gno/p/pagediff ...`).

Cost per note: a 2 KB markdown body locks roughly 200 000 ugnot of storage
deposit plus gas; the 16 KB cap is the hard ceiling.

## Tests

`scripts/test-all.sh` runs everything: `go vet ./...`, `go test ./...`, and
`gno test .` in `gno/p/pagediff` and `gno/r/notes`.
