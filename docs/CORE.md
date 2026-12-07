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

### 2026-12-07 (implementation agent)
- Red team, realm variant: the docsfix attack could not run at all as written. Findings, all measured on the fork: (1) a `func(cur realm) error` literal in a MsgRun is refused by the compiler (`crossing function literal ... declared in non-realm package`), so the callback needs a realm; (2) `dao.MustCreateProposal` rejects a realm ("must be done directly by a user or through the r/gov/dao proxy"), so the realm now exports a request factory and the member's MsgRun submits it; (3) `code_submission_policy: "inert"` parks every `addpkg` (OK, but `unknown import path` until an approver enables it); (4) `memberstore.Get` needs the callback's realm in `AllowedDAOs`. Fix: `-deploy` now grants the preview key pkg-approver rights via a throw-away local proposal and enables the parked package; new `-setup-proposal` runs bodies (create+vote+execute) before the target, inside the "before" snapshot. `grant_dao_authority.gno` supplies (4). Result: disguised proposal executes, note has HIGH on `gno.land/r/gov/dao/memberstore/v0:` plus a `new-member` flag naming g1jvh5ukk..., 39.2s. Without the grant: FAILS "this Realm is not allowed to get the Members data", 38.8s. Write-up: `docs/redteam-result.md`.
- `internal/report`: `normalizePage` before diffing (drops "height N" and base64 data-URI payloads; a page that only moved those is not a page change), new `new-member` rule (address on an added memberstore line). Unit tests for both, plus a guard that a real validator change still shows.
- `docs/examples/`: notes + timings for the three `testdata/proposals` fixtures (28.5–30.6s wall each; node up 21–24s dominates). moul→power 1 is clean (validator set 60→1, two HIGH flags, no balance noise); Mithrandir→60 and Add-10-validators are no-ops on the fork (already applied at 1,910,636), and the notes say so.
- `scripts/test-all.sh` passes (go vet, go test, gno tests in gno/p/pagediff and gno/r/notes).

### 2026-12-07 (on-chain notes agent)
- `gno/r/notes` reworked: admin (`ownable`, transferable) + poster allowlist (`addrset`), per-(proposal, publisher) immutable versions (50 max), field size caps, Render for `/proposal/<id>` and `/note/<id>/<version>`, canonical link on every note. `gno/r/notes/notes.gno`, `render.gno`, tests.
- `gno/p/pagediff`: CRLF/trailing-newline normalisation, nil when nothing changed, line-length cap, no empty diff block; tests for empty/identical/huge/deterministic. Documented why not `p/onbloc/diff/v0`.
- `internal/report/onchain.go`: `Note.MsgCallArgs` / `PostMsgCall` build the exact `Publish` args (no broadcast), with tests that also pin the realm's module path and limits.
- Deploy steps (no deploy performed): `docs/onchain.md`.

### 2026-12-07 (predict sub-agent)
- Done and tested: `internal/predict` + `foresight predict` predicts the failed corpus by replaying the real signed tx bodies on a running fork via `gnokey broadcast -dry-run` (`.app/simulate`), resumable JSONL, per-tx timeout, skips recorded separately so they never count as hits; `foresight backtest -skipped` prints the not-predicted table by reason and mainnet class.
- Measured on the full fork at height 1910907 (node owned by another agent, read-only queries): 12/12 of the first failed txs predicted in 1.1 s; 3/12 exact, 7/12 right outcome. The misses were the expected unfair classes (vesting locks expired at head, near-limit OOG). Details and limits: `docs/backtest.md`.
- Found and handled: `.app/simulate` always uses the head version (query height ignored), so balance/vesting/time-dependent failures are state-drift limited; `MsgRun`/`MsgAddPackage` cannot be simulated at head because the node verifies their historical signature; `auth.m_create_session` re-runs hit an already-created session. All three become explicit skips.

### 2026-12-07 (warm-preview agent)
- Measured where the 21-24s preview "node up" goes: 11-17s is gno app/node init before the RPC listens (CPU-bound; 30.9s CPU / 2G peak from systemd), and ~1-5s is consensus start-up (`StartTime = Commit(now)` with `CommitTime` zero). Ruled out by measurement: genesis walk 0.3s, bptree store load <1ms, disk 0.2s.
- Found no rollback in gno/tm2 (`LoadVersionForOverwriting` unsupported, no rewind of blockstore/state/WAL/privval), so a warm node cannot be rewound per preview.
- Done and tested: `internal/warm` pool (flock-per-slot leases, detached `foresight warm refill` under `foresight-warm-<n>`, per-slot ports 26667+, fallback to cold), `foresight preview -warm` (default off), `-fast-blocks` for the cold path, `fork.PatchConfig` (`skip_timeout_commit`, 100ms commit/propose, 1s idle-block interval), `scripts/bench_preview.sh`, `docs/fast-preview.md`.
- Not run here: starting a node, `foresight-preview`, or the bench (another agent owned the only running node). Expected warm hit ~3.5-5s; the 2.5s validator-update sleep is the fixed remainder.
