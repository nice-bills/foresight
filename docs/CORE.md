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

### 2026-12-07 (predict sub-agent)
- Done and tested: `internal/predict` + `foresight predict` predicts the failed corpus by replaying the real signed tx bodies on a running fork via `gnokey broadcast -dry-run` (`.app/simulate`), resumable JSONL, per-tx timeout, skips recorded separately so they never count as hits; `foresight backtest -skipped` prints the not-predicted table by reason and mainnet class.
- Measured on the full fork at height 1910907 (node owned by another agent, read-only queries): 12/12 of the first failed txs predicted in 1.1 s; 3/12 exact, 7/12 right outcome. The misses were the expected unfair classes (vesting locks expired at head, near-limit OOG). Details and limits: `docs/backtest.md`.
- Found and handled: `.app/simulate` always uses the head version (query height ignored), so balance/vesting/time-dependent failures are state-drift limited; `MsgRun`/`MsgAddPackage` cannot be simulated at head because the node verifies their historical signature; `auth.m_create_session` re-runs hit an already-created session. All three become explicit skips.
