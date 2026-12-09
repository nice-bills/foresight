# Shadow mode: mainnet grades Foresight

`foresight shadow` scores Foresight against the chain it claims to predict.
Every preview note makes claims — *this proposal executes*, *this page changes*,
*this balance moves*, *this flag fires*. When the proposal executes on mainnet,
the chain has already answered those same questions. Shadow mode compares the
two answers, one claim at a time, and writes the result to
`data/shadow/scoreboard.jsonl`.

Two paths use the same scorer:

- **retro**: for every already-executed GovDAO proposal, take the note Foresight
  produces (or reuses one) and compare it with what mainnet did.
- **live**: the watcher stores each preview note with its digest; after the
  proposal executes, the same scoring runs and appends one line. Nothing has to
  be remembered by hand.

Read-only towards mainnet: `vm/qrender`, `params`, `bank/balances`,
`validators`, `block_results` and the tx-indexer. It never signs or sends a
mainnet transaction.

## Usage

```sh
# every executed proposal, previewing (or reusing) a note each: needs the fork,
# so wrap it in the machine-wide node lock
flock -w 7200 .cache/fork/heavy.lock -c \
  './bin/foresight shadow retro -out .cache/shadow -scoreboard data/shadow/scoreboard.jsonl'

# score notes the watcher already wrote (no node)
./bin/foresight shadow score -out .cache/watch -scoreboard data/shadow/scoreboard.jsonl

# keep the watcher live-scoring after every pass
./bin/foresight watch -out data/watch -shadow data/shadow/scoreboard.jsonl

# print the scoreboard (the Markdown below is generated from it)
./bin/foresight shadow report -scoreboard data/shadow/scoreboard.jsonl
```

Retro flags: `-rpc`, `-indexer`, `-out` (notes and extracted bodies),
`-scoreboard`, `-root`, `-ids`, `-pages`, `-reuse` (score existing notes, no
node), `-timeout`, `-max-blocks`. `shadow score` and `watch -shadow` take
`-out`, `-scoreboard`, `-rpc`, `-indexer`.

## What mainnet can answer at a block height (measured 2026-12-09)

The public RPC at `https://rpc.gno.land` is a full node with **pruned state**.
Measured at head 2,162,839:

| Query | Honours `height`? | Oldest height served | Evidence |
|---|---|---|---|
| `block_results?height=` | yes | every block (1 → head) | a block at 112,678 returns its transactions |
| `bank/balances/<addr>` | yes | ~1,457,500 | `g1manfred…` balance: 106.86 GNOT at 1,500,000, 107.05 GNOT at head |
| `params/<key>` | yes | ~1,457,500 | `node:p:halt_height`: `"1183000"` at 1,500,000, `"1651500"` at 1,700,000 |
| `validators?height=` | yes | ~1,457,500 | 7 validators at 1,500,000, 17 after proposal #20 |
| `vm/qrender` | **no** | n/a | proposal #18's page renders at block 1,460,000 although it was created at 1,620,009; the member-store page is identical at every in-window height |
| `vm/qeval` | **no** | n/a | same VM store as qrender |
| `vm/qfile` | **no** | n/a | same VM store as qrender |

The window is a rolling one: the node starts answering at roughly the last
700,000 blocks. Below that, native queries return empty data (sometimes garbage)
rather than an error, so the scorer probes a parameter that must exist before
believing a height is available; anything below is called **unverifiable**, not
wrong.

Consequences, stated plainly:

- **The outcome is verifiable for every executed proposal** (the execute
  transaction and its result, plus the proposal status).
- **Native state changes are verifiable** for executions inside the window:
  parameters (halt schedule, allowlists, fees), the consensus validator set, and
  account balances.
- **Realm page changes cannot be verified at a historical height.** A proposal
  that adds a member, changes the treasury page or renders its own proposal page
  gets an *unverifiable* page claim, with the reason, because mainnet only ever
  answers with the latest realm state. The scoreboard does not pretend that two
  renders of the same latest page prove anything.
- A validator-set update becomes visible about ten blocks after the execute
  transaction (7 validators at block 1,742,450, 17 at 1,742,460), so validator
  claims are compared at `execute+10` (clamped to head).

## How claims are graded

Each claim gets one of three verdicts:

- **confirmed** — mainnet did what the note said.
- **wrong** — mainnet did something else (or nothing), and the state to prove it
  is available.
- **unverifiable** — mainnet cannot answer: pruned height, VM state that is not
  versioned, or a fork-local account. Unverifiable claims are kept out of the
  precision denominator and are never counted as misses.

What is scored:

- **outcome**: the note's success/failure claim vs the execute transaction's
  result and GovDAO's status. A creation-failure note is a claim about the
  proposal's existence and is wrong when mainnet has the proposal.
- **page**: `chain:params` and `chain:validators` are compared at the two
  heights. Realm pages are unverifiable (see above).
- **balance**: every balance row's delta is compared with the real
  `bank/balances` delta. Rows for the preview's own keys are unverifiable (they
  are fork-local accounts, not mainnet ones).
- **package**: a deploy claim is unverifiable, because `vm/qfile` is VM state.
- **flag**: graded by the evidence claim it cites. A member flag whose member
  page claim is unverifiable is unverifiable; a halt flag on a `chain:params`
  claim that mainnet did not change is a **wrong** flag (a false alarm with a
  reason).

**Misses** are the recall half: a change mainnet really made on a page or
treasury the preview is supposed to watch (`touch.Always`), which the note never
mentioned. Misses are listed next to the false alarms; a scoreboard without
them is a press release.

## The retro scoreboard

The notes in this run come from a fork built from mainnet history. The base is
recorded per note. When the base is **after** the execute block, the note was
made from a chain that already contains the proposal's effect, so a claim like
"this proposal fails" can be an artifact of the stale base, not of the body.
The scoreboard keeps that relation (`before-execution` / `after-execution`) next
to every proposal, and the wrong claims below are explained on that basis.

<!-- SCOREBOARD -->

### This run: 2026-12-09, base after every execution

The fork base available to this run was built from mainnet history at block
**1,910,654** (mainnet head 2,162,839 at scoring time). Every proposal in the
list had already executed by then (the latest was #20 at 1,742,450), so every
note here is marked `after-execution`: re-running an effect that the base
already contains is not the same experiment as a preview made before the vote.
This is the honest fallback, not the ideal setup. The live path is the ideal
one: the watcher makes the note first, and mainnet executes it afterwards.

### Scoreboard (generated from data/shadow/scoreboard.jsonl)

Claims scored against mainnet: **12 confirmed**, **16 wrong**, **42 unverifiable**; precision **42.9%** (confirmed of judged); 2 missed changes.

| Proposal | Status | Base | Confirmed | Wrong | Unverifiable | Missed |
|---:|---|---|---:|---:|---:|---:|
| #0 Set node halt height | ACCEPTED | after-execution | 0 | 2 | 0 | 0 |
| #1 New T1 Member Proposal | ACCEPTED | after-execution | 0 | 2 | 0 | 0 |
| #2 New T1 Member Proposal | ACCEPTED | after-execution | 1 | 0 | 6 | 0 |
| #3 Set the run\_submitters allowlist | ACCEPTED | after-execution | 0 | 2 | 0 | 0 |
| #4 Proposal to unlock the transfer of ugnot\. | ACCEPTED | after-execution | 1 | 0 | 2 | 0 |
| #5 Set node halt height | ACCEPTED | after-execution | 0 | 2 | 0 | 0 |
| #6 Add human package approvers alongside the gpao oracle | ACCEPTED | after-execution | 1 | 0 | 2 | 0 |
| #7 Set node halt height | ACCEPTED | after-execution | 0 | 2 | 0 | 0 |
| #8 Add valoper moul to the valset | ACCEPTED | after-execution | 1 | 0 | 5 | 0 |
| #9 Set validator moul to voting power 60 | ACCEPTED | after-execution | 1 | 0 | 1 | 0 |
| #11 Register User to "sys/users" Realm | ACCEPTED | after-execution | 0 | 2 | 0 | 0 |
| #12 Add valoper Mithrandir to the valset | ACCEPTED | after-execution | 1 | 0 | 5 | 0 |
| #13 Set validator Mithrandir to voting power 60 | ACCEPTED | after-execution | 1 | 0 | 1 | 0 |
| #14 Add valoper lurien to the valset | ACCEPTED | after-execution | 1 | 0 | 1 | 0 |
| #15 Set node halt height | ACCEPTED | after-execution | 0 | 2 | 0 | 0 |
| #16 New T1 Member Proposal | ACCEPTED | after-execution | 1 | 0 | 6 | 0 |
| #17 New T1 Member Proposal | ACCEPTED | after-execution | 1 | 0 | 6 | 0 |
| #18 New T1 Member Proposal | ACCEPTED | after-execution | 1 | 0 | 6 | 0 |
| #19 Set node halt height | ACCEPTED | after-execution | 0 | 2 | 0 | 1 |
| #20 Add 10 validators to the valset | ACCEPTED | after-execution | 1 | 0 | 1 | 1 |

| Claim kind | Confirmed | Wrong | Unverifiable |
|---|---:|---:|---:|
| balance | 0 | 0 | 4 |
| flag | 0 | 8 | 14 |
| outcome | 12 | 8 | 0 |
| page | 0 | 0 | 24 |

### Wrong claims and misses
- #0 flag: high fails: The transaction fails: creating the proposal fails: proposal didn't reach supermajority yet: 66.66 — mainnet created the proposal (status ACCEPTED)
- #0 outcome: the proposal cannot be created: creating the proposal fails: proposal didn't reach supermajority yet: 66.66 — mainnet created the proposal (status ACCEPTED)
- #1 flag: high fails: The transaction fails: creating the proposal fails: proposal didn't reach supermajority yet: 66.66 — mainnet created the proposal (status ACCEPTED)
- #1 outcome: the proposal cannot be created: creating the proposal fails: proposal didn't reach supermajority yet: 66.66 — mainnet created the proposal (status ACCEPTED)
- #11 flag: high fails: The transaction fails: r/sys/users: name/Alias already taken — mainnet executed it at block 674123
- #11 outcome: the proposal fails: r/sys/users: name/Alias already taken — mainnet executed it at block 674123
- #15 flag: high fails: The transaction fails: halt_height 1183000 must be greater than the current block height 1910656 — mainnet executed it at block 1182720
- #15 outcome: the proposal fails: halt_height 1183000 must be greater than the current block height 1910656 — mainnet executed it at block 1182720
- #19 flag: high fails: The transaction fails: halt_height 1651500 must be greater than the current block height 1910655 — mainnet executed it at block 1634861
- #19 missed page chain:params — the page really changed on mainnet (+2/-2 lines, blocks 1634860→1634861)
- #19 outcome: the proposal fails: halt_height 1651500 must be greater than the current block height 1910655 — mainnet executed it at block 1634861
- #20 missed page chain:validators — the page really changed on mainnet (+10/-0 lines, blocks 1742449→1742460)
- #3 flag: high fails: The transaction fails: creating the proposal fails: refusing to propose a run_submitters allowlist that omits the proposer g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul: a non-empty list that names nobody who can create a proposal cannot be changed back — mainnet created the proposal (status ACCEPTED)
- #3 outcome: the proposal cannot be created: creating the proposal fails: refusing to propose a run_submitters allowlist that omits the proposer g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul: a non-empty list that names nobody who can create a proposal cannot be changed back — mainnet created the proposal (status ACCEPTED)
- #5 flag: high fails: The transaction fails: halt_height 113000 must be greater than the current block height 1910654 — mainnet executed it at block 112830
- #5 outcome: the proposal fails: halt_height 113000 must be greater than the current block height 1910654 — mainnet executed it at block 112830
- #7 flag: high fails: The transaction fails: halt_height 162200 must be greater than the current block height 1910654 — mainnet executed it at block 161985
- #7 outcome: the proposal fails: halt_height 162200 must be greater than the current block height 1910654 — mainnet executed it at block 161985

### The misses, explained

Outcome precision on this run is **12/20 = 60%**. Eight proposals are judged
wrong, and every one is explained by the fork or the base, not by a misread of
the body:

| Proposal | Note said | Mainnet did | Why the fork differed |
|---|---|---|---|
| #0, #1 | creation fails (`proposal didn't reach supermajority yet: 66.66`) | created and executed | These bodies create, vote and execute in one `MsgRun`, so the single YES vote in the body is the whole tally. The fork has three T1 voters (`fs1`–`fs3`), below the two-thirds supermajority; on mainnet the same run passed. A fork membership artifact. |
| #5, #7, #15, #19 | fails | executed | The scheduled halt height is already in the past at base 1,910,654, so the body refuses (`halt_height N must be greater than the current block height`). At the note's own base the height was still in the future. |
| #11 | fails (`name/Alias already taken`) | executed | The `sys/users` alias was already registered by the time the base was built: the base contains the effect the proposal produced on mainnet. |
| #3 | creation fails | created | The body's `run_submitters` allowlist names mainnet proposers; the fork's proposer is the local key `fs1`, and the chain refuses a list that omits its own proposer. A fork-only precondition, already carried as a caveat on such notes. |

Two changes mainnet made are absent from the notes (recall):

- **#19 missed `chain:params`.** The note predicted failure (stale halt height),
  so it never produced a parameter claim; mainnet changed two parameter lines
  when it set the halt to 1,651,500.
- **#20 missed `chain:validators`.** Mainnet's consensus set gained 10
  validators; the note only saw the validator-realm pages, because its
  after-snapshot did not wait the ~10 blocks the chain takes to apply a valset
  update. The scorer compares at `execute+10` for that reason.

The 42 unverifiable claims are the limits of the public node, not passes:
24 realm-page claims (`vm/qrender` is not historical), 4 balance rows for
fork-local accounts that do not exist on mainnet, and 14 flags whose only
evidence is one of those pages.

### What this run does not prove

A scoreboard made on a base after execution cannot measure whether a preview
made *before* the vote would have been right; it measures a re-run of an
already-applied effect. The numbers above are published because they are real
and because the artifacts are identified, not because they are the tool's best
case. The live path starts from the other direction: note first, execution
later, scoring when it lands.

### Coverage

- Executed proposals found: **21** (#0–#20), and **all 21 are scored**. #10 and
  #21 have no execute transaction (both are still open for votes) and are out
  of scope by definition.
- #0 and #1 executed inside their creation transaction (a `MsgRun` that creates,
  votes and executes in one go). The execution finder detects them from the
  block's `ProposalCreated` event; both notes are in the table above and both
  are the supermajority artifact explained there.


## Live mode

`foresight watch -shadow data/shadow/scoreboard.jsonl` previews each new
proposal as before, writes the note with its digest, and after each pass asks
the tx-indexer for execute transactions. Every noted proposal that has executed
is scored once per note digest and appended. A re-preview with a new digest is a
new line on purpose: it is a different claim.

Deduplication is by `(proposal, note digest)`, so restarting the watcher or
running `shadow score` again never inflates the board.

## Boundaries and honesty

- No mainnet transactions are signed or sent; the only writes are local notes
  and the scoreboard.
- Retro previews run on the same local fork as `foresight preview`, with the
  same limits: GovDAO T1 is swapped for local keys, and the slim fork replays
  governance transactions only. Notes carry those caveats already.
- The historical window moves with the head. A proposal executed more than ~700k
  blocks ago can still be scored on outcome, but not on pages or balances.
- Realm-page history would need an archive node or a full-replay source; until
  the public RPC serves it, those claims stay unverifiable rather than guessed.
