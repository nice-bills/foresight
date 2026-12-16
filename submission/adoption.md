# Adoption plan

**This is a plan. No outside user has used Foresight yet** (see [traction.md](traction.md)). Nothing below has happened outside the author's own testing and mainnet publishing.

## Who it's for

### 1. First users: GovDAO members and voters on gno.land
- **Why they care.** Their vote changes the network's rules (`r/sys/params`, `r/sys/validators`, `r/gov/dao`). The proposal page shows a title and a description; the executable code lives in the creating transaction. Reading a one-page fiscal note ("2 HIGH flags, `vm:p:pkg_approvers` grows from 4 addresses to 5, 0 balances moved") takes seconds instead of auditing raw Gno source.
- **How they use it today (zero install).**
  - Open the live mainnet `notes/v1` realm in gnoweb (`https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1`) — it reads live `gno.land/r/gov/dao` proposals on chain, displays published fiscal notes with on-chain `pagediff` diffs, static executor risk flags, and direct `Vote YES / NO / ABSTAIN` links.
  - Or connect the hosted MCP server (`https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp`) to Claude (`claude.ai` or Claude Code) and ask *"Should I vote yes on GovDAO proposal 22?"* — in MCP App hosts like `claude.ai`, Foresight renders an interactive Fiscal Note card inline with Unified/Split diffs.
  - Voters who want to independently verify a published note can run `foresight preview` locally and call permissionless `Attest(proposal, forkDigest, digest)` on mainnet `notes/v1` to record their agreement on chain.
- **How they hear about it.** Direct links to live mainnet note pages in Gno Discord, GovDAO proposal discussions, and gnoweb.

### 2. Next: Gno realm & package developers
- **Why they care.** Before shipping a contract upgrade, package call, or governance proposal, developers can dry-run it against a local copy of mainnet (`foresight preview -tx` or `-msg-call`) and see the exact revert error, rendered page diffs, and balance deltas — beyond `gnokey -simulate` which only reports gas and pass/fail.
- **Honest limit.** The local fork is close, not exact (97.69% same outcome across all 351,124 mainnet txs; 93.89% on smart-contract calls).

### 3. Then: AI agents, wallets & governance frontends
- **Why they care.** Agents already connect today via the hosted HTTP MCP server or local stdio (`foresight mcp serve`), receiving structured JSON/Markdown notes plus the SEP-1865 interactive UI card (`ui://foresight/fiscal-note.html`).
- **Next step for wallets.** A wallet such as Adena could show a transaction preview before the user signs using the same hosted simulation backend or JSON API. No wallet team has been contacted yet.

## What is already shipped vs. next after the hackathon

**Already shipped (as of 2026-12-16):**
- Live gnoweb viewer on mainnet (`notes/v1` reading `r/gov/dao` directly, with 5 published GovDAO notes and permissionless `Attest`).
- Zero-install hosted MCP server on Modal (`https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp`) with inline interactive MCP App card.
- Public website with interactive Fiscal Note preview (`https://foresight-gno.onrender.com`).

**Next after the hackathon (not started):**
1. Run `foresight watch` as an always-on publisher that automatically previews and posts a fiscal note to mainnet `notes/v1` whenever a new GovDAO proposal appears.
2. Support arbitrary user-submitted transaction previews on the hosted server (currently capped to real mainnet proposals + fixed red-team test proposals for safety/cost control).
3. Lighten the local install (currently needs Linux + systemd, ~3.2 GB RAM to build the fork, ~2 GB per warm node).
4. Collect and publish real feedback from GovDAO voters and realm developers.
5. Upstream the `gnokey -simulate-report` idea (draft patch exists in commit `675d3cc`).

## What they would pay or do

Unknown. There is no pricing and no payment plan. The immediate goal is adoption by GovDAO voters and builders reading and attesting notes on chain.
