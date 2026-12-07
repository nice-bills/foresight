# Core spec

The core is a Go program (`foresight`) that:
1. **Fork:** builds a local copy of gno.land mainnet state from tx-exports (genesis + replayed txs), with GovDAO members swapped for local test keys.
2. **Run:** executes a given tx (MsgCall / MsgRun / MsgAddPkg) or a GovDAO proposal (create + vote + execute) on that copy.
3. **Diff:** captures, before and after: every touched realm's Render("") output (and listed paths), bank balances of touched addresses, and VM object/store changes where reachable.
4. **Report:** emits a JSON + markdown "fiscal note": success/failure (with the exact error), GNOT moved, permissions/members changed, validator set changed, realms touched, red flags, page diffs.
5. **Backtest:** runs every real mainnet GovDAO proposal and every failed mainnet tx; compares the prediction with what really happened; prints a hit-rate table.

On-chain parts (after the core works): `p/.../pagediff` (line diff of two page outputs) and `r/.../foresight` (stores report digests, renders them) on Onyx.

## Constraints
- Machine: 12 cores, 10 GB RAM (often ~1–2 GB free), 64 GB disk free. Be memory-careful.
- Go is NOT installed yet.
- Mainnet tx history: github.com/gnolang/tx-exports, folder mainnet.gno.land (jsonl backups). Large (~200 MB+).

## Progress log
(agents append dated entries here: what was done, what was measured, what failed)

### 2026-11-29 (main agent)
- Done and tested: `internal/report` (snapshot diff, fiscal note, red-flag rules, digest), `internal/rpc` (render/balances/height over JSON-RPC, verified live on mainnet), `internal/watch` (new GovDAO proposals from the list page), `cmd/foresight` (`snapshot`, `note`).
- Done and tested with `gno test` (gno v1.8.0): `gno/p/pagediff` (line diff → fenced markdown, fence-escaped, bounded work), `gno/r/notes` (publish previews pinned to target + sim height + digest; agreement across publishers).
- Prior art noticed: `gno.land/p/onbloc/diff/v0` exists (generic diff). Ours adds fence-safe markdown output for gnoweb; keep, but mention it.
- `scripts/test-all.sh` runs everything.

### 2026-12-07 (on-chain notes agent)
- `gno/r/notes` reworked: admin (`ownable`, transferable) + poster allowlist (`addrset`), per-(proposal, publisher) immutable versions (50 max), field size caps, Render for `/proposal/<id>` and `/note/<id>/<version>`, canonical link on every note. `gno/r/notes/notes.gno`, `render.gno`, tests.
- `gno/p/pagediff`: CRLF/trailing-newline normalisation, nil when nothing changed, line-length cap, no empty diff block; tests for empty/identical/huge/deterministic. Documented why not `p/onbloc/diff/v0`.
- `internal/report/onchain.go`: `Note.MsgCallArgs` / `PostMsgCall` build the exact `Publish` args (no broadcast), with tests that also pin the realm's module path and limits.
- Deploy steps (no deploy performed): `docs/onchain.md`.
