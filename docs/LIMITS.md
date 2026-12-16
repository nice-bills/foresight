# Limits, caveats, and error breakdowns

Foresight's primary job is generating a readable **effects note** (red flags, realm page diffs, balance deltas, validator/permission changes) on a local copy of gno.land mainnet before anyone votes or signs. This document records every known limitation, error breakdown, and negative benchmark openly so reviewers and users can judge the system with full facts.

## 1. Fork fidelity vs. mainnet (351,124-tx replay)

Full methodology and raw data: [docs/mainnet-judge.md](mainnet-judge.md) and `data/judge/summary.json`.

- **Overall outcome match:** **97.69%** across all 351,124 mainnet transactions replayed at their own heights (**95.74%** gas within 1%; **16.73%** exact gas).
- **Bank sends vs. VM calls:** Bank sends match **99.88%** (exact gas 25.06%). Smart-contract calls match **93.89%** (exact gas 2.46%).
- **Divergences:** 8,031 transactions pass on mainnet but fail in the replay, and 73 fail on mainnet but pass in the replay. Most are cascading state drift after an early divergence rather than 8,031 independent bugs; 2,810 of them come from one unfunded account (`unknown address`) that is traced but not patched.
- **Page & balance spot checks after gas fixes:** At the last check of the updated base, 2 of 12 compared pages and 1 of 8 balances matched mainnet verbatim (down from 7/12 and 5/8 before the 2026-12-12 gas fixes, because 18 historical GovDAO calls now run out of gas in replay so the state they wrote is absent).
- **Gas edge cases:** Because exact gas matches 16.73% of transactions (95.74% within 1%), a transaction sitting right at its `gas_wanted` boundary can flip pass/fail on the fork.
- **Signatures & sequences:** Historical replay does not re-verify signatures or account sequences, so a transaction that failed on mainnet for a bad signature or sequence mismatch can pass in replay.

## 2. Standalone failure prediction ("will this tx fail?")

Foresight is strong at **showing effects and catching disguised governance attacks (14/14 red-team proposals flagged HIGH)**, not at predicting whether an arbitrary transaction will fail on mainnet.

- **Whole-mainnet replay (real 0.22% failure rate):** Precision **8.07%** against a **0.22%** base rate (always-say-fail scores 0.22%), recall **90.62%**, false-alarm rate **2.29%** ([docs/mainnet-judge.md](mainnet-judge.md), Target 3).
- **Failure-heavy backtest corpus (1,350 txs, ~250× more failures than mainnet):** Precision **61.18%** against a **56.00%** always-fail baseline; **0.27%** precision when adjusted to mainnet's real 0.22% failure rate; false-alarm rate **60.4%**; exact error string match **24.4%** ([docs/backtest-results.md](backtest-results.md)).

## 3. Shadow scoring on historical GovDAO proposals

Full report: [docs/shadow.md](shadow.md).

- Across 20 executed GovDAO proposals graded against what mainnet actually did, **12 of 20** outcomes were confirmed (the 8 misses trace to fork member/base differences).
- Because all 20 proposals executed on mainnet, a trivial "it executes" baseline also scores 20/20 on binary execution outcome, and shadow scoring did not independently confirm page, balance, or flag claims against post-execution mainnet state.

## 4. Local fork model & on-chain trust boundaries

- **GovDAO member replacement:** To simulate voting locally, GovDAO's real members are replaced by local test keys on the fork. Member tiers, YES percentages, and validator powers shown in a simulated note are the fork's values, not mainnet's. Every generated note carries this caveat, and a proposal targeting a specific real member address can fail on the fork with `member not found`.
- **Slim default fork:** The default slim fork skips non-governance realm history and balances.
- **Notes on chain are verifiable claims, not on-chain execution:** `gno/r/notes` (`notes/v1`) stores immutable published notes, reads `gno.land/r/gov/dao` directly, computes static executor risk flags and bounded `pagediff` diffs on chain, and accepts permissionless `Attest(proposal, forkDigest, digest)` calls — but the Gno VM cannot re-run a mainnet fork inside a transaction. Trust comes from independent verifiers re-running `foresight preview`, matching the report digest, and calling `Attest`.
- **Hosted MCP limits:** The hosted Modal server (`https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp`) is read-only and restricted to real mainnet GovDAO proposals plus the fixed red-team test suite, with a daily preview cap. Previewing arbitrary custom `.gno` transactions or realm calls requires a local install.
- **Local install weight:** Building the local mainnet fork requires Linux (or direct-process mode via `FORESIGHT_NO_SYSTEMD=1`), Go 1.23+, ~1.5 GB disk, up to an hour on first build, and ~2 GB RAM per running fork node.
- **Operational status:** The 5 mainnet fiscal notes (`#10`, `#20`, `#21`, `#22`, `#23`) were published manually via `foresight publish`; always-on scheduled `foresight watch` auto-publishing is not yet deployed. No outside users or external attestations yet.
