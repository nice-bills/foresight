# Launch post (draft, not posted)

Ready to post from the owner's account. All links below were checked live (HTTP 200) on 2026-12-16.

```
Foresight is live on Gno.land mainnet for the Gnome Tavern hackathon.

See what a GovDAO proposal actually changes before voting: red flags, on-chain page diffs, and an inline interactive card in Claude via hosted MCP.

82s film: https://youtu.be/PMY5tnDRgtg
Mainnet: https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1
```

Attach: `video/v2/out/thumbnail.png` (no Gno.land logo or official branding).

## Longer version (for Gno Discord / forum)

```
I built Foresight for the Gnome Tavern hackathon — live on Gno.land mainnet with 5 published GovDAO fiscal notes and a zero-install hosted MCP server.

Who it's for:
- GovDAO voters: read a one-page fiscal note in gnoweb or ask Claude before voting instead of trusting a proposal title. Anyone can verify a note locally and call `Attest` on chain.
- Realm & package developers: dry-run a tx or realm call (`preview -tx` / `-msg-call`) on a local mainnet fork to see revert errors, page diffs, and balance changes before shipping.
- AI agents & governance tools: connect to the hosted MCP server (`https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp`) — in claude.ai and MCP App hosts it renders an interactive Fiscal Note card inline with Unified/Split diffs.

How close is the fork? Replayed all 351,124 mainnet txs at their own heights: 97.69% same outcome, 95.74% gas within 1% (93.89% on VM calls). 56/56 e2e checks pass, including 14 disguised red-team attacks all flagged HIGH. Failure prediction is weak (8.07% precision vs 0.22% base rate), stated plainly in the README.

Mainnet realm: https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1
Website: https://foresight-gno.onrender.com
82s film: https://youtu.be/PMY5tnDRgtg
Code: https://github.com/nice-bills/foresight

If you vote on GovDAO proposals or build Gno realms, I'd love feedback on what's missing or wrong in the notes.
```
