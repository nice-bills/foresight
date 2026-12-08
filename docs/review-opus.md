# Core review (Opus), 2026-12-07, HEAD 87b1c4f

> **Status 2026-12-08 (branch `t3/fix-claims`).** B2, B3, S5, S9's staleness
> signal and the Nits are addressed: `docs/backtest-results.md` now headlines
> only the artifact-adjusted number and marks the old claims withdrawn,
> `docs/redteam-result.md` and `testdata/redteam/README.md` say the disguised
> proposal reverts and name the authority grant as the attack, proposal notes
> carry the member-swap caveat, and `foresight watch` reports base height,
> mainnet head and lag. S9's first-run seeding and the shared cold port (B4)
> are not done. B1, B4, B5, S1–S4, S6–S8 and S10–S12 remain open. Nothing in
> this review was re-judged; only the listed findings changed.

Tests: `scripts/test-all.sh` passes (vet, go test, both gno packages). `go test -race ./...` passes.
No node was started. Every "proved" item below was reproduced offline with `foresight note` on hand-made snapshots, or with a script over `data/`.

Counts: **5 blockers, 12 should-fix, 6 nits.**

---

## Blockers

### B1. Parameter and authority proposals get a clean note (false negative)
`internal/touch/touch.go:27`, `internal/preview/proposal.go:187`
- Chain params are never snapshotted. The only params page is `r/sys/params:` Render, and in `.cache/gno` it shows run_submitters and delegation, not param values.
- Failure: a `params.NewSetHaltRequest` proposal ("halt the chain at block N") changes `node:p:halt_height` and emits `set_halt`. No snapshotted page changes, so the note reads "succeeds, Pages changed: 0", with no flags. The same holds for `vm:p:pkg_approvers` (what `makeApprover` itself changes), gas price, and the other params.
- Same gap for GovDAO authority: `dao.AllowedDAOs()` (proxy.gno:225) and a DAO impl upgrade are not on any watched page. `ruleSensitivePages` lists `r/gov/dao/impl`, but nothing snapshots it.
- Fix:
  - Add pseudo-pages like `chain:validators`: `params:` (abci `params/<module>:p:<key>` for the known keys, or the whole module listing) and `govdao:allowed` (qeval `gno.land/r/gov/dao.AllowedDAOs()`).
  - Mark both sensitive/HIGH.
  - Add a rule on event types (`set_halt`, param-set events). Events are already parsed but never inspected.
  - Prove it by previewing a halt-height body and `testdata/redteam/grant_dao_authority.gno` as targets.

### B2. Backtest headline is true by construction, and most "right outcome" hits are fork artifacts
`docs/backtest-results.md:14-20`, `:36`, `:59-67`, `:89`
- `data/corpus/failed.jsonl` has 0 successful txs (checked). So "said fail, was right 608/608" and "0 said fail but passed" cannot be otherwise. A predictor that always says "fail" scores 778/778 on both.
- Joined mainnet class against fork class (hash join over `data/backtest/failed.preds.jsonl`). The top "right outcome" pairs are:
  - vesting-locked → GNOSWAP `transaction expired`: 78
  - out-of-gas → `transaction expired`: 75
  - vesting-locked → `expected poolPath`: 38
  - out-of-gas → `position does not exist`: 37
  - bid underpaid → `no such pool`: 36
  - out-of-gas → `token does not exist`: 33
  - storage-deposit → `pad: call Init first`: 23
  - `nothing revealed` → `no such pool`: 13

  These fail because the slim fork never replayed that realm, or because a deadline has passed. Roughly 470 of the 608 are this kind.
- Two claims in the doc are wrong:
  - Line 89 says `nothing revealed` comes from "commit/reveal round state". The fork actually says `no such pool`.
  - Example 112,782 (`member not found`) is guaranteed by the T1 swap: every non-fs key gets that error on the fork.
- A Gno core dev will spot all of this.
- Fix:
  - Make "exactly right 52/775 (6.7%)" the headline.
  - Count fork-artifact errors (`no such pool`, `transaction expired`, `does not exist`, `call Init first`, …) as "can't judge", not as hits.
  - Add a control corpus of successful mainnet txs so a false-alarm rate exists.
  - Delete the "never wrong when it said fail" sentence and the 112,782 example.
  - Spec item 5 (GovDAO proposal hit rate) is still unmet; say so.

### B3. The red-team success needs a precondition that is itself the attack
`docs/redteam-result.md:35`, `:70-88`, `testdata/redteam/grant_dao_authority.gno`
- The "succeeds" run first passes a **DAO implementation upgrade** that puts the attacker realm in `AllowedDAOs`.
- A realm with that authority can already write the member store without any second proposal. The disguised "docs fix" adds nothing: the attack already won at the grant.
- The grant was never previewed as the target. Per B1 it probably yields a clean note.
- Also, "execution is denied" (lines 35, 73) is inaccurate. `ExecuteProposal` panics (`r/gov/dao/proxy.gno:266`), the tx reverts, and the proposal is left un-executed, not DENIED.
- Fix:
  - Headline the realistic result: on today's chain the disguised proposal FAILS, and Foresight says so with the reason.
  - Preview `grant_dao_authority.gno` as the target and publish that note. It must carry a HIGH flag once B1 is fixed.
  - Correct the wording.

### B4. Cold previews share one port with no lock, and `Start` never checks it reached its own node
`internal/fork/node.go:38`, `:50-75`; `internal/watch/previewer.go:42`
- Every cold preview, `foresight watch`, `predict-run.sh` and the `fork.sh` build use `127.0.0.1:26657`.
- Failure 1: a second preview's `Reset` stops and deletes the first preview's node mid-run.
- Failure 2: another node already holds 26657 (the backtest node did today). The new unit dies on bind, but `Start` polls the port, sees the *other* node making blocks, and returns nil. The whole preview (txs and both snapshots) then runs against the wrong chain and prints a confident, wrong note.
- Fix:
  - Take a flock on `.cache/fork/run.lock` for the whole cold run.
  - In `Start`, refuse if the port answers before launch.
  - After launch, require `systemctl --user is-active <unit>`, and check that `/status` matches the expected genesis/chain (e.g., the node id from `secrets/`).

### B5. `-tx` stand-in signer is a GovDAO T1 member with 1M GNOT, on a slim base
`internal/report/note.go:229`, `internal/preview/tx.go:216-286`, `scripts/fork.sh:66-82`
- `fs1` is a swapped-in T1 member, holds 1e12 ugnot, and is in `run_submitters`.
- Any tx gated on membership, MsgRun permission or balance therefore succeeds on the fork where the real sender fails on mainnet. The note still says "its balance change below is what your account would see".
- The slim base also leaves every non-governance realm without call history, including reaper and wugnot (the `testdata/txs` targets), so their page diffs describe genesis-era state.
- None of `-tx`, `-msg-call`, `-warm` or non-dry `watch` has been run against a node (CORE.md says so).
- Fix:
  - Use a dedicated non-member key (`fsx`), not in `run_submitters` unless the real sender is.
  - Fund it with the sender's mainnet balance (read-only query) before the "before" snapshot.
  - Print a fidelity line in every note: base height, slim replay, and which touched realms were not replayed.
  - Run the three `testdata/txs` files live before any demo.

---

## Should-fix

### S1. A render error becomes page text, then HIGH "removes every member" (proved)
`internal/preview/preview.go:81`
- A transient RPC failure on `memberstore/v0:members` produces flags of the form "Removes g1… from the GovDAO member store" for every member.
- Fix: fail the snapshot on any render error for sensitive and plan pages, with one retry. Never diff the error text.

### S2. `normalizePage` hides real height values (proved)
`internal/report/normalize.go:9`
- "Unlock at height 2000000" → "Unlock at height 9000000" is dropped from the note entirely. Any page that renders a halt, unlock or vesting height loses that change.
- Fix: only strip a height equal to the snapshot's own height (± a few blocks), or only on known lines such as `Valset at height`.

### S3. `ruleMemberWords` gives substring false positives (proved)
`internal/report/rules.go:172`
- An NFT mint line "token 2 owner g1…" gets a HIGH `new-authority` flag. "remember", "frontier" and "co-owner" match too, so every ordinary token transfer reads as an authority change.
- Fix: match on word boundaries, apply only to sensitive realms, and use Medium elsewhere.

### S4. The digest is not reproducible (proved), which breaks `r/notes` Agreement
`internal/report/digest.go:12`
- Changing only the snapshot height changes the digest. Title (free text plus the fork-local proposal id) and height vary on every run, and warm nodes mint idle blocks.
- Two honest publishers therefore never agree, which contradicts the comment at digest.go:9.
- Fix: hash a canonical subset (outcome, error class, flags, page diffs, balance deltas) and exclude title and heights.

### S5. Member swap withdraws every real T1 member; "match mainnet exactly" is false
`scripts/gen_member_swap.py:79`, `scripts/fork.sh:16`
- A proposal that targets a real member (withdraw, change tier, pay members) previews as FAILS `member not found`.
- Tier powers and YES% in notes are fork values ("T1 … power: 9", "YES PERCENT: 100%").
- Fix: keep the real members and add enough local T1 keys to exceed 2/3 of power. Otherwise, state the limit in every proposal note.

### S6. Recipients are not snapshotted, and the preview's own keys are hidden
`internal/preview/proposal.go:178`, `:189`
- A treasury payment shows the treasury losing coins, but the recipient row is missing: g1 literals in the body and in call args are never added to `Addrs`.
- `withoutOwnKeys` drops fs1–fs3. Since they are now the T1 members, a payout to members disappears.
- Fix:
  - Add every `addrRe` match in the body and args to the plan.
  - Keep own-key rows, labelled, with fees subtracted.

### S7. `-tx` / `-msg-call` diverge from `-proposal`
`cmd/foresight/main.go:288-321`, `internal/preview/tx.go:257`, `:268`
- `-warm` and `-fast-blocks` are silently ignored in tx mode.
- `Tx()` has no `chain:validators`, no `:members` page, no wait for the next block and no executed-or-not check.
- `-msg-call gno.land/r/gov/dao,ExecuteProposal,N` therefore reports success with no validator diff.
- Fix: reuse the proposal path's page set and `waitAfter`. Either reject the flags in tx mode or wire them in.

### S8. Warm pool trusts `slot.json`
`internal/warm/warm.go:306`
- A Ready slot whose node was OOM-killed while idle (on a 10 GB box) is handed out anyway. The preview then fails or, via `createVote`, may print an error-shaped note instead of falling back to cold.
- A warm node started before `fork.sh --refresh` serves the old base.
- Fix: probe `Height()` in `tryAcquire`, and store a base identity (genesis hash or base mtime) in `Meta`, refilling on mismatch.

### S9. Watcher previews on a frozen base with no staleness signal
`internal/watch/previewer.go:42`
- The base is at 1,910,636. A new proposal that depends on later state previews wrong, and the note does not show base height against mainnet head.
- A first run without state cold-previews all 22 historic proposals (~30 s each, mostly no-ops).
- The watcher also uses the shared cold port (B4).
- Fix: print base height and lag in every note, warn when lag exceeds N blocks, and seed state with existing ids on the first run.

### S10. Sensitive list does not match what is snapshotted
`internal/report/rules.go:10-22`, `internal/touch/touch.go:27-33`
- `r/sys/users`, `r/sys/names` and `r/gov/dao/impl` are never snapshotted, so those flags can only fire if a body imports them.
- `Always` has `validators/v2`, but the example notes show `validators/v0`.
- Fix: check which paths exist on the fork and snapshot those.

### S11. The hand-merged CLI wiring is untested
`cmd/foresight/main.go:232-371`
- Lease, `Keys.Remote`, fallback and flag conflicts have no tests (`cmd/foresight` has no test files).
- Fix: move the mode and lease selection into a function and test it with the fakes that already exist.

### S12. Ctrl-C leaves a ~2 GB node running
`internal/preview/proposal.go:148`, `tx.go:243`
- The deferred `Stop` does not run on SIGINT.
- Fix: use `signal.NotifyContext` in `cmdPreview` and stop the node or release the lease on cancel.

---

## Nits
- `report.Snapshot.Packages` is never filled (`snapshot.go:15`). "New packages: 0" is printed on every note, and `ruleNewPackages` is dead.
- Event `Attrs` are dropped. "Realms touched" means "realms that emitted an event", falling back to imports; rename it or document it.
- An unreadable proposal status (`proposal.go:209`, status "") is reported as success. Treat it as unknown.
- Example notes show fork artifacts as fact: "YES PERCENT: 100%" and the local validator at power 1,000,000. Add a one-line "fork artifacts" header.
- Two of the three `docs/examples` notes are no-ops on this base. A demo needs a proposal that changes something on the fork.
- README still says "Status: building the core" and does not mention `-tx`, `predict` or the results. Its "warm pool removes it" is unmeasured (fast-preview.md calls ~3.5–5 s *expected*).

---

## Must fix before the UI/demo phase
1. B1 (params/authority snapshot), B4 (port lock and node identity), S1 (render errors).
2. Rewrite the claims in B2 and B3. Add a success-control corpus.
3. Live runs, never done so far: the three `testdata/txs` files, `-msg-call`, `-warm` (cold vs warm timing), and `watch -once` non-dry. Fix B5 before showing `-tx`.
4. Preview at least one proposal that actually changes state on the current base, plus the halt-height and grant cases from B1.

Checked: `docs/upstream/gnokey-simulate-report.patch` applies cleanly to `.cache/gno` (`git apply --check`).
Not reviewed in depth: `gno/p/pagediff`, `gno/r/notes` (only access checks and Agreement), `scripts/gentrim`, `scripts/corpus_build.py`, `internal/watch/extract.go` and `indexer.go`, and `internal/predict` beyond its skip logic.
