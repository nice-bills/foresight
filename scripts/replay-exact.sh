#!/usr/bin/env bash
# Replay every mainnet tx, in mainnet order, at its own height and time, with
# real gas and failed txs executed. One run produces both goals of
# docs/ambitious-core.md targets 1-2:
#
#   .cache/fork/base-exact   a node data dir whose state is the replayed chain
#                            at the last mainnet tx (a node starts on it, see
#                            scripts/fork.sh --base for the layout)
#   .cache/fork/exact/judge.jsonl  one JSON line per tx: our outcome, gas, error
#                            and events next to the source result (scripts/judge.py)
#
# Why chunked: InitChain replay is all-or-nothing (the node applies every
# genesis tx, then commits once). That died at 33k txs on 2026-11-29. Here each
# chunk is a separate fsreplay run on the same data dir: chunk 0 does
# InitGenesis, chunk k > 0 skips it (FORESIGHT_RESUME=1) because the state is
# already committed, and commits once. A crash costs one chunk, not the run.
#
# Resumable: .cache/fork/exact/progress.tsv lists the finished chunks. Re-run
# this script and it continues after the last one. The judge log is append-only
# and deduped by replay position downstream (off+ix), so a re-run chunk only
# adds duplicate lines.
#
# Nothing is sent anywhere. One node-heavy step at a time takes
# .cache/fork/heavy.lock, as fork.sh does.
#
# usage: scripts/replay-exact.sh [--chunk N] [--base PATH]
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
source "$ROOT/scripts/env.sh"
cd "$ROOT"
F=.cache/fork
X="$F/exact"
CHUNK="${FSNODE_CHUNK:-20000}"
BASE="$F/base-exact"
while [ $# -gt 0 ]; do case "$1" in
  --chunk) CHUNK="$2"; shift 2;;
  --base) BASE="$2"; shift 2;;
  *) echo "unknown arg $1" >&2; exit 2;;
esac; done

REPLAY="$F/replay-full.jsonl"
GEN="$F/gen-00.json"
mkdir -p "$X"

# --- memory guards, same shape as fork.sh -------------------------------------
GOMEMLIMIT_V="${FSNODE_GOMEMLIMIT:-8GiB}"
MEM_HIGH="${FSNODE_MEMORY_HIGH:-infinity}"
MEM_MAX="${FSNODE_MEMORY_MAX:-9800M}"
SWAP_MAX="${FSNODE_MEMORY_SWAP_MAX:-14G}"
NPROC="${FSNODE_GOMAXPROCS:-4}"
SKIP_UPGRADE="${FSNODE_SKIP_UPGRADE:-0}"
# The machine has one cold-node slot; other agents queue on the same lock, so a
# chunk may wait a long time before it runs. Set FSNODE_FLOCK_WAIT to change it.
FLOCK_WAIT="${FSNODE_FLOCK_WAIT:-7200}"
export FORESIGHT_REPLAY_FAILED=1
export FORESIGHT_SIG_GAS=1
export FORESIGHT_JUDGE_OUT="$ROOT/$X/judge.jsonl"
# Pin what produced the log: the binary's sha256 and every active FORESIGHT_*
# switch. Without it a run cannot say whether FORESIGHT_SIG_GAS was on (S2).
BIN_SHA="$(sha256sum "$ROOT/bin/fsreplay" 2>/dev/null | cut -d' ' -f1)"
[ -n "$BIN_SHA" ] || BIN_SHA="missing"
SWITCHES="$(env | grep '^FORESIGHT_' | sort | tr '\n' ';')"

# --- 0. inputs ----------------------------------------------------------------
if [ ! -s "$REPLAY" ]; then
  python3 -I scripts/make_replay.py "$REPLAY"
fi
[ -f "$F/validators.json" ] || cat > "$F/validators.json" <<'JSON'
[{"address":"g1x6gcfcrp4anz3hvjuemk5da0rqa99g0d8y3n83","pub_key":{"@type":"/tm.PubKeyEd25519","value":"Z2ONbQIUqFyTLgNLoY4KLi+UuVgaBD31YeJw/Rg53SE="},"power":"1000000","name":"foresight-local"}]
JSON

# --- 1. split the replay into chunks (by tx, not by height: the header height
# comes from each tx's metadata, so a chunk may split a block harmlessly) ------
N=$(( ( $(wc -l < "$REPLAY") + CHUNK - 1) / CHUNK ))
if [ ! -f "$X/chunks.ok" ] || [ "$(cat "$X/chunks.ok")" != "$N $CHUNK" ]; then
  echo "splitting $REPLAY into $N chunks of $CHUNK"
  # A different chunking invalidates the judge offsets too.
  rm -f "$X"/chunk-*.jsonl "$X"/gen-*.json "$X"/chunks.ok "$X"/progress.tsv \
    "$X"/judge.jsonl "$X"/run-*.log
  split -d -a 2 -l "$CHUNK" "$REPLAY" "$X/chunk-"
  for f in "$X"/chunk-*; do mv "$f" "$f.jsonl"; done
  for i in $(seq 0 $((N-1))); do
    k=$(printf "%02d" "$i")
    c="$X/chunk-$k.jsonl"
    if [ "$i" == 0 ]; then
      # chunk 0: mainnet balances (all 3.26M), the original genesis txs, then
      # the first slice of history.
      gentrim -genesis .cache/dl/genesis.json.gz -keep-all-balances \
        -txs "$c" -validators "$F/validators.json" -initial-height 1 \
        -out "$X/gen-$k.json" 2> "$X/gen-$k.log"
    else
      # chunk k: no balances (already committed), no genesis txs (applied in
      # chunk 0), only this slice.
      gentrim -genesis .cache/dl/genesis.json.gz -addrs /dev/null \
        -no-base-txs -txs "$c" -validators "$F/validators.json" \
        -initial-height 1 -out "$X/gen-$k.json" 2> "$X/gen-$k.log"
    fi
  done
  echo "$N $CHUNK" > "$X/chunks.ok"
  : > "$X/progress.tsv"
fi

# --- 2. replay chunks ---------------------------------------------------------
# One claim for the whole replay: the lock is held during every chunk run and
# not released between them (a release is a race another agent's job can win,
# and the replay would spend its time re-queuing). fork.sh takes the same file
# for its single run; nothing else may run a cold node while this one does.
D="$X/node"
exec 9>"$ROOT/$F/heavy.lock"
flock -w "$FLOCK_WAIT" 9 || { echo "another heavy run holds $F/heavy.lock; re-run later" >&2; exit 1; }
echo "heavy lock held"
done_n=0
if [ -s "$X/progress.tsv" ]; then done_n=$(tail -n1 "$X/progress.tsv" | cut -f1); fi
echo "resume: $done_n/$N chunks done"
for i in $(seq "$done_n" $((N-1))); do
  k=$(printf "%02d" "$i")
  if [ "$i" == 0 ]; then rm -rf "$D"; mkdir -p "$D"; cp -r data/local/node/secrets data/local/node/config "$D/"; fi
  export FORESIGHT_RESUME=1 FORESIGHT_JUDGE_CHUNK="$k"
  [ "$i" == 0 ] && export FORESIGHT_RESUME=0
  HB=""
  if [ "$i" == 0 ]; then HB="1910637:"; fi
  # The last chunk's version must map to the consensus shape's last block
  # height, or the node handshake replays a block against the replayed app and
  # panics on the app hash. base-full ends at 1910654; a freshly built base may
  # have made one more block, so allow the height to be set.
  if [ "$i" == $((N-1)) ]; then HB="${FSNODE_EXACT_HEIGHT:-1910654}:"; fi
  args=(-data-dir "$ROOT/$D" -genesis "$ROOT/$X/gen-$k.json" -log-level info
        -skip-upgrade-height "$SKIP_UPGRADE")
  [ -n "$HB" ] && args+=(-set-height-base "$HB")
  t0=$(date +%s)
  {
    echo "run info: bin/fsreplay sha256 $BIN_SHA"
    echo "run info: switches $SWITCHES"
  } >> "$X/run-$k.log"
  off=$(( i * CHUNK ))  # split -l CHUNK: every earlier chunk has exactly CHUNK lines
  echo "== chunk $k/$((N-1)): $(wc -l < "$X/chunk-$k.jsonl") txs at offset $off, genesis $(du -h "$X/gen-$k.json" | cut -f1)"
  # Crash window: fsreplay can commit and die before progress.tsv is written.
  # The run log is the evidence; trust it and skip the re-execution, which
  # would apply this chunk twice on state that already has it.
  if grep -q "chunk committed" "$X/run-$k.log" 2>/dev/null; then
    echo "chunk $k already committed (run-$k.log); recording it without re-running"
  else
  nice -n 5 systemd-run --user --scope \
      -p MemoryHigh="$MEM_HIGH" -p MemoryMax="$MEM_MAX" -p MemorySwapMax="$SWAP_MAX" \
      --setenv=GOMAXPROCS="$NPROC" --setenv=GOMEMLIMIT="$GOMEMLIMIT_V" \
      --setenv=GNOROOT="$GNOROOT" --setenv=FORESIGHT_RESUME="$FORESIGHT_RESUME" \
      --setenv=FORESIGHT_REPLAY_FAILED=1 --setenv=FORESIGHT_SIG_GAS="$FORESIGHT_SIG_GAS" \
      --setenv=FORESIGHT_JUDGE_OUT="$FORESIGHT_JUDGE_OUT" \
      --setenv=FORESIGHT_JUDGE_CHUNK="$k" --setenv=FORESIGHT_JUDGE_OFFSET="$off" \
      "$ROOT/bin/fsreplay" "${args[@]}" 2>&1 | tee "$X/run-$k.log" | grep -E "chunk committed|Genesis replay report|ERROR" || true
  if ! grep -q "chunk committed" "$X/run-$k.log"; then
    echo "chunk $k failed, see $X/run-$k.log" >&2
    exit 1
  fi
  fi
  printf '%s\t%s\t%s\n' "$i" "$(date +%s)" "$(grep -o 'app hash [0-9A-F]*' "$X/run-$k.log" | cut -d' ' -f3)" >> "$X/progress.tsv"
  echo "chunk $k done in $(( $(date +%s) - t0 ))s"
done

# --- 3. assemble base-exact ---------------------------------------------------
# The app DB holds the replayed state. The consensus state and block store are
# base-full's, which is the same chain shape (our single local validator, one
# committed block at 1910654): the app hash is rewritten to ours, everything
# else (validators, height, the signed seen-commit the node reconstructs on
# start) stays.
APP_HASH=$(tail -n1 "$X/progress.tsv" | cut -f3)
[ -n "$APP_HASH" ] || { echo "no app hash in progress.tsv" >&2; exit 1; }
# The consensus shape (state.db + blockstore.db) comes from a fork base built
# by scripts/fork.sh: same single local validator, same chain id, and a
# committed block at the height the last chunk maps to (1910654). base-full is
# the historical choice; base is the same shape and is the one a clean rebuild
# has, so prefer base-full when it exists and fall back to base.
SHAPE="${FSNODE_EXACT_SHAPE:-$F/base-full}"
[ -d "$SHAPE" ] || SHAPE="$F/base"
if [ ! -d "$SHAPE" ]; then
  echo "missing a consensus shape: neither $F/base-full nor $F/base exists" >&2
  exit 1
fi
echo "consensus shape: $SHAPE"
rm -rf "$BASE"; mkdir -p "$(dirname "$BASE")"
cp -a --reflink=always "$D" "$BASE"
rm -rf "$BASE/db/genesis-cache"
cp -a --reflink=always "$SHAPE/db/state.db" "$BASE/db/state.db"
cp -a --reflink=always "$SHAPE/db/blockstore.db" "$BASE/db/blockstore.db"
"$ROOT/bin/fsreplay" -patch-state -data-dir "$ROOT/$BASE" -app-hash "$APP_HASH"
# A genesis for starting the node on the base: no txs, no balances (they are in
# the app DB), initial_height one past the last mainnet height.
gentrim -genesis .cache/dl/genesis.json.gz -addrs /dev/null -no-base-txs \
  -validators "$F/validators.json" -initial-height 1910637 -out "$F/genesis_exact.json" \
  2> "$F/genesis_exact.log"
du -sh "$BASE"
echo "base-exact ready: $BASE (genesis $F/genesis_exact.json)"
echo "judge log: $X/judge.jsonl ($(wc -l < "$X/judge.jsonl" 2>/dev/null || echo 0) lines)"
echo "binary sha256 $BIN_SHA; switches $SWITCHES" | tee "$X/run-info.txt"
