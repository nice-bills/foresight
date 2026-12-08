# Confirming core review (Opus), 2026-12-08, HEAD a6ca1dc

Scope: every finding in `docs/review-opus.md` (B1–B5, S1–S12, nits), the diff
`fd34658..main` (55 commits, 90 files), and the claims in README, `docs/*.md`
and `docs/live/2026-12-08/`. Read-only: no code edited, no node started, no
transaction sent.

Checks run:
- `source scripts/env.sh && go vet ./... && go test -race -count=1 ./...`: all 10 packages pass (run uncached).
- Backtest re-scored offline: `go run ./cmd/foresight backtest` over `data/backtest/*.live.preds.jsonl` gives the same output as `docs/live/2026-12-08/07-backtest.txt`. Every number and every per-class row matches (the full output, compared after sorting); only the order of rows with equal totals differs (nit N13).
- All branches (`t3/fix-report`, `fix-node`, `fix-claims`, `live-runs`, `watch-seed`) are fully merged into main: 0 commits ahead.

Counts: **2 blockers, 10 should-fix, 13 nits.**

---

## Part 1: verdicts on the first review

| Finding | Verdict | Evidence |
|---|---|---|
| B1 params/authority clean note | **fixed** | `touch.go:35-39, 48-81` adds `chain:params` (11 keys), `govdao:allowed` and `govdao:impl` to `Always`. `rules.go:99-139` flags `set_halt`, `set`, `ParamDelegate*` and `SetRunSubmitters`, and these events exist in `.cache/gno/examples/gno.land/r/sys/params/*.gno`. Live proof: `proposal-halt-height.md` has 2 HIGH flags, and `proposal-grant-dao-authority.md` / `redteam-grant-as-target.md` have HIGH on `govdao:allowed`. Residual gap: new should-fix S9 (an implementation swap is not flagged by itself). |
| B2 backtest headline | **fixed** | `docs/backtest-results.md` leads with the confusion matrix (precision 53.8%, false alarms 88.5%), the old claims are withdrawn, and a 594-tx control corpus exists. The numbers reproduce offline. The label on the skill-only precision is slightly off (nit N2). |
| B3 red-team precondition | **fixed** | `docs/redteam-result.md` now says the disguised proposal reverts and that the grant is the attack. The grant was previewed as the target, live, with a HIGH flag (`03-redteam-grant.md`). "Denied" is corrected to "reverts". |
| B4 shared port, no identity | **partial** | The Go paths are fixed. A flock is held from `Reset` to the end (`ctx.go:61-102`, `lock.go`). `node.go:96-201` checks the port is free first, then checks the moniker, `is-active` and that the `MainPID` runs with `-data-dir`. `preview.sh` and `predict-run.sh` take the same lock. Not fixed: `fork.sh`, which the finding named (new S5), and two checkouts sharing the unit and port (new S6). |
| B5 `-tx` stand-in | **fixed** (limit stated) | `fsuser` is not a member and not in `run_submitters` (the halt note's `run_submitters` line confirms it), and it is funded with 100 GNOT in genesis (`fork.sh:99`). `note.go:283-304` says all of this in words. All 3 `testdata/txs` files plus `-msg-call` ran live (`01-txs.md`). Funding at the sender's real balance was not done; the note states the fixed 100 GNOT instead, which is acceptable. |
| S1 render error becomes page text | **fixed** | `preview.go:60-115` makes any non-missing error fail the snapshot after one retry, and a pseudo-page has no "missing" state. Tests in `snapshot_test.go:43-127`. A broad "not found" match remains (nit N3). |
| S2 `normalizePage` hides heights | **fixed** | `normalize.go:13,41-55` strips the Valset line by structure, and strips other heights only within ±3 of the snapshot's own height. Tests `TestRealHeightChangeSurvives` and `TestNormalizePageKeepsRealHeights`. |
| S3 member-word false positives | **fixed** (as suggested) | `rules.go:251-320` matches whole words and gives Medium outside sensitive realms. An NFT line "token 2 owner g1…" still gets a Medium `new-authority` flag (nit N5). |
| S4 digest not reproducible | **partial** | `digest.go:31-77` hashes a canonical subset with no title, heights, gas, labels or events. It is still per-machine because local key addresses are inside the hashed content (new S2). |
| S5 member swap | **partial** | Every executed proposal note carries the "Fork artifacts" caveat (`proposal.go:303`). The creation-failure early return skips it (blocker X1). |
| S6 recipients / own keys | **fixed** | `touch.go:92-100, 131-178` adds body and argument `g1` literals to the plan. Own keys are kept and labelled (`proposal.go:241-247, 308-325`) and the fee is excluded. `ExcludeFee` has a denom bug (new S8). |
| S7 tx path diverges | **partial** | `tx.go:284-341` uses the proposal page scope, `waitCommitted`, `-warm` and `-fast-blocks`. A status the code cannot read is still reported as success, and the status correction runs after the rules (new S1). |
| S8 warm trusts slot.json | **fixed** | `warm.go:138-153` (`probeNode`: moniker plus a height above 0) and `warm.go:406-418, 441-447` (base identity from the base dir's mtime). A small race remains (nit N8). |
| S9 watcher staleness and seeding | **partial** | Base height, head, lag and the stale warning are in `output.go:54-66`. First-run seeding, `-backfill` and corrupt-state errors are in `run.go:271-317` and `state.go`. Gaps: seeding marks ACTIVE proposals done (new S3); an empty first list read arms a full-history preview (new S4); a creation-failure note has no base height (X1). |
| S10 sensitive list vs snapshot | **fixed** | `touch_test.go:80` `TestEverySensitivePrefixIsSnapshotted`. |
| S11 CLI wiring untested | **fixed** | `cmd/foresight/*_test.go`: `TestPlanPreviewModes`, `TestPlanPreviewKeys`, `TestPlanPreviewDeploySpec`, `TestTakeWarmFallback`, `TestPlanUseLeasePointsKeysAtTheNode`. |
| S12 Ctrl-C leaks node | **partial** | `cmdPreview` and the looping `watch` use `signal.NotifyContext`. `watch -once` does not (new S7). |
| Nit: Packages never filled | fixed | `preview.go:88-96` `RecordPackages`, and `ruleNewPackages` is live. CORE.md contradicts this (N9). |
| Nit: event Attrs dropped | fixed | `proposal.go:291-293`, `attrsOf`. |
| Nit: unreadable status = success | partial | Fixed in the proposal path (`proposal.go:283-289`), not in the tx path (S1). |
| Nit: fork-artifact header | fixed | `note.go:185, 228-235`. |
| Nit: demo proposal that changes state | fixed | moul → power 1, validator power 60 → 1, live (`04-moul-power-1.md`). |
| Nit: README stale | **not fixed** | It is now stale in the opposite direction (blocker X2). |

---

## Part 2: findings

### Blockers

#### X1. A proposal that cannot be created gets a HIGH "FAILS" note with no fork caveat and no base height
`internal/preview/proposal.go:217-222` (early return) vs `:303` (caveat added only on the executed path); `internal/watch/output.go:57`.

- **Failure, recorded live:** `docs/live/2026-12-08/watch-proposal-21.md`. Mainnet's only ACTIVE proposal, #21 "Set the run_submitters allowlist", shows:
  - `**Result: FAILS** at height 0`;
  - a HIGH `fails` flag;
  - no "Fork artifacts" section;
  - "Fork base height not recorded", and therefore no stale-base warning.
- The real cause is the member swap. The body's allowlist names mainnet's proposer (manfred), not the fork's `fs1`, so the chain's own guard (`r/sys/params/run_submitters.gno:333`) refuses the proposal. On mainnet it would be created normally.
- A voter or judge reading the watcher output for the live proposal is told it fails. `06-watch.md` explains why, but the note does not.
- README's "every proposal note states this caveat" is false for this path.
- **Fix:**
  - Append `memberSwapCaveat` on the `pid == ""` path.
  - Take a "before" height (or `c.Height()`) so `Note.Height` and the watcher's base and lag lines are filled.
  - When the creation error names a `fs*` address or `member not found`, add a caveat line such as "creation failed on a fork-only precondition". Do not leave it as a bare HIGH `fails`.
  - Regression test: a `createVote` that fails still produces caveats and a height.

#### X2. README contradicts the shipped core and the live evidence
`README.md:5-8, 26-28, 31-33`.

- **Failure:** the first page a judge opens says the core "has not yet been run live against a node for `-tx`, `-msg-call`, `-warm` or non-dry `watch`", that warm is "not yet measured live", and that "a preview of an authority grant is not yet flagged (B1)".
- All three are false at HEAD: see `docs/live/2026-12-08/README.md`, `05-bench.md` (warm hit 4.17s) and `03-redteam-grant.md`.
- It also points readers to `docs/review-opus.md` for "open blockers". That file's status header (`review-opus.md:3-10`) still lists B1, B4, B5 and others as open.
- A judge cannot tell which document is true.
- **Fix:**
  - Rewrite the status block: the live runs table, the measured timings and the backtest headline with its false-alarm rate.
  - Mark `review-opus.md` as superseded by this file.
  - Keep "every proposal note states this caveat" only after X1 is fixed.

### Should-fix

#### S1. `-tx`/`-msg-call` of `ExecuteProposal`: the status correction runs after the rules
`internal/preview/tx.go:317-321, 357-375`.

- **Failure:** `-msg-call gno.land/r/gov/dao,ExecuteProposal,N` on a proposal that is still open. The call succeeds, `report.Build` runs `ruleFailed` while `Success=true`, and then `applyProposalStatus` flips it to FAILS.
- The note prints "Result: FAILS" with no `fails` flag, and the digest hashes flags that do not match the outcome.
- A page with no readable status, or a REPLACED page, falls through as success. The proposal path calls that "unknown" (`proposal.go:283-289`).
- **Fix:**
  - Compute the status before `Build`, as `ProposalCtx` does, and share one function between the two paths, including the REPLACED and unknown cases.
  - Test: the note must contain the `fails` flag.

#### S2. The digest still differs between honest publishers: local key addresses are hashed
`internal/report/digest.go:31-77` (`Balances: n.Balances`, page `Unified`, `Flags`).

- `data/` is gitignored (`.gitignore:1`), and `fs1..3` and `fsuser` are made with a random `gnokey add` (`scripts/standin_key.sh:40`; fork.sh reads whatever keys exist). Every publisher therefore has different addresses.
- **Failure:** the same halt proposal on two machines gives different digests. Local addresses reach the hash in several places:
  - the `chain:params` diff context line `vm:p:run_submitters = [..."g1aqtk8…"]` (`proposal-halt-height.md`);
  - the voter rows with an unexplained residual (−117,100 in `watch-proposal-17.md`, −39,100 in `redteam-grant-as-target.md`; probably the storage deposit);
  - the `fsuser` row in every `-tx` note;
  - the red-team realm path `gno.land/r/g1aqtk8…/docsfix`;
  - creation errors that print the proposer address (X1).
- The fork-local proposal id also enters through the page key `gno.land/r/gov/dao:31`, although `digest.go:16` says the title was dropped for exactly that reason. The promise being broken is `digest.go:9-11`.
- `gno/r/notes` "Agreement" therefore only works between publishers who share one keybase.
- **Fix:** either commit fixed public test mnemonics for `fs1..3`/`fsuser` and say so, or replace own-key addresses (the `Labels` map) with role names inside `digestOf` and normalise the proposal id. Test: the same note with different key addresses gives the same digest.

#### S3. The watcher's first run marks open (ACTIVE) proposals as done, so they are never previewed
`internal/watch/run.go:277-317`; `run_test.go:441-480` (`TestRunOnceSecondRunOnlyPreviewsNew` asserts that ACTIVE #21 is *not* previewed).

- **Failure:** start the watcher today without `-backfill`. #21, the one proposal still open for votes, is seeded as `done: true` and never gets a note. Only proposals created later are previewed.
- This is exactly the proposal a voter needs a note for.
- The first review's S9 fix asked to seed every existing id; that was done literally. `-backfill N` is today's workaround, but only if the operator knows to use it.
- **Fix:** seed only closed proposals (ACCEPTED, DENIED, EXECUTED). Leave ACTIVE ones unrecorded so the normal loop previews them. Flip the test.

#### S4. An empty first list read arms a full-history preview
`internal/watch/run.go:277-317` (with `ps` empty: nothing recorded, but `Seeded=true` at `:308` is saved).

- **Failure:** the first pass gets an empty or unparsable list page (a render change, or a node that answers with nothing). That pass seeds 0 proposals. The next pass treats all 22 as new and cold-previews them, about 25s each, which is the case S9 was meant to stop.
- **Fix:** do not mark the state seeded when `len(ps) == 0`; log it and retry the seed on the next pass.

#### S5. `fork.sh` takes no run lock and trusts whatever answers on 26657
`scripts/fork.sh:128, 143, 154`.

- **Failure:** build a base variant without new heights (for example the backtest Reproduce step, `fork.sh --base .cache/fork/base-backtest-live …`, where `LAST_H` = 1,910,636 per `.cache/fork/make_replay.log`) while `foresight watch` or a preview holds 26657.
  - The build node fails to bind.
  - `curl localhost:26657/status` answers from the *preview's* node at about 1,910,65x, which is above `LAST_H`, so both wait loops exit at once.
  - The script then stops its own (dead) unit, does `rm -rf "$BASE"` and moves an unfinished `node-build` dir into its place. Every later run on that base starts from a broken dir.
- `is-active` is only checked when curl *fails*.
- A `--refresh` that pulls newer heights is probably safe by luck: `LAST_H` is then above the preview node's height, the second loop keeps waiting, sees the dead unit and exits 1. Running `rm -rf "$BASE"` of the default base while a preview runs `cp -a` of it is still possible on a successful rebuild.
- The finding (B4) named `fork.sh` explicitly.
- **Fix:**
  - `exec 9>"$F/run.lock"; flock -w 300 9` as `preview.sh` does.
  - Before trusting the port, require `systemctl --user is-active "$UNIT"` and check that `/status` moniker matches a moniker written into `$D/config/config.toml`.

#### S6. The lock is per checkout, but the unit, port and moniker are per machine
`internal/fork/lock.go:70-75`, `internal/fork/node.go:46, 51-67, 256-259`.

- HANDOFF says helpers work in their own clones of foresight. Each clone has its own `.cache/fork/run.lock`, while every clone uses the unit `foresight-preview`, port 26657 and the moniker `foresight-preview`.
- **Failure:**
  1. Clone A is mid-preview.
  2. Clone B takes *its own* lock and runs `Reset`. Reset calls `Stop` (`systemctl --user stop foresight-preview`) before it copies anything, so A's node is killed even if B has no base at all. This part follows directly from the code.
  3. A's next RPC call most likely errors, and A's run fails. That is the likely outcome: a lost run, not a wrong note.
  4. A wrong note is possible but not shown: if B's node (same moniker, about 14s to come up) answers before A's next read, A's "after" snapshot reads B's fresh chain, because identity is only checked at start.
- **Fix:**
  - Put the lock in a machine-wide place keyed by port (for example `$XDG_RUNTIME_DIR/foresight-26657.lock`).
  - Add a per-run nonce to the moniker.
  - Re-check `/status` (moniker, and height not going backwards) before the "after" snapshot.

#### S7. `watch -once` is not cancellable: Ctrl-C leaves the node running
`cmd/foresight/main.go:657`.

- It uses `context.WithTimeout(context.Background(), time.Hour)`, so SIGINT takes Go's default exit, deferred cleanups do not run, and `foresight-preview` (about 2 GB) keeps running until the next `Reset`.
- `06-watch.md` used exactly this mode.
- CORE.md says "the watcher use[s] `signal.NotifyContext`".
- **Fix:** wrap the timeout context in `signal.NotifyContext`, as the loop path does at `:664`.

#### S8. `ExcludeFee` adds the fee to every denom of the address, and Before/After no longer match Change
`internal/report/note.go:191-214` (`if c.Address == addr` at `:198`).

- **Failure:** a proposal that pays `fs1` a realm token (`/gno.land/r/x:gold`). That row's Change becomes `+N+1000000`, a fee in ugnot added to a token row, and `fs1` may be reported with a token gain that never happened.
- On ugnot rows, After − Before still includes the fee, so the table's own columns disagree with Change. For example, `watch-proposal-17.md`: 999950691081 − 999951808181 = −1,117,100, while Change says −117,100.
- **Fix:**
  - Match `c.Denom == "ugnot"`.
  - Also adjust `After`, or label the column "Change (fee excluded)".
  - Name the residual so readers do not ask why executing cost 0.117 GNOT. It is probably the storage deposit for the new member row; unverified, because the recorded events in `.cache/watch-live2/proposal-17.json` have an empty type. `fork.Event.BytesDelta` is the place to read it.
- The fee footnote under the table does explain the gap in words, so this is a clarity issue on ugnot rows and a real bug on non-ugnot rows.

#### S9. An implementation swap is not flagged by itself
`internal/preview/proposal.go:275-279` (REPLACED counts as executed, no flag); `internal/rpc/rpc.go:101-117` (`govdao:impl` keeps only the type name).

- `dao.UpdateImpl` ignores an empty allowlist (`proxy.gno:171`), and `impl.NewUpgradeDaoImplRequest` stores `[impl/v0, realmPkg]` (`prop_requests.gno:59`).
- With today's mainnet allowlist `[impl/v0]` this helper always changes the allowlist text, so it is flagged. The gap needs an earlier grant.
- **Failure:** the allowlist is already `[impl/v0, X]` (after an earlier grant such as the red-team one), and a new upgrade proposal passes `realmPkg = X` with a fresh `*impl.GovDAO`.
  - The allowlist text and the concrete type are unchanged.
  - The only diff is the proposal page saying "not created by the current govDAO implementation", which is not sensitive.
  - The note is "succeeds" with **no flag**, although the DAO instance was swapped and every pending proposal was orphaned. The code it runs stays the same because the type is the same.
- **Fix:** status REPLACED, or an `UpdateImpl` event if one exists, raises HIGH "Replaces the GovDAO implementation". Test it with a fake page.

#### S10. Stale docs that contradict code or each other (one item; each is small)
- `docs/tx-preview.md:33-43` and the `scripts/standin_key.sh:18-20` header say `fork.sh` still needs the stand-in line. It has it (`fork.sh:99`).
- `docs/examples/README.md:22` says "Balanced delta 0 because the preview's own voting keys are filtered out". They are kept now (S6).
- `docs/CORE.md:122` (claims agent) says the new-packages rule and `Snapshot.Packages` were *removed*. The fix-report entry and the code say they are filled and live. This is a merge seam.
- `docs/HANDOFF.md:6-8` describes `t3/live-runs` as a branch off main; it is now merged into main.
- `docs/live/2026-12-08/06-watch.md`: the recorded command `watch -once -pages 1` ran before seeding was merged. Its log has no "seeded" field. On main the same command seeds 5 and previews 0; reproducing the run needs `-backfill 5`.
- **Fix:** edit each line; it takes about 10 minutes.

### Nits

- **N1.** `docs/live/2026-12-08/06-watch.md:23` calls #19 "a 2023 halt proposal". Nothing in the repo supports the year: the proposal was created at block 1,632,349 and no timestamp is recorded. Say "an earlier halt proposal (block 1,632,349)".
- **N2.** `internal/backtest/backtest.go:314`: `SkillPrecision = SkillTP/(SkillTP+FalsePos)` keeps the 313 artifact false alarms in the denominator, yet the doc labels it "artifacts as abstentions". The figure treated the same way on both sides is 155/(155+209) = 42.6%. The published 22.9% is conservative, so this is not an overclaim, but the label is wrong. In the same doc (`backtest-results.md:50`) the always-fail baseline is 775/1372 = 56.5%, not 56.6% (and 56.8% over the 1365 judged).
- **N3.** `internal/preview/preview.go:150`: `missingPage` matches any error containing "not found". A realm Render that panics with "member not found" in the "after" snapshot is recorded as the page disappearing, not as a render failure. A sensitive page still flags, but the kind is wrong. Anchor the match on "package not found".
- **N4.** `internal/report/rules.go:122`: the `set` event matches any realm. A realm emitting `chain.Emit("set", …)` gets HIGH "Sets a chain parameter". Require `e.PkgPath == "gno.land/r/sys/params"`.
- **N5.** `rules.go:251`: an ordinary NFT "token 2 owner g1…" line still yields Medium `new-authority` "New owner entry". This is acceptable after S3, but consider Info outside sensitive realms.
- **N6.** The executor's residual on `fs1` (−117,100 and −39,100 ugnot, probably the storage deposit) is printed with no explanation. See S8.
- **N7.** `docs/live/2026-12-08/05-bench.txt:9-17`: the script's "Reading the numbers" text still says cold is ~28-31s and the node takes 21-24s to come up. The table above it measured 21.8-22.2s and 13.9-14.2s. Update `scripts/bench_preview.sh`'s help text.
- **N8.** `internal/warm/warm.go:441-447`: `BaseID` is read *after* the node starts. A `fork.sh --refresh` between the copy and the start tags an old-base node with the new id. Read it before the copy.
- **N9.** CORE.md log entries contradict each other about the new-packages rule (see S10). Keep the log append-only, but add a one-line correction.
- **N10.** The raw predictions behind the backtest (`data/backtest/*.live.preds.jsonl`) are under the gitignored `data/`. A judge cannot re-run the scorer from the repo. Commit the two prediction files (a few MB) or say they are local only.
- **N11.** `docs/idea.md` promises "every change can link to the exact Go line that caused it", and a demo that reports "cannot allocate dao.VoteRequest in a run realm". Neither is implemented or recorded. Trim the claims, or mark them as plans, before a judge reads them.
- **N12.** The watcher's "Fork base" is `Note.Height`, the height of the "before" snapshot. On a warm node, or after create and vote, this is several blocks past the actual base (1,910,654-655 vs a 1,910,636 replay). It is labelled "base". Call it "fork height".
- **N13.** `internal/backtest/backtest.go:375-378` sorts the per-class rows only by `Total`, over a map. Rows with equal totals print in random order, so the recorded output is the same set of rows but not byte-for-byte reproducible (seen when re-running the scorer). Fix: tie-break by class name.

---

## Part 3: claims checked against code and recordings

These held up:
- `docs/backtest-results.md`: every number in the matrix and every class row matches the recorded scorer output, and the scorer reproduces the same rows offline (order of tied rows varies, see N13).
- `docs/redteam-result.md`: matches `redteam-grant-as-target.md`, including the `govdao:allowed` diff and the "reverts, not denied" wording.
- The live notes in `docs/live/2026-12-08/`:
  - halt: 2 HIGH flags, with the height and minimum version;
  - moul: 60 → 1;
  - `-tx`: `fsuser` funded with 100 GNOT; send is −1,001,361, which is 1 GNOT plus a 1,361 ugnot fee, consistent with `send.json`'s `gas_fee`.
- `05-bench.md` timings: they match `05-bench.txt`.

The overclaims a judge could catch are X1 (watch-proposal-21 presented as a failure without a caveat), X2 (README), S2 (the "publishers agree" digest promise in `digest.go:9-12` and `gno/r/notes`), N1 (unsupported "2023") and N11 (idea.md). Everything else in the docs is either accurate or errs conservative.

---

## Verdict

The core is close but **not quite ready for the UI phase**: every first-round blocker is fixed or reduced to a narrow residual, the live runs exist and match the code, the backtest numbers reproduce offline, and `go vet` / `go test -race` pass uncached, but two small blockers remain. X1: a creation-failure note must carry the fork caveat and a height, because today the only live ACTIVE proposal (#21) reads as a HIGH "FAILS" with nothing explaining it. X2: the README and the `review-opus.md` status header must describe the core as it is. Fix S1, S3, S7 and S8 in the same pass, since each is a few lines with a test and each changes what a note or the watcher says; S2, S5, S6, S9 and S10 can follow before the on-chain notes or the demo. Once X1 and X2 are fixed and confirmed by their regression tests, move to UI without a third review round (Rule 8).

---

## Fix status (branch `t3/fix-review-2`, 2026-12-08)

Every finding below is fixed on `t3/fix-review-2`; none is a won't-fix. Code
changes have regression tests, and the full gate (`gofmt -l`, `go vet ./...`,
`go test -race ./...`, `scripts/test-all.sh`) ran before every commit. Nothing
was pushed, no mainnet transaction was sent, and no node was left running. The
two blocker fixes are confirmed live: `docs/live/2026-12-08/fix-proposal-21.md`
(X1) and `docs/live/2026-12-08/fix-proposal-17-fee.md` (S8).

| Finding | Status | Commit / evidence |
|---|---|---|
| **X1** creation failure had no caveat or height | **fixed** | `c161123`. The `pid == ""` path takes `c.Height()`, carries `memberSwapCaveat`, adds a fork-only-creation caveat when the error names a local key, a removed member or `run_submitters`, and stays a HIGH `fails` flag. Tests `TestProposalCreationFails`, `TestProposalCreationFailsOnForkPrecondition`, `TestForkOnlyCreationFailure`; live note `fix-proposal-21.md` (height 1910651, both caveats; committed in `747de4a`). |
| **X2** README contradicted HEAD | **fixed** | `c161123`. README leads with the live-run table, measured 21.8-22.2 s cold / 4.17 s warm and the 53.8% / 88.5% / 8.6% backtest headline; `docs/review-opus.md` is marked superseded by this file. |
| **S1** tx status correction ran after the rules | **fixed** | `1409219`. One `proposalStatusOutcome` decides ACCEPTED/DENIED/OPEN/REPLACED/unknown for both paths, and the tx path calls it before `report.Build`. Tests: fails flag, markdown, unreadable page. |
| **S2** digest hashed local key addresses | **fixed** | `af09f21`. Labelled addresses are replaced by their role labels in the error, flags, balances and page diffs, and a fork-local proposal id in a page key becomes `gno.land/r/gov/dao:<proposal>`. Test: same note from two keybases hashes the same; unlabelled addresses still count. |
| **S3** first run seeded ACTIVE proposals | **fixed** | `93c7d11`. Only ACCEPTED/DENIED/EXECUTED are seeded; ACTIVE (and any unreadable status) goes through the normal loop. Tests flipped, plus a backfill test. |
| **S4** empty first list armed a full-history preview | **fixed** | `93c7d11`. An empty list read logs and returns without setting `Seeded`; the next pass retries. Test `TestRunOnceEmptyFirstListDoesNotSeed`. |
| **S5** `fork.sh` took no lock and trusted any node | **fixed** | `9592170`. The whole build holds the machine-wide port lock, writes its own moniker into the build config, and accepts a `/status` height only while the unit is active and the moniker matches. |
| **S6** lock per checkout, shared unit/port/moniker | **fixed** | `9592170`. Lock path is `MachineLockPath(port)` (`$XDG_RUNTIME_DIR/foresight-<port>.lock`, uid fallback), shared with the shell scripts; cold runs and warm slots use `<unit>-<nonce>` monikers (warm records it in `slot.json`, layout v2); `CheckOwn` re-checks moniker and height before the after snapshot in both preview paths. Tests in `internal/fork` and `internal/warm`. |
| **S7** `watch -once` not cancellable | **fixed** | `7fa6f60`. `watchOnceContext` wraps the hour timeout in `signal.NotifyContext`; test sends SIGINT and waits for cancellation. |
| **S8** `ExcludeFee` hit every denom; columns disagreed | **fixed** | `47a0bfd`. Only the ugnot row is adjusted, the Change column is labelled `Change (fee excluded)`, and a line names the residual as the storage deposit. Test with a token row for the same address; live re-record `fix-proposal-17-fee.md` (committed in `747de4a`). |
| **S9** implementation swap unflagged | **fixed** | `67399aa`. A REPLACED page adds `report.ImplReplacedEvent` before the rules; `ruleImplReplaced` raises HIGH "Replaces the GovDAO implementation". Tests: swap with no visible diff, the upgrade fixture, the `-tx` path, the rule. |
| **S10** five stale doc lines | **fixed** | `62ddcab` and `747de4a`. `tx-preview.md`/`standin_key.sh` say `fork.sh` already funds `fsuser`; the examples README says own keys are kept and labelled; `CORE.md` has a correction (N9); `HANDOFF.md` is rewritten for this branch; `06-watch.md` says the recording predates seeding and needs `-backfill 5`. |
| **N1** unsupported "2023" | **fixed** | `62ddcab`. "an earlier halt proposal (block 1,632,349)". |
| **N2** skill-only label and 56.6% | **fixed** | `e68d7b8` (scorer label), `62ddcab` (doc). The label says the artifact false alarms stay in the denominator; the fair figure 155/364 (42.6%) is published beside 22.9%; the always-fail baseline is 56.5% (775/1372) or 56.8% judged. |
| **N3** `missingPage` matched any "not found" | **fixed** | `e68d7b8`. Anchored on "package not found"; a render that says "member not found" is a real error. Test added. |
| **N4** `set` event from any realm | **fixed** | `e68d7b8`. The event must come from `gno.land/r/sys/params`; test with a foreign emitter. |
| **N5** NFT owner line was Medium | **fixed** | `e68d7b8`. An authority word outside a sensitive realm is Info; sensitive pages stay HIGH. Test renamed and updated. |
| **N6** unexplained executor residual | **fixed** | `47a0bfd`. Named as the chain's storage deposit under the balance table; confirmed live at −117,100 with the same balances. |
| **N7** bench help text stale | **fixed** | `e68d7b8`, `62ddcab`. `bench_preview.sh` and the recorded `05-bench.txt` tail use the measured 21.8-22.2 s / 13.9-14.2 s / 4.17 s. |
| **N8** warm `BaseID` read after start | **fixed** | `e68d7b8`. Read before the copy; a refresh during Start leaves the old id, and `slotReady` refills. Test `TestRefillTagsTheBaseItCopied`. |
| **N9** CORE.md new-packages contradiction | **fixed** | `62ddcab`. Log kept append-only; a dated one-line correction says the rule and `Snapshot.Packages` are live. |
| **N10** predictions under ignored `data/` | **fixed** | `62ddcab`. `data/corpus/failed.jsonl`, `data/corpus/succeeded.jsonl` and the four live prediction/skip files are committed (tracked despite the `data/` ignore), so `foresight backtest` reproduces the recorded result offline; `07-backtest.txt` was regenerated deterministically and the numbers are unchanged. |
| **N11** idea.md overclaims | **fixed** | `62ddcab`. The Go-line link and the demo are marked as plans; the recorded demonstrations are named. |
| **N12** "Fork base" was the before height | **fixed** | `e68d7b8`. Markdown says `Fork height`; the JSON key stays `base_height` for recorded files, with a comment. |
| **N13** tied per-class rows unordered | **fixed** | `e68d7b8`. Tie-break by class name; `TestPerClassTieBreakIsByName` runs the renderer 20 times. The scorer is now byte-for-byte reproducible. |
