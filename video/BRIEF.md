# Foresight demo film: brief

Board stage only (stills, no animation). Film length 60-90 s. Made 2026-12-12.

## Customer
- **Who:** GovDAO members who vote on gno.land proposals, and the people who watch those votes.
- **What they want:** to know what a proposal will actually do to the chain before they vote YES.
- **What annoys them (from the repo, not a guess):** a GovDAO proposal page shows the title, the description and the executor's `String()` text. The code that runs lives in the transaction that created the proposal (testdata/redteam/README.md, docs/redteam-result.md). So voters judge words, not effects.
- **Guess:** voters do not dig up the creating transaction and read Gno source for every proposal. Not measured.

## Product: the one flow
`foresight preview -proposal <body.gno>` → runs the proposal on a local fork of gno.land mainnet → prints a fiscal note (markdown + JSON): outcome and exact error, red flags (HIGH/MED), page diffs of realm Render output, balance changes, permission/member/validator changes. Built from the effects, not from the proposal text.

Demo run used on the board: "Set validator moul to voting power 1" (testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno), run 2026-12-08 (docs/live/2026-12-08/04-moul-power-1.md and proposal-moul-power-1.md): succeeds, 2 HIGH flags, validator power 60 → 1 on the fork, balances changed: 0, 21.8 s cold.

Why it helps: the voter reads what changed, in plain diff form, instead of trusting the title.

## Trust numbers (only these)
- Every mainnet tx (351,124) replayed at its height: 95.14% same outcome as mainnet, 92.88% gas within 1%. The fork is not exact; say the numbers.
- End-to-end suite: 56/56 checks pass, including 14 red-team attack proposals that each raise a HIGH flag (docs/e2e-results.md, 2026-12-09).
- Notes realm deployed to Gno testnet (onyx-1): `gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0`. Not yet readable on gnoweb (waiting for testnet approvers). Do not show it rendering.

## Goal and CTA
- **Goal:** judges (DoraHacks "Gnome Tavern") see a real, working, measured tool in under 90 s.
- **CTA:** github.com/nice-bills/foresight.

## Look (guess)
Foresight has no logo or brand. **Guess:** a "fiscal note" look, like a legislative document: paper ground, black ink serif headlines (C059), monospace for real output (Iosevka), small sans labels (Google Sans Flex), with diff red and diff green as the only colours. All fonts are local; no web fonts. Wordmark is type only.

## Out of bounds
No web UI, no dashboard, no mock GovDAO or gnoweb page. Every on-screen string comes from real Foresight output or repo docs (see the sources table in STORYBOARD.md).
