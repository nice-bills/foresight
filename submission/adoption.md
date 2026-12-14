# Adoption plan

**This is a plan. No outside user has used Foresight yet** (see [traction.md](traction.md)). Nothing below has happened.

## First users: GovDAO members and voters on gno.land

- **Why they care.** Their vote changes the network's rules. The proposal page shows a title and a description; the code lives in the creating transaction. A one-page note that says "2 HIGH flags, validator power 60 → 1, 0 balances moved" is quicker to read than the code.
- **How they hear about it.** A link to a note next to the proposal, in places they already read:
  - the gno.land Discord;
  - GovDAO proposal pages and proposal discussion threads;
  - a notes realm on gnoweb that anyone can open without installing anything.
- **What they do.** Read the note before voting. Optionally re-run `foresight preview` and compare its digest (a hash of the full report) with the one in the realm. Nothing to install to read a note; running it needs the heavy local setup in the README.
- **Why they would switch from the status quo.** Today the options are trusting the title or reading Gno source. Foresight is the third option. This is a guess until a voter says so.

## Next: realm developers

- Test an upgrade or a call on a copy of mainnet before shipping: outcome, exact error, page diffs, balance changes.
- Reach them through the same Discord and through the repo (`preview -tx` and `-msg-call` already work).
- The honest limit: the local copy is close, not exact (97.69% same outcome across all mainnet history, 93.89% on smart-contract calls).

## Then: wallets

- A wallet such as Adena could show a preview before the user signs. This would need a hosted service or an embeddable library. Foresight is a command-line tool today, so this is the furthest step. No wallet team has been contacted.

## What would make it easy to adopt (next steps after the hackathon, plan only)

1. A hosted note viewer: voters open a link instead of running a 2 GB node. Today there is no UI. **Not started.**
2. Run `foresight watch` as a service that posts a note for each new proposal to the notes realm. The watcher exists; the posting step and the always-on host do not. **Not started.**
3. Make the local setup lighter: it needs about 3.2 GB of memory to build the copy and about 2 GB per running node. The scripts hard-code the author's paths (README, "Rough edges"). **Not started.**
4. Ask 5 GovDAO voters and 3 realm developers the three questions in [traction.md](traction.md) and publish the answers, good or bad.
5. Upstream the `gnokey -simulate-report` idea (a draft patch exists, not submitted: commit 675d3cc).

## What they would pay or do

Unknown. There is no pricing and no payment plan. The honest goal is attention: that voters read notes. No one has been asked.
