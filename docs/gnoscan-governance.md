# Gnoscan governance dashboard (seen Dec 2, 2026)

Source: Gno.land tweet https://x.com/_gnoland/status/2128040278946877638 → https://gnoscan.io/governance (built by Onbloc).

## What it shows
- Proposal list (21 total, 20 accepted, 1 active), proposer, status, vote percentages, 6 members.
- Nothing about what a proposal would change: no state diff, no red flags, no executor code.

## Why it matters for Foresight
- No overlap: Gnoscan shows the votes; Foresight shows the consequences.
- The one live proposal is #10 "Set validator moul to voting power 1" (Yes 16.67%).
  We already preview exactly this proposal on the fork (testdata/proposals/h486402_...):
  validator g1g0yrm… power 60 → 1, two HIGH flags. That makes a live, real demo.
- Pitch line: "Gnoscan tells you how people voted. Foresight tells you what you're voting for."
- Possible integration: per-proposal link from gnoscan.io/governance/<id> to a Foresight report
  (Onbloc runs Gnoscan and also published p/onbloc/diff).

## To do when work resumes
- Run the preview against the current mainnet state for #10 and save the note as the demo example.
- Map our local proposal ids to mainnet ids (local #31 = mainnet #10).
