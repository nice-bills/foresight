# Foresight: see what a transaction changes before you sign it

**One line:** paste any Gno transaction, from a simple call up to a GovDAO proposal. Foresight runs it on a copy of the real chain and shows how every affected realm page looks before and after, plus a plain-English list of what changed.

## Why it can only exist on Gno
- Every realm has a human-readable page (`Render`). On Ethereum, a simulation like Tenderly's or Safe's shows raw storage slots. On Gno, Foresight can show the actual page before and after, e.g. the validator page changing "Mithrandir power 1 → 60".
- Source is on-chain and readable, so every change can link to the exact Go line that caused it.
- `tx-exports` publishes every mainnet transaction, so a local copy of the chain can be rebuilt.

## Evidence the pain is real (mainnet tx-exports, read Nov 29)
- 27 GovDAO proposals so far, written by hand as one-off scripts.
- The authors leave warnings inside the proposals themselves:
  - one says that "upstream's add-validator script FAILS on mainnet today";
  - another explains a function they had to call "DIRECTLY, not the facade";
  - a third was tested with `gnokey -simulate only`, which reports only gas used and errors, not what changes.
- Only three top-tier GovDAO members vote. They are Gno's core team, and very likely the judges. The demo is their own workflow.

## Prior-art check
- Nothing on Onyx or in the 69 hackathon builds simulates transactions or shows state changes.
- No GovDAO preview tool in gnolang/gno issues or PRs.
- The upgrade, attestation and gas-profiler spaces are already taken (moul's `x/upgrade`, proofloom, GasScope). Foresight steers clear of them.
- The closest is Tenderly and Safe simulation on Ethereum. Foresight is the same idea, made better by Gno's page rendering.

## 60-second demo
1. Paste real proposal #N: Foresight shows the validator page before and after, plus "1 validator's power changed, 0 GNOT moved".
2. Paste a proposal built the broken way: Foresight reports "this will fail: cannot allocate dao.VoteRequest in a run realm" before anyone broadcasts it.
3. Paste a normal tip transaction: the pages of the receiver and the tip realm change side by side.

## Gno part (the required real realm or package)
- `r/.../foresight`: anyone posts a preview report (transaction hash, chain height, page changes). The proposal page links to it, and gnoweb renders the before and after.
- `p/.../pagediff`: a reusable package that compares two page outputs line by line.
- An off-chain runner that builds the chain copy with gnodev and `tx-exports`.

## Risks
- Rebuilding a mainnet copy locally may be slow or awkward. Test this first.
- To run a proposal on the copy, someone has to vote as the members. The plan is to swap the GovDAO members for our own keys in the copy's genesis (the chain's starting file). This needs checking.
- The user base is small, mostly GovDAO members and validators. The broader angle is "preview any transaction" for every wallet user.
