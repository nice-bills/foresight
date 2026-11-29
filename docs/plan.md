# Foresight: the ambitious version (/ambitious)

**Task:** build Foresight, which previews what a Gno transaction changes before anyone signs it.
**Outcome behind it:** win 1st place ($2k) by Dec 18 with something Gno's core team actually uses.

## Altitude: the goal beyond the goal
1. **The task:** a page where you paste a transaction and get a before/after preview.
2. **One step up, "no GovDAO proposal gets voted on blind":** a watcher spots every new mainnet proposal and runs it on a copy of the chain within minutes. It then posts a report on-chain, linked from the proposal page, so voters see it without asking.
3. **Two steps up, "previews become part of Gno itself":** open an upstream pull request so `gnokey -simulate` prints what changed, not just gas used. Even a draft PR shows the judges this belongs in core.
Recommend steps 2 and 3, with the PR as a draft.

## Depth: do it like Tenderly or a security firm would
- **Raw material:** the real mainnet history from `tx-exports`, replayed on a local copy, not a mocked setup. Show changes at the level of the stored data, with the page diff on top.
- **Unreasonable target:** preview any mainnet transaction in under 5 seconds.
- **Outside judge (backtest):** run all 27 real proposals, plus every mainnet transaction that actually failed. Foresight predicts "passes/fails, and what changes", then gets compared with what really happened on-chain. Publish the hit rate.
- **New knowledge:** "of N failed mainnet transactions, Foresight would have caught X before broadcast", with the real examples, such as the `VoteRequest` allocation bug the proposal authors hit.

## Range: borrow from other fields
- **Verb version:** "helping a few people decide quickly and safely what shared code will do to shared money."
- **Legislative analysts (a "fiscal note"):** every bill in a parliament gets a short note on what it costs and changes. Every proposal gets one too: GNOT moved, permissions changed, validators changed, realms touched.
- **Wallet security (Blockaid, Safe):** red flags at the top of the report, such as new GovDAO members, changed admin, or large transfers.
- **Red team:** write a proposal that looks harmless but sneaks in a member change, and check that Foresight flags it. That's the best demo moment.

## What's missing right now
- No Gno tools installed. gnodev and gnokey need building from source (Go).
- The mainnet history download stopped at its time limit, so it's partial. It needs a full download.
- Untested: whether a local copy can replay mainnet and swap in our own GovDAO keys.
- Unknown: whether tx-exports includes failed transactions. If not, collect them from the chain's RPC.
- Onyx test GNOT from the faucet, plus a key, to deploy the report realm.

## Rewritten prompt (recommended)
> Build Foresight for Gnome Tavern. Day 1 risk test: build gnodev from source and replay mainnet history from tx-exports into a local copy, with the GovDAO members swapped for our keys; report the time taken. Then: a runner that executes any transaction or proposal on that copy and outputs a fiscal note (GNOT moved, permissions, validators, realms touched, with red flags), plus before/after diffs of every affected page; a `p/.../pagediff` package; an `r/.../foresight` realm on Onyx that stores reports and renders them in gnoweb; and a watcher that auto-previews new mainnet proposals. Backtest on all 27 real proposals and on failed mainnet transactions, and publish the hit rate. Red team: write a disguised member-adding proposal and show it gets flagged. Draft an upstream PR so `gnokey -simulate` prints what changed. Done means: the backtest table is published, the red-team proposal is flagged, and the demo video shows a real proposal previewed.
