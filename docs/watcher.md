# Watcher: auto-preview new GovDAO proposals

`foresight watch` polls mainnet, finds every GovDAO proposal it has not seen,
pulls the transaction that created it, and (unless `-dry`) previews it on the
local fork. It writes one markdown + JSON pair per proposal.

The first run is a seed, not a replay: closed proposals that already exist
when the watcher starts (ACCEPTED, DENIED, EXECUTED) are recorded as seen and
are not previewed. An open proposal is always previewed — it is exactly what a
voter needs a note for. Use `-backfill N` on that first run to preview the
newest N closed proposals too. Later runs only preview proposals that appear
after seeding.

Read-only towards mainnet: `vm/qrender`, `block_results` and the public
tx-indexer. It never signs or sends a mainnet transaction, and it never
starts a node itself: previews go through `preview.Runner`, the same path as
`foresight preview`.

## Usage

```sh
# what the deployment looks like in production: poll every minute, preview
foresight watch -out data/watch

# also grade each note against mainnet once its proposal executes
foresight watch -out data/watch -shadow data/shadow/scoreboard.jsonl

# first run that previews the two newest existing proposals, seeds the rest
foresight watch -once -backfill 2 -out .cache/watch

# detection + body extraction only (no fork, no node, safe anywhere)
foresight watch -once -dry -out .cache/watch

# one preview pass, then exit
foresight watch -once -out .cache/watch
```

Flags: `-rpc` (mainnet, default `https://rpc.gno.land`), `-indexer`
(default `https://indexer.gno.land/graphql/query`), `-interval`, `-once`,
`-dry`, `-out`, `-state` (default `<out>/state.json`), `-backfill` (first run
only, see below), `-root` (repo root with `.cache/fork`, `bin/`,
`data/local/keys`), `-max-blocks` (fallback block scan depth), `-pages`
(GovDAO list pages to read, default 5), `-shadow` (scoreboard JSONL; empty
disables shadow scoring, see [shadow.md](shadow.md)).

## First run and backfill

A watcher started against mainnet without a state file would otherwise treat
all 20-plus historic proposals as new and cold-preview each one. Instead, the
first successful list read seeds the state:

- every **closed** proposal already on the list (ACCEPTED, DENIED, EXECUTED)
  gets a `done` record with `seeded: true`, no body extraction and no preview;
- every open (ACTIVE) proposal is left unrecorded and goes through the normal
  loop, so it gets a report;
- a status the code cannot read is also left for the loop: a preview too many,
  never a proposal silently skipped;
- an empty list read seeds nothing and is retried on the next pass, so a render
  change cannot arm a full-history preview;
- the pass log says how many were seeded and how many open proposals are being
  previewed;
- the state file records `seeded: true`, `seeded_at` and `seeded_count`.

`-backfill N` changes that first pass: the newest N proposals are left
unseeded and processed normally, so those N are previewed (or, with `-dry`,
have their bodies extracted). Older closed proposals are still seeded and never
previewed; older open ones are previewed anyway. A later run ignores
`-backfill`; the seed happens once.

After seeding, a pass processes only proposals that have no record yet, plus
failed records that still have attempts left. Closed proposals created before
the seed are therefore never previewed. A state file written before the seeded
marker existed, but with records in it, is treated as already seeded.

A corrupt or unreadable state file is an error that names the file, not an
empty state: silently re-seeding would forget every proposal already seen
(and every failure waiting for a retry). Delete or repair the file explicitly
to start over.

## Why the transaction and not the proposal page

The GovDAO page shows title, description and the executor's `String()` only.
The callback code is not there; the `MsgRun` in the creating transaction is
the source of truth. The watcher:

1. lists proposals newer than the recorded ones (`internal/watch.List`);
2. asks the tx-indexer for GovDAO transactions, keeping the ones whose body
   calls `CreateProposal`;
3. confirms each candidate against the block's `ProposalCreated{id}` event
   (`block_results`), so a candidate is never trusted by position alone;
4. writes the message's main file to `<out>/bodies/<id>.gno`.

If the indexer is behind, it scans recent blocks for the event and resolves
the body by height. The scan is bounded by `-max-blocks` (default 120).

## Output and state

```
<out>/state.json          seeded marker, seen ids, heights, done/attempts, body and report paths
<out>/bodies/<id>.gno     the MsgRun body, ready for `foresight preview -proposal`
<out>/proposal-<id>.md    header + fiscal note (or "dry run"/error)
<out>/proposal-<id>.json  same, machine-readable, note digest included
```

Every report also records the height it was judged at:

- `base_height` — the fork height the preview ran at (the "before" snapshot);
- `mainnet_height` — mainnet's head when the pass started (read once per pass);
- `lag_blocks` — the difference.

The markdown shows them as `Fork height: N (mainnet head M: K blocks behind)`, and
prints a **stale base** warning when the lag exceeds `StaleAfterBlocks` (1000,
about an hour of mainnet blocks). The lag is a warning, not a correctness
claim: a proposal that depends on any later block is already mis-previewed at a
lag of 1. If mainnet's height cannot be read, the line says so and the pass
continues. In dry mode there is no preview, so only the mainnet head appears.

A proposal is "seen" once it has a record. Failures are retried on later
passes, up to 3 attempts, so a transient indexer error does not lose a
proposal. `state.json` is written to a temporary file in the same directory
and renamed into place after the seed and after every proposal, so a crash
leaves either the old or the new state, never a half-written one.

## Boundaries

- Creation by `MsgCall` cannot be replayed as a proposal body (Gno cannot
  pass a `ProposalRequest` through a call); it is recorded as an error.
- A multi-file `MsgRun` uses the file that defines `main`. Other files are
  listed in the JSON but not replayed.
- The watcher reads only the first 5 list pages (50 latest proposals).
- Previewing needs the fork built by `scripts/fork.sh`; without `-dry` the
  runner resets and starts that local node per proposal, so run one watcher
  at a time. The watcher never refreshes the base: when `lag_blocks` grows,
  rebuild it with `scripts/fork.sh --refresh`.

## Verified live (2026-12-07, read-only)

`foresight watch -once -dry` against mainnet found proposals #0–#21,
verified each creation event, and extracted all 22 bodies (no failures);
#10 (block 486402) and #21 (block 2101426, ACTIVE at the time) are saved as
fixtures in `testdata/watch/`. Live tests:
`FORESIGHT_LIVE=1 go test ./internal/watch -run Live -v`.

## Verified live, not dry (2026-12-08)

`foresight watch -once -pages 1 -out .cache/watch-live2` previewed the five
latest proposals (#17–#21) on the local fork: 5/5 previewed, 0 failed, 2m19s,
one node at a time. Mainnet head 2,138,691, fork height 1,910,655 (228k blocks
behind, stale warning shown on every report). #17 and #18 show HIGH
`new-member`; #19 (a 2023 set_halt) fails because its halt height is already
past on the base; #21 fails at creation because the fork's signer is not in the
proposed run_submitters list. Notes and the raw log:
`docs/live/2026-12-08/06-watch.md`. Nothing was signed or sent to mainnet.
