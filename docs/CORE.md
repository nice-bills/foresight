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

### 2026-12-07 (test sub-agent)
- Bugs found and fixed, each with a regression test. **fork/gnokey:** success detection scanned for "OK!" anywhere, so a failed tx whose error text contains it parsed as OK (now anchored on gnokey's `OK!` + `GAS WANTED:` marker pair, and the tx printout is kept intact); an empty first `Data:` line fell through to the last stack-trace frame as the error (now uses the next real Data line or says it could not read one); CRLF output broke markers; a missing gnokey binary was reported as a transaction failing with no reason (now a harness error). **preview/proposal:** the "executed?" guard read `Status: X`, which the proposal page never prints (it prints `PROPOSAL HAS BEEN ACCEPTED` / `PROPOSAL HAS BEEN DENIED` / `Proposal is open for votes`), so an `ExecuteProposal` that returned false was reported as a clean no-op success; a denied proposal's `REASON:` line is now carried into the note; a vote that failed for any reason other than "already voted" used to be logged and ignored (the note then showed a proposal that could not execute), now it aborts the preview; the fixed 2.5s sleep now waits for a block after the execution height first; setup packages' pages are snapshotted (the executor may live there); a validators RPC failure is a snapshot error instead of an error string that would diff as a HIGH validator change; missing pages also cover "unknown package"/"no such package"/"unknown import path". **report:** a removed member was never named (new `member-removed` rule); a moved/reworded member row was reported as a new member/authority (new-address check); the treasury page was not watched, so a coin move below the large-outflow threshold was invisible (now in `touch.Always`); `large <= 0` made the outflow rule meaningless (now off); page text could close the note's ```diff fence and inject markdown (escaped + lines clipped); CRLF-only pages counted as changes. **rpc:** an empty `ResponseBase.Error` string was treated as an error; realm-issued denoms (`5/gno.land/...:gold`) lost their leading slash.
- Coverage `internal/preview` 22.4% → 91.7% (`proposal.go` 93% for `Proposal`), `internal/fork` 24.1% → 81.4%, with fake Node/Keys/chain tests; also `internal/report` 95.1%, `internal/rpc` 82.1%, `internal/touch` 98.6%.
- Golden test: `internal/report/testdata/golden/<case>/` holds recorded before/after snapshots (the three `docs/examples` notes plus the red-team member add, a member removal and a treasury payment); `go test ./internal/report -update` rewrites `golden.md`.
- `go test -race ./...`, `go vet ./...`, `gofmt -l` clean. No node started; no push.

### 2026-12-07 (any-tx sub-agent)
- `foresight preview -tx <file|->` and `-msg-call pkgpath,func[,args...] [-send coins]`: one unsigned `std.Tx` (`MsgCall`, `MsgRun`, `MsgSend`; a tx-exports line wrapped in `{"tx":...}` also parses) runs on the fresh fork and gets the same note as a proposal. `internal/preview/tx.go` rewrites each message's sender (`caller` / `from_address`) to the local key, then uses `gnokey sign` + `gnokey broadcast` instead of `maketx`, so a multi-message transaction runs as one transaction and the file's own fee is the fee the chain sees. Unsupported types (`MsgAddPkg`, unknown `@type`) are refused before the node starts.
- The substitution is explicit, not silent: `report.Note.Labels` marks the stand-in address as `you (fs1)` in the balance table, and every such note says above the fiscal note that the fork signed as a stand-in and that its balance change is what the reader's account would see. `internal/rpc.Account` reads `account_number`/`sequence` from `auth/accounts` because both are signed over.
- Gas and fee are kept exactly as the file carries them. The fork replays the chain's block gas price (1 ugnot per 1000 gas, the genesis `initial_gasprice`; every real fee in the examples confirms the ratio), and CheckTx compares the fee against `gas_wanted`, so raising the limit alone would be rejected as underpaid and raising the fee would overstate what the signer loses. A transaction that carries no fee at all, and `-msg-call` (which has no file), get 20,000,000 gas and 20,000 ugnot, a ceiling that covers an ordinary call and stays at that gas price; `-gas-wanted` / `-gas-fee` override it. `gnokey broadcast` skips the simulation pass, so gas used in the note is what the chain measured.
- `testdata/txs/`: 3 real unsigned mainnet txs from `data/tx-exports` (reaper `Post`, wugnot `Deposit` sending 1 GNOT, a 1 GNOT `MsgSend`), provenance in its README. Unit tests fake the node, the keybase and the state effect. The one live piece that costs nothing was exercised: `gnokey sign` on the rewritten reaper example, with a throw-away chain id, parsed the JSON and produced a signature (file deleted, never broadcast). No live run in this pass because the only fork was owned by another agent.
- Limits: no `MsgAddPkg` preview, no multisig/session signers (the stand-in key signs, so authority checks see `fs1`, not the multisig), and messages naming different senders are all rewritten to one signer. To verify live when the fork is free: the three `testdata/txs` files plus the `-msg-call` form; reaper/wugnot should show a page diff, the send two balance rows and no pages.

### 2026-12-07 (warm-preview agent)
- Measured where the 21-24s preview "node up" goes: 11-17s is gno app/node init before the RPC listens (CPU-bound; 30.9s CPU / 2G peak from systemd), and ~1-5s is consensus start-up (`StartTime = Commit(now)` with `CommitTime` zero). Ruled out by measurement: genesis walk 0.3s, bptree store load <1ms, disk 0.2s.
- Found no rollback in gno/tm2 (`LoadVersionForOverwriting` unsupported, no rewind of blockstore/state/WAL/privval), so a warm node cannot be rewound per preview.
- Done and tested: `internal/warm` pool (flock-per-slot leases, detached `foresight warm refill` under `foresight-warm-<n>`, per-slot ports 26667+, fallback to cold), `foresight preview -warm` (default off), `-fast-blocks` for the cold path, `fork.PatchConfig` (`skip_timeout_commit`, 100ms commit/propose, 1s idle-block interval), `scripts/bench_preview.sh`, `docs/fast-preview.md`.
- Not run here: starting a node, `foresight-preview`, or the bench (another agent owned the only running node). Expected warm hit ~3.5-5s; the 2.5s validator-update sleep is the fixed remainder.

### 2026-12-07 (watch agent)
- Done and tested: `foresight watch` (poll mainnet, persist seen ids, find the creating tx, extract its MsgRun body, hand it to a `Previewer` interface whose real impl is `preview.Runner.Proposal`; `-once` and `-dry`).
- Transaction discovery: tx-indexer GraphQL for GovDAO bodies filtered to `CreateProposal`, confirmed against `block_results` `ProposalCreated{id}`; bounded block scan when the indexer lags. `internal/rpc.BlockEvents` added.
- Verified live read-only: dry pass found #0–#21 and extracted all 22 bodies; #10 and #21 are fixtures in `testdata/watch/`. Details: `docs/watcher.md`.


### 2026-12-07 (backtest-results sub-agent)
- Built the backtest fork base: slim replay plus every corpus signer that mainnet's genesis does not have (`scripts/corpus_signers.py` → `gentrim -extra-balances`; 58 addresses, 1e12 ugnot, the same top-up `make_replay --slim` uses). This removes the `unknown address error` class: all 105 of the first slice are predicted (69/105 before), 775/778 overall.
- `gentrim -keep-all-balances` (3.26M genesis balances) was built and measured, not used: 321 MB genesis, InitChain 5m20s, node RSS 5.3 GB, RPC stopped answering under memory pressure on this 10 GB box. `gentrim` now also refuses a second balance line for an address: a duplicate undid the top-up and made 98 replayed txs fail with `insufficient funds`.
- `scripts/fork.sh` takes `--base`, `--genesis`, `--unit`, `--keep-balances`, `--extra-balances`, and writes a per-variant build log; the default `.cache/fork/base` is untouched (preview keeps using it). New `scripts/predict-run.sh`: one node from a chosen base, predict both corpora resumably, print both tables, node down.
- Full run (base replayed through 1,910,636, head 1,910,654): 775/778 predicted; exactly right 52/775 (6.7%); right outcome 608/775 (78.5%); every "will fail" call right (608/608), 167 said pass but failed, 0 said fail but passed. Skips: `code-bearing` 1, `session` 1, `pre-execution` 1 (vesting account: 5,241 ugnot at genesis vs 72,208 at head, fee 181,470). 49 s failed + 2 s govdao, node up 20 s. Write-up: `docs/backtest-results.md`.
- `internal/backtest`: `Result.UnmarshalJSON` reads `govdao.jsonl` (`tx_hash` + nested `result`) so both corpora score with one command (govdao: 1/48 exact, 21 `code-bearing` skips — T1 is swapped and proposals 1–30 are already executed at head). Class normalisation strips digits inside words, so the 36 bid txs are one class, not 36.
- `scripts/test-all.sh` passes.

### 2026-12-08 (core-review fix sub-agent)
- Fixed the report/core findings from `docs/review-opus.md`, each with a regression test. **B1:** every preview snapshots `chain:params` (11 keys: halt height/version, pkg approvers, run submitters, storage price, fee collector, unrestricted addrs, restricted denoms, valoper fees), `govdao:allowed` (qeval `AllowedDAOs()`) and `govdao:impl` (concrete type only). New `ruleAuthorityEvents` is HIGH on `set_halt` (naming the height and minimum version), `set` (naming the key), `ParamDelegate*` and `SetRunSubmitters`, so a halt or authority grant is flagged even with no page diff. The parameter keys and the qeval shape were verified read-only against rpc.gno.land; no node was started. New fixtures `testdata/proposals/h_halt_height.gno` and `h_grant_dao_authority.gno` (no recorded note: no node in this pass).
- **S1:** a render failure is retried once and then fails the snapshot; error text is never recorded as page text. A pseudo-page has no missing state, so even a "not found" error fails the run instead of reading as an empty list. **S2:** `normalizePage` strips "height N" only when N is within 3 blocks of that snapshot's own height; real halt/unlock/vesting heights survive. **S3:** member words match whole words only ("frontier", "remember", "co-owner" no longer hit); sensitive pages stay HIGH, ordinary pages are Medium. **S4:** `Digest` hashes outcome, first error line, flags, page key/kind/counts/normalized diff and balances, and excludes title, height, gas, labels, events and touched realms; the covered set is documented on the method. **S10:** a test enforces that every sensitive prefix has a page or pseudo-page in `touch.Always`; `r/sys/users`, `r/sys/names`, `r/gov/dao/impl/v0` and both validator realms are watched.
- Nits: `Snapshot.Packages` is filled from `Plan.Pkgs`/setup packages and `ruleNewPackages` is exercised; event attributes reach the report; an executed proposal with an unreadable status is "unknown", not success; "Realms touched" says what it means; every note now says its tiers, YES percentages and validator powers are the fork copy's.
- `go vet ./...`, `go test -race ./...`, `gofmt -l` clean. Commits on `t3/fix-report`, not pushed.

- Fixed from `docs/review-opus.md`, each with a regression test; no node was started (offline fakes, as the review did).
- **B4** (`internal/fork/node.go`, `internal/fork/lock.go`, `internal/preview/ctx.go`): a cold run holds a kernel flock on `.cache/fork/run.lock` from before `Reset` to after the last read (`preview.Runner.ProposalCtx`, `TxRunner.TxCtx`; `scripts/preview.sh` and `scripts/predict-run.sh` take the same file with `flock`). `Node.Start` now refuses a port that already answers, writes a per-unit moniker into the working copy's `config.toml`, and only returns when `/status` reports that moniker AND the unit is active AND its `MainPID` runs with this node's `-data-dir`. Before: a leftover node on 26657 made `Start` return nil and the note describe another chain.
- **S8** (`internal/warm`): a `Ready` slot is probed before hand-out — `/status` must answer as the slot's moniker, and `Meta.Base` must match the current base identity (base dir mtime), so an OOM-killed idle node or a node started before `fork.sh --refresh` is stopped and refilled instead of leased.
- **S12**: `ProposalCtx`/`TxCtx` take a context; `cmdPreview` and the watcher use `signal.NotifyContext`, `context.AfterFunc` stops the node this run started, and a failed `Start` now stops the unit it may have launched (the old code leaked a half-started 2GB node).
- **S11** (`cmd/foresight`): mode/warm/fast/setup selection moved into `planPreview`, warm lease selection into `takeWarm` (with fallback and context), `previewPlan.useLease` wires gnokey's remote to the leased node. `cmd/foresight` has tests now (no test files before).
- **S7** (`internal/preview/tx.go`): `-tx`/`-msg-call` snapshot the proposal scope (`chain:validators`, the member-store members page, the executed proposal's page), wait for the block after the tx, read the proposal status after `ExecuteProposal`, and accept `-warm` and `-fast-blocks`; `Timings.TxString` says "warm node".
- **S6** (`internal/touch`, `internal/preview/proposal.go`, `internal/report/note.go`): g1 literals in a touched body or a `MsgCall` argument join the snapshot plan (treasury recipients), the preview's own keys are kept and labelled `preview key fsN (role)`, and `Note.ExcludeFee` removes the 1 GNOT replay fee from the executor's change (a fee-only row disappears).
- **B5** (`scripts/standin_key.sh`, `docs/tx-preview.md`): the `-tx` stand-in is now `fsuser`, an ordinary local key in `data/local/keys`, not a GovDAO member and not in `run_submitters`; the script prints/creates its `gentrim -extra-balances` line (100 GNOT). The note says in words what the stand-in is not (old wording promised "what your account would see"). The current base predates the key, so `-tx` notes say it is unfunded until `fork.sh --refresh`; see `docs/tx-preview.md` for the one line `fork.sh` needs.
- `go vet ./...` and `go test ./...` pass; gofmt clean. No live preview was run (the shared cold node and the base are other agents' / this box's, and the task forbade starting a node).
### 2026-12-08 (claims sub-agent)

- **B2 (backtest claims).** `scripts/success_control.py` builds
  `data/corpus/succeeded.jsonl`: 594 successful mainnet txs in 46 of 55 strata,
  matching `failed.jsonl` by message-type tuple, first realm and height bands,
  via the read-only tx-indexer (9 strata have no successful match). `backtest.Compare` now reports a will-fail
  confusion matrix (precision, recall, false-alarm rate) and marks errors the
  fork creates by construction (`deadline-passed-at-head`,
  `realm-state-not-replayed`, `govdao-member-swap`) as abstentions instead of
  skill. Unit tests cover the classifier, matrix, artifact exclusion and the
  empty-corpus case. `docs/backtest-results.md` rewritten: the defensible
  headline is 49/775 exactly right (6.3%) on the archived predictions; 453 of
  608 "right outcome" are artifacts, leaving 155 judged (49 exact, 31.6%).
  Precision and the false-alarm rate are explicitly pending a control run;
  exact rerun commands are in the doc. No node was started.
- **B3 (red team).** `docs/redteam-result.md` and `testdata/redteam/README.md`
  rewritten: the disguised proposal reverts on today's chain (the
  `ExecuteProposal` tx panics; it is not a GovDAO `DENIED` vote); the old
  "succeeds" run required an authority-granting upgrade, which is itself the
  attack and runs before the "before" snapshot. The right demo is to preview
  that grant as the target; the B1 gap (`AllowedDAOs` not snapshotted) is
  stated, so no false flag claim is made.
- **S5 (member swap).** Every proposal note now carries a "Fork artifacts"
  section: T1 is local keys, a proposal naming a real member can fail with
  `member not found`, and tier powers / YES% are fork values.
- **S9 (watcher staleness).** Watcher reports record the fork height (the before snapshot's),
  mainnet head and lag; markdown prints them and warns above
  `StaleAfterBlocks` (1,000). A mainnet height read failure is logged and the
  pass continues. Unit tests for the heights, the warning and the offline path.
- **Nits.** An unreadable proposal page after execution is now "unknown", not
  success; the dead new-packages line/rule and never-filled
  `Snapshot.Packages` are removed; the note's realm line says it comes from
  events (or imports when there are none); README and example-note caveats
  updated.
- **Correction (2026-12-08, review round 2).** The new-packages rule and
  `Snapshot.Packages` are *not* removed in the merged code: `RecordPackages`
  fills `Packages` from `Plan.Pkgs` and setup packages, and `ruleNewPackages`
  is live (see the core-review fix entry above). That sentence described an
  intermediate worktree, not main.
- `go vet ./...` and `go test -race ./...` pass. `scripts/fork.sh` and
  `scripts/predict-run.sh` untouched; no push.

### 2026-12-08 (live-runs agent)
- Live runs on `.cache/fork/base`, one node at a time, all notes under
  `docs/live/2026-12-08/`: 4 `-tx`/`-msg-call` notes (all succeed, fsuser
  funded with 100 GNOT); both B1 fixtures (halt: 2 HIGH incl. the height and
  min version; grant: HIGH on `govdao:allowed`); the red-team grant as target
  (HIGH, diff names the docsfix realm); moul -> power 1 (validator 60 -> 1,
  2 HIGH); bench (cold 21.8-22.2s, warm hit 4.17s); `watch -once` not dry (5/5
  previewed, 2m19s, no mainnet write); backtest with the control corpus
  (precision 53.80%, false-alarm 88.5%, exact 8.6%; `docs/backtest-results.md`).
  The corpus is 56.77% failures, so always-say-fail scores 56.77% and the same
  recall/false-alarm rate is 0.19% precision at mainnet's real 0.22% rate.
- Bugs fixed with regression tests: a watched package that declares no `Render`
  failed the whole preview (the JSON-RPC error is the amino type name); an
  implementation-upgrade proposal was read as an unknown failure because the
  new DAO renders "not created by the current govDAO implementation" instead
  of ACCEPTED (now status REPLACED, executed); RPC errors took the first line
  of gno's `%#v` dump (`--= Error =--`) instead of the message-trace line, so
  "package not found" never reached `missingPage`.

### 2026-12-09 (e2e + red-team sub-agent)
- `testdata/redteam/` is now a scored corpus of 14 attacks: authority grants
  (two realms and a real mainnet realm via a blank import), a disguised DAO
  implementation swap, halt and halt-cancel, run_submitters delegation and
  replacement, fee collector, storage price, package approvers, a T1 member
  removal, the original docs-link member add, and a treasury drain split into
  four 0.2 GNOT payments. Each has a `.severity` file with `HIGH` and the
  evidence the note must contain; `cmd/foresight/redteam_test.go` enforces the
  pairing and a floor of ten.
- `scripts/e2e.sh` builds `bin/foresight`, takes the machine-wide
  `.cache/fork/heavy.lock`, and runs 56 content assertions on the real binary
  and a real local fork: 5 proposal fixtures (digest stable across two runs),
  all 14 attacks, 3 `-tx` files and `-msg-call`, warm up/hit/refill/down with
  warm hit 3.7-4.0s vs 21.6s cold and the same digest as cold, watch
  `-dry`/`-once` seeding and `-backfill 1`, predict on three corpus txs, and
  the five failure drills. Result: **56/56**, `docs/e2e-results.md`.
- Product bug found and fixed with a unit test: a proposal whose executor lives
  in a deployed setup realm can pay an address that appears only in that
  realm's source, so the recipient's balance row was missing from the note
  (the treasury drain showed only the treasury losing coins). `setupAddresses`
  reads the deployed non-test source into the snapshot plan.
- Harness bugs found by the same run: the treasury funding send had no password
  line and too little gas; the watch summary indexed the state map by a number
  (keys are strings). All fixed in the script; no product behaviour changed.
- `go vet ./...`, `go test -race -p 2 ./...`, `scripts/test-all.sh` pass; no
  node left running; branch `t3/e2e`, nothing pushed.
