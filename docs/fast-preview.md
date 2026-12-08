# Fast preview: a warm node behind a flag

Goal (from `docs/plan.md`): preview any mainnet transaction in under 5 seconds.

Today a proposal preview takes 28.5-30.6s wall, of which 21-24s is "node up"
(`docs/examples/README.md`). This note records what that 21s is, why the two
obvious fixes do not work, and the one that does: **keep a node already started
on the base state, hand it to the next preview, and refill it in the
background** (`foresight preview -warm`, `internal/warm`).

## What the 21-24s is

Measured on this machine, from the node's own log and systemd:

| Part | Time | Evidence |
|---|---|---|
| Reflink copy of the base (0.1s) | 0.1s | `docs/examples/README.md` |
| App DB open, state load, genesis doc, ABCI handshake, **before the RPC listens** | **11-17s** | `.cache/preview/*/node.log`: gnolang.db pebble WAL line to blockstore.db WAL line: 17s, 14s, 14s, 11s on four runs |
| Consensus start-up to the first block | ~5s (Nov 29 build), ~1s with `timeout_commit = "1s"` | `build.log`: `Timed out {"dur": "4.989378715s", "step": "RoundStepNewHeight"}`; `state.go` sets `StartTime = Commit(now)` when `CommitTime` is zero, and `Commit(t) = t + TimeoutCommit` |
| `Start` waits for **two** heights | one extra block | `internal/fork/node.go`, `first`/`h > first` |

Things that are *not* the cost, measured directly against the base DB copy:

- **Genesis parsing**: 0.32-0.38s (token-level walk of the 22.9MB
  `genesis_full.json`, the same `app_state` skip the streaming loader does).
  The parsed cache in `db/genesis-cache` is warm; the loader only hashes and
  walks.
- **Store load**: bptree latest-version load with the fast index on, at height
  1910638: **<1ms**. The fork is small (72k keys, 30MB of SSTs).
- **Disk**: pebble open 2ms; a full key scan of the 118MB app DB 0.22s. NVMe.

What it *is*: CPU inside gno's app/node init (`gnoland.NewApp` +
`node.NewNode` + handshake). systemd records `Consumed 30.9s CPU time over
28.4s wall clock time, 2G memory peak` for one preview, so the run is
CPU-bound, not I/O-bound. Foresight is a pure-stdlib client that drives
`bin/fsnode` over RPC; it cannot shorten that code path without patching gno,
so the only way to remove it from the request is **not to run it then**.

## The three candidate designs

### A. One long-lived node, rolled back per preview — rejected

Would be instant, but gno/tm2 has no rollback:

- `grep -rn rollback tm2/pkg/bft gno.land/cmd` finds nothing; there is no
  `rollback` command and no store rewind (`SaveBlock` only).
- The bptree store refuses version rewind: `LoadVersionForOverwriting ... is
  not supported — it would leak values and nodes`
  (`tm2/pkg/bptree/mutable_tree.go`).
- Rewinding correctly would also have to undo the consensus WAL, the privval
  sign state, the mempool, `state.db` and `blockstore.db`, *while the node is
  running*. A bug there does not fail loudly: it previews on the wrong state,
  which is worse than slow.

The only safe "reset" is stop + fresh copy, which is what happens today, so A
degenerates into "stop and restart", i.e. no gain.

### B. A pool of pre-started nodes — chosen

Each preview still gets a **fresh copy of the base state** (so correctness is
identical to the cold path: no drift, no rollback, no cross-preview state),
but the copy was made and the node was started *before* the request arrived.
After a preview the node is destroyed (its state is dirty) and a replacement is
refilled in the background under its own systemd unit.

Memory is the constraint and it is measured: **~2GB peak per node** (systemd,
above), on a 10GB box that often has 1-2GB free. So the default pool is
**one** slot; `-warm-size 2` exists but is opt-in and documented as ~4GB.

### C. Profile and cut the 21s — partially adopted

- The 11-17s pre-RPC init is inside gno; no client-side flag reaches it. This
  is why C cannot be the primary answer.
- The consensus part *can* be cut, and is: warm nodes (and `-fast-blocks` on
  the cold path) set `skip_timeout_commit = true`, `timeout_commit = 100ms`,
  `timeout_propose = 100ms`. That removes the multi-second wait for the first
  block and makes each transaction confirm in one short block instead of ~1s
  (create + 3 votes + execute is 5 blocks: ~5s with 1s blocks).
- `create_empty_blocks_interval = "1s"` keeps that from becoming a busy loop:
  an idle pooled node makes one empty block per second, and the mempool wakes
  consensus immediately when a transaction arrives, so previews are not
  delayed.

## How the warm pool works

`internal/warm`, one slot per pre-started node:

```
.cache/fork/warm/0/lock       flock: held for a whole lease or refill
.cache/fork/warm/0/slot.json  {"state":"ready|busy|starting|empty","rpc":...}
.cache/fork/warm/0/run/       node data dir: reflink copy of .cache/fork/base
.cache/fork/warm/0/node.log   the node's log
```

- **Slots** (`warm.Slot`) start at ports 26667/26666 and step by 10, so a warm
  node never takes 26657/26656 — the cold path keeps those. Units are
  `foresight-warm-<n>`; the pool never touches `foresight-preview`.
- **Lease**: `Pool.Acquire` takes the slot's `flock`, re-checks it is `ready`,
  writes `busy` and returns it. The flock is the authority, not the state
  file: a killed preview leaves the file saying `busy`, but the kernel drops
  the lock, and the next `Acquire` discards that node and refills.
- **No daemon**: `foresight preview -warm` leases; on exit `Lease.Release`
  stops the unit, deletes the copy, and queues
  `foresight warm refill -slot N` as a detached `systemd-run --user
  --unit=foresight-warm-refill-N` unit, so the refill outlives the CLI. The
  next preview finds it ready.
- **First preview after the pool is empty** pays one start (~21s) inside
  `Acquire`, and prints `warm: refilling slot 0`. Everything after that is a
  hit, as long as the previous refill had ~21s to finish.
- **Fallback**: if the pool cannot produce a node (`-warm-wait`, default 5m),
  the preview runs cold and says so; `-warm-fallback=false` makes it fail
  instead.

`internal/preview.Runner.Warm` is the seam: when set, the runner skips
`Node.Reset`/`Start`/`Stop` and points gnokey at the lease's port. It is an
interface (`URL()`, `Remote()`), so the wiring is tested with a fake and a nil
`Node`.

## Expected timings

| Run | Node | Expected |
|---|---|---|
| cold, as today | 12-17s pre-RPC + ~1-5s consensus | 28-31s |
| cold, `-fast-blocks` | same start, ~0.2s consensus | 22-26s |
| warm, first (pool empty) | 21s paid inside `Acquire` | ~26-31s, then refill |
| warm, hit | 0s | **~3.5-5s** |
| warm, second within the refill window (~21s) | waits for the refill | ~21-26s |

The remaining fixed cost inside a warm run is `Proposal`'s 2.5s
`time.Sleep` before the "after" snapshot, which lets the end-of-block validator
update land. It is deliberately *not* optimized away: a note that misses a
validator change is a wrong note. If warm runs measure above 5s, that sleep is
the first thing to replace with a wait for two committed blocks, not to delete.

## Measured 2026-12-08

`scripts/bench_preview.sh`, proposal h486402 on the rebuilt base: cold 21.8 and
22.2s wall (node up 13.9-14.2s, 2G peak), **warm hit 4.17s wall / 4.1s tool
time** (1.9G peak), and a warm run that has to wait for the refill 17.8-20.1s
wall. Full table: `docs/live/2026-12-08/05-bench.md`.

## How to measure

```bash
cd /home/bills/code/foresight
go build -o bin/foresight ./cmd/foresight
scripts/bench_preview.sh              # cold x2, warm hits x2, burst x2
scripts/bench_preview.sh --warm -n 5  # warm only, no foresight-preview involved
```

The script prints wall time, the tool's own timings, and systemd's memory peak
per run, and contrasts hits with back-to-back "burst" runs. It refuses to
measure the cold path while `foresight-preview` is active (another agent or
preview owns it) and exports `FORESIGHT_NODE_LOG=info` so the startup marks
land in the node log.

For a per-process profile of the 11-17s (needs the local gno patch,
`scripts/gno-local.patch`, which adds a `FORESIGHT_PPROF` endpoint):

```bash
FORESIGHT_PPROF=127.0.0.1:6060 bin/fsnode start ... &
go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=20
```

## Operating it

```bash
foresight warm status      # slot, state, rpc, height
foresight warm up          # fill the pool now (blocks ~21s per slot)
foresight warm down        # stop every slot and delete its copy
foresight preview -proposal body.gno -warm
```

- Disk: 153MB per slot (the base copy), reflinked, deleted after each preview.
- RAM: ~2GB peak per slot, ~0 while empty.
- Every node uses the fork's single local validator key. Two slots run with the
  same key at different heights, which is harmless on this throw-away chain
  (no peers, no real chain), and the note never reports validator changes for
  the preview's own keys.
- A pooled node advances with empty blocks while it waits (one per second with
  the idle interval). That is the same state plus block height, and notes
  normalise the "height N" line, so a diff is unaffected; an absolute value a
  real realm renders from block time (a countdown, say) can differ from a
  just-started node. Nothing in the current notes reads one, but it is the one
  semantic difference from the cold path.
- A slot that sits warm for a long time grows slowly (one empty block per
  second, a few KB); `warm down` removes it. Reflink copies cost no extra disk
  until the node writes.
- Rollback: drop `-warm` (or `-warm-fallback=false` + `warm down`). The cold
  path is unchanged.

## Open question

The 11-17s pre-RPC init is the real target and it is inside gno. The next step
that would actually reach "any tx in under 5 seconds" is not a pool of
processes but an **in-process fork** (import the base state into an app
instance and run the tx without consensus), which is what `gnodev`-style
tooling does. That is a project, not a flag; this change removes the cost from
the request without waiting for it.
