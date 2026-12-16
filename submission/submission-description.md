# Submission description (short form)

Draft for the DoraHacks form. Not submitted. Reads without the video.

---

**Foresight shows what a Gno vote or transaction will change, before anyone votes or signs.** Today a GovDAO voter sees a title and a vote count, and trusts it. With Foresight they read a one-page "fiscal note" that says what moves, what changes and what looks dangerous. Think of it as a test drive for a vote.

**The problem.** On gno.land, GovDAO (the group that votes on the network's rules) decides by proposal. A proposal is a small program. Its page shows the title, the description and a line of text from the executor. The code that runs is in the transaction that created the proposal. The built-in check, `gnokey -simulate`, reports gas and errors, not what changed.

**What Foresight does.** `foresight preview -proposal <file>` runs the proposal on a local copy of gno.land mainnet. Nothing is sent to mainnet. It prints a note in Markdown and JSON:
- the outcome, with the exact error if it fails;
- HIGH and MED red flags, built from the effects and not from the proposal's text;
- before-and-after diffs of realm pages;
- balance changes;
- changes to permissions, members and validators.

In the demo run, "Set validator moul to voting power 1" succeeds, raises 2 HIGH flags, and shows validator power 60 → 1 on the local copy, with 0 balances changed.

**Gno parts.** A realm (`gno/r/notes`) that stores notes as immutable versions, reads live `gno.land/r/gov/dao` proposals on chain, computes static executor risk flags, accepts permissionless `Attest` verification, and renders in gnoweb. A package (`gno/p/pagediff`), a bounded line diff for rendered pages. Both are written in Gno with tests and are **live on gno.land mainnet (`gnoland-1`)** (with 5 published GovDAO notes) as well as Onyx testnet (`onyx-1`).

**Verified results.**
- All 351,124 mainnet transactions replayed at their own heights: 97.69% same outcome (99.88% bank sends, 93.89% smart-contract calls), 95.74% gas within 1%.
- End-to-end suite: 56/56 checks pass on a real local fork, including 14/14 disguised red-team attacks each flagged HIGH.
- Warm-node preview latency: 4.17 s warm vs. 21.8 s cold.
- Full error breakdowns, fork-drift caveats, and failure-predictor benchmarks are documented openly in [docs/LIMITS.md](../docs/LIMITS.md).

**Limits.** Fork member replacement, gas exactness, and failure-prediction limits are documented in [docs/LIMITS.md](../docs/LIMITS.md). No outside users yet.

**Links.** Code: https://github.com/nice-bills/foresight. Mainnet realm: https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1. Demo film (82 s): https://youtu.be/PMY5tnDRgtg. Website: https://foresight-gno.onrender.com.
