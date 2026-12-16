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

**How well it works (measured, with the misses).**
- All 351,124 mainnet transactions replayed at their own heights: 97.69% same outcome as mainnet, 95.74% gas within 1%, exact gas 16.73%. Most of that is plain bank sends (99.88%); on smart-contract calls it is 93.89%. 8,031 transactions pass on mainnet but fail in the replay (2,810 of them one unfunded account).
- End-to-end suite: 56/56 checks pass, including 14 red-team proposals built to hide an attack, each flagged HIGH.
- Failure prediction is weak: across all 351,124 transactions the replay's precision is 8.07% against a 0.22% base rate (always saying "fail" also scores 0.22%); recall 90.62%, false alarms 2.29%. On a failure-heavy test set the precision is 61.18% against 56.00% for always saying "fail", and 0.27% at mainnet's real failure rate.
- Shadow scoring against 20 executed proposals: 12 outcomes confirmed. A note that always says "it executes" also scores 20/20, and no page, balance or flag claim was confirmed.

**Limits.** The local copy is close, not exact: it replaces GovDAO's real members with local keys, and values like validator power are the copy's. There is no web UI yet. No outside users yet.

**Links.** Code: https://github.com/nice-bills/foresight. Mainnet realm: https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1. Demo film (82 s): https://youtu.be/PMY5tnDRgtg. Website: https://foresight-gno.onrender.com.
