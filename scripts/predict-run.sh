#!/usr/bin/env bash
# Run the backtest end to end against a fork base: one node up, predict every corpus,
# print the hit-rate tables, node down. Resumable: re-running continues where it stopped.
#
#   scripts/predict-run.sh                       # .cache/fork/base (preview base), all corpora
#   scripts/predict-run.sh --base .cache/fork/base-allbal \
#     --genesis .cache/fork/genesis_allbal.json --restart   # the all-balances backtest base
#
# --restart deletes the prediction files first: use it whenever the fork base changed,
# because predictions from different fork heights must not be mixed (docs/backtest.md).
# Needs: bin/fsnode, bin/foresight, bin/gnokey, data/tx-exports, data/heights.jsonl.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
source "$ROOT/scripts/env.sh"
cd "$ROOT"
F=.cache/fork
BASE="$F/base"; GENESIS="$F/genesis_full.json"; UNIT=foresight-predict; OUT=data/backtest
CORPORA="failed govdao"
RESTART=(); LIMIT=(); TIMEOUT=45s
while [ $# -gt 0 ]; do case "$1" in
  --base) BASE="$2"; shift 2;;
  --genesis) GENESIS="$2"; shift 2;;
  --unit) UNIT="$2"; shift 2;;
  --out) OUT="$2"; shift 2;;
  --timeout) TIMEOUT="$2"; shift 2;;
  --limit) LIMIT=(-limit "$2"); shift 2;;
  --corpora) CORPORA="$2"; shift 2;;
  --restart) RESTART=(-restart); shift;;
  *) echo "unknown arg $1" >&2; exit 2;;
esac; done
[ -d "$BASE" ] || { echo "no base $BASE: run scripts/fork.sh first" >&2; exit 1; }
[ -f "$GENESIS" ] || { echo "no genesis $GENESIS (must match $BASE)" >&2; exit 1; }
mkdir -p "$OUT"
RUN="$F/predict-run"
LOG="$OUT/node.log"
NODE=127.0.0.1:26657
now() { date +%s; }

# The prediction node loads the same state as the build node. Keep the same memory guard:
# a Go soft heap cap plus a cgroup ceiling, so a keep-all-balances base spills to swap
# instead of freezing the desktop. Node startup has to replay the handshake and can take
# minutes on a big base; RPC silence during it is not a failure.
GOMEMLIMIT_V="${FSNODE_GOMEMLIMIT:-5GiB}"
MEM_HIGH="${FSNODE_MEMORY_HIGH:-5500M}"
MEM_MAX="${FSNODE_MEMORY_MAX:-7000M}"
SWAP_MAX="${FSNODE_MEMORY_SWAP_MAX:-8G}"
NPROC="${FSNODE_GOMAXPROCS:-2}"          # predict runs one query at a time
NODE_WAIT="${FSNODE_NODE_WAIT:-1800}"    # seconds until RPC must answer
rss() { ps -o rss= -p "$(pgrep -x fsnode | head -1)" 2>/dev/null | awk '{printf "%.0f MiB", $1/1024}'; }

# The predict node shares port 26657 with preview and watch, so hold the same
# machine-wide cold claim they take before touching that port. Keyed on the
# port, not this script's own data dir or checkout.
LOCK="$(cold_lock_path 26657)"
exec 9>"$LOCK"
flock -w 300 9 || { echo "another foresight run holds $LOCK; wait for it to finish" >&2; exit 1; }

# 1. a throw-away copy of the base, one node on it (read-only simulation traffic)
systemctl --user stop "$UNIT" 2>/dev/null || true
rm -rf "$RUN"; cp -a --reflink=always "$BASE" "$RUN"
: > "$LOG"
systemd-run --user --unit="$UNIT" --collect \
  --setenv=GOMAXPROCS="$NPROC" --setenv=GOGC=50 --setenv=GOMEMLIMIT="$GOMEMLIMIT_V" --setenv=GNOROOT="$GNOROOT" \
  -p Nice=5 -p MemoryHigh="$MEM_HIGH" -p MemoryMax="$MEM_MAX" -p MemorySwapMax="$SWAP_MAX" \
  -p StandardOutput=append:"$ROOT/$LOG" -p StandardError=append:"$ROOT/$LOG" \
  "$ROOT/bin/fsnode" start -data-dir "$ROOT/$RUN" -genesis "$ROOT/$GENESIS" \
  -skip-genesis-sig-verification -skip-failing-genesis-txs -log-level warn -log-format console >/dev/null
t0=$(now); i=0
until curl -s -m2 "http://$NODE/status" >/dev/null; do
  systemctl --user is-active --quiet "$UNIT" || { echo "node died, see $LOG" >&2; exit 1; }
  elapsed=$(( $(now) - t0 ))
  if [ "$elapsed" -gt "$NODE_WAIT" ]; then
    echo "no RPC after ${elapsed}s (rss $(rss)), see $LOG" >&2; systemctl --user stop "$UNIT"; exit 1
  fi
  i=$((i + 1)); [ $((i % 12)) -eq 0 ] && echo "  ${elapsed}s: RPC not up yet, rss $(rss)"
  sleep 5
done
echo "node up from $BASE in $(( $(now) - t0 ))s; height $(curl -s "http://$NODE/status" | jq -r .result.sync_info.latest_block_height)"

stop() { systemctl --user stop "$UNIT" 2>/dev/null || true; }
trap stop EXIT

# 2. predict each corpus
TRUTH=(); PRED=(); SKIP=()
for c in $CORPORA; do
  corpus="data/corpus/$c.jsonl"; pred="$OUT/$c.preds.jsonl"
  t=$(now)
  foresight predict -corpus "$corpus" -out "$pred" -node "$NODE" -timeout "$TIMEOUT" "${RESTART[@]}" "${LIMIT[@]}"
  echo "$c: $(($(now) - t))s" | tee -a "$OUT/timings.txt"
  TRUTH+=(-truth "$corpus"); PRED+=(-pred "$pred")
  [ -s "$pred.skipped.jsonl" ] && SKIP=(-skipped "$pred.skipped.jsonl")
done

# 3. one confusion matrix over every corpus predicted, plus one table per corpus
foresight backtest "${TRUTH[@]}" "${PRED[@]}" "${SKIP[@]}" | tee "$OUT/combined.table.md"
for c in $CORPORA; do
  foresight backtest -truth "data/corpus/$c.jsonl" -pred "$OUT/$c.preds.jsonl" \
    -skipped "$OUT/$c.preds.jsonl.skipped.jsonl" | tee "$OUT/$c.table.md"
done

echo "total $(($(now) - t0))s (node start included); tables in $OUT/" | tee -a "$OUT/timings.txt"
