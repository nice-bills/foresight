# Reveal thread (draft, do not post until the owner decides)

Post from the owner's own account. Nothing here has been posted. Every number and link below was checked live on 2026-12-16.

---

**1/6**
```
Before you vote YES on a Gno GovDAO proposal, what do you actually see? A title and a description. The code that runs lives in the creating transaction.

I built Foresight for the Gnome Tavern hackathon — live on Gno.land mainnet. Thread:
```
Image: `video/v2/out/thumbnail.png`.

**2/6**
```
Who it's for:
• GovDAO voters who want red flags & diffs before voting
• Realm devs dry-running upgrades/calls on a local mainnet copy
• AI agents (Claude/MCP) that render an interactive Fiscal Note card inline with zero install
```

**3/6**
```
In the 82s film, a test proposal titled "Update the docs site link" actually adds a 5th address to vm:p:pkg_approvers.

In a real claude.ai session via our hosted MCP, Foresight renders the interactive card inline (Unified → Split diff), flags 2 HIGH risks, and Claude answers: "No, don't vote yes on this one."
```
Link/video: `https://youtu.be/PMY5tnDRgtg`

**4/6**
```
How close is the local fork? I replayed all 351,124 mainnet transactions at their own heights and graded each against mainnet:
• 97.69% same outcome
• 95.74% gas within 1%
• 93.89% on smart-contract calls
• 56/56 e2e checks (14 disguised red-team attacks all flagged HIGH)
```
[docs/mainnet-judge.md]

**5/6**
```
The Gno on-chain part is live on mainnet (gnoland-1):
• pagediff/v0 computes bounded page diffs on chain
• notes/v1 reads gno.land/r/gov/dao directly, flags risky executors, stores immutable notes (5 published today), and supports permissionless Attest
```
Image: `docs/screenshots/mainnet-notes-home.png`

**6/6**
```
Honest limits: failure prediction is weak (8.07% precision vs 0.22% base rate), no outside users yet, and watcher auto-publishing isn't running on a schedule yet.

Mainnet: https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1
Site: https://foresight-gno.onrender.com
Code: https://github.com/nice-bills/foresight
```
