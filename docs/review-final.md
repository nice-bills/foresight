# Final pre-submission review

Reviewed `90c6d08..main` at `1d995b1` and the replay-accuracy diff `main...1c3d50f`. The following are ranked by submission impact. No code was changed.

## Findings

### Blocker — Mainnet deployment is still missing

**Files:** [submission/form-answers.md:42](/home/bills/code/foresight/submission/form-answers.md:42), [submission/form-answers.md:94](/home/bills/code/foresight/submission/form-answers.md:94), [docs/rejection-checklist.md:7](/home/bills/code/foresight/docs/rejection-checklist.md:7)

**Failure scenario:** The submission answers still have `TODO` for the mainnet URL and path. The project’s checklist says mainnet deployment with the same key is required, and the owner’s review brief says funds are pending. Submitting before this is completed risks rejection under the updated mainnet requirement.

**Fix:** Deploy both packages and the notes realm on mainnet with the required key once funded, verify the realm page, then replace both TODO fields and the mainnet status in the pack. Do not claim a mainnet deployment before it is verified. The [organizer update](https://teapaw.org/CosmosEcosystem/reposts) also reports the same-key mainnet requirement.

### Blocker — Required demo video has no submission link

**Files:** [submission/form-answers.md:33](/home/bills/code/foresight/submission/form-answers.md:33), [submission/submission-description.md:30](/home/bills/code/foresight/submission/submission-description.md:30)

**Failure scenario:** The form answer is still `TODO: unlisted YouTube link`; the description also has a TODO. The MP4 exists locally at `video/out/foresight-demo.mp4`, but judges cannot view it from the public repo or submission field.

**Fix:** Upload the finished demo and put the working URL in both submission fields and the README before submitting.

### High — Public GitHub main is behind the reviewed submission

**Files:** [submission/form-answers.md:26](/home/bills/code/foresight/submission/form-answers.md:26), [submission/form-answers.md:31](/home/bills/code/foresight/submission/form-answers.md:31)

**Failure scenario:** Local `main` is `1d995b1`, one commit ahead of `origin/main` (`3f63957`); `video/v2/` and other video files are also untracked. The public repository currently shows the older README, which says the testnet realm is still waiting for approval and not live. A judge following the repo link will not see the reviewed state or current deployment proof. The public GitHub page confirms the repo is public and still serves that older README: [github.com/nice-bills/foresight](https://github.com/nice-bills/foresight).

**Fix:** Publish the final reviewed commit and any required tracked submission assets, then verify the public README and repo contents match the submission. The form’s “3 local commits ahead” note is stale; update it to the actual final state.

### High — Submission form contradicts itself about live testnet notes

**Files:** [submission/form-answers.md:97](/home/bills/code/foresight/submission/form-answers.md:97), [submission/form-answers.md:104](/home/bills/code/foresight/submission/form-answers.md:104)

**Failure scenario:** The same Details block says two notes were posted on 2026-12-14, then says “The notes realm holds no notes yet.” That makes the submission look unverified and undercuts its strongest Gno proof.

**Fix:** Remove or update the stale sentence to say the realm is live with two notes, and re-check all status statements in the copy-ready block against [docs/deployments.md](/home/bills/code/foresight/docs/deployments.md:40).

### Medium — MCP accepts transaction and proposal paths outside the checkout

**Files:** [internal/mcpserver/server.go:265](/home/bills/code/foresight/internal/mcpserver/server.go:265), [internal/mcpserver/server.go:349](/home/bills/code/foresight/internal/mcpserver/server.go:349), [internal/mcpserver/server.go:507](/home/bills/code/foresight/internal/mcpserver/server.go:507)

**Failure scenario:** `resolve` returns absolute paths unchanged and joins relative paths without checking containment or symlinks. An agent can ask the MCP process to open any readable local file as `proposal_file` or `tx_file`, outside the documented checkout boundary.

**Fix:** Resolve symlinks and reject paths whose canonical path is outside the configured root, or make out-of-root access an explicit opt-in. Apply the same check to both tools before `Stat`/`ReadFile`.

### Medium — Publish can store a different network from the chain it sends to

**Files:** [cmd/foresight/publish.go:45](/home/bills/code/foresight/cmd/foresight/publish.go:45), [cmd/foresight/publish.go:47](/home/bills/code/foresight/cmd/foresight/publish.go:47), [cmd/foresight/publish.go:124](/home/bills/code/foresight/cmd/foresight/publish.go:124)

**Failure scenario:** `-network` is note metadata, while `-chainid` and `-remote` independently choose the signing and broadcast target. For example, `-network onyx-1 -chainid gnoland-1 -remote https://rpc.gno.land` can publish to mainnet a note that claims it describes Onyx. The defaults also permit `-network gnoland-1` while still targeting Onyx.

**Fix:** Derive the recorded network from the chain ID or validate a supported `(network, chain ID, RPC)` tuple and refuse mismatches before signing.

### Medium — Fresh-clone README build command fails when `bin/` is absent

**Files:** [README.md:142](/home/bills/code/foresight/README.md:142), [.gitignore:2](/home/bills/code/foresight/.gitignore:2), [docs/rebuild-cache.md:24](/home/bills/code/foresight/docs/rebuild-cache.md:24)

**Failure scenario:** `bin/` is ignored and contains no tracked files, so a fresh clone has no `bin/` directory. Running the README’s `go build -o bin/foresight ...` then fails because the output directory does not exist. The rebuild guide says binaries are shipped separately but does not provide a checked-in binary or download step.

**Fix:** Create `bin/` in the documented build command (`mkdir -p bin`) and make the rebuild guide explain how a clean user obtains/builds all required Gno binaries without author-specific paths.

## Review checks

- `go vet ./...` and `go test ./...` passed using the installed Go 1.25.14 binary; `python3 scripts/test_judge.py` passed all six checks.
- The Onyx notes page returned HTTP 200 during review. The public GitHub repository is public, but its `main` branch is stale as described above.
- The replay-accuracy branch’s judge tests cover the genesis-prefix offset correction; its reported confusion-matrix percentages reconcile with its counts. The requested `scripts/e2e.sh` was not run, and `.cache/fork/heavy.lock` was not acquired.
- MCP preview tools do sign and broadcast transactions to the local fork at `127.0.0.1:26657`; they do not expose a mainnet send path. `preview_call` currently says “without signing or sending anything” at [internal/mcpserver/server.go:134](/home/bills/code/foresight/internal/mcpserver/server.go:134), which should be clarified as “never signs or sends on mainnet.” Publish argument values are passed as separate argv entries, and its password is supplied on stdin.

## Top 5 findings

1. Mainnet deployment and the two required form fields remain TODO.
2. Required demo video URL is missing from the submission.
3. Public GitHub `main` is one commit behind and lacks untracked video assets.
4. Copy-ready Details contradicts itself about whether the testnet realm has notes.
5. MCP file paths are not confined to the configured checkout.
