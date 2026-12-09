#!/usr/bin/env bash
# Start one node on .cache/fork/base-exact, compare it with mainnet at the same
# height, stop it. This is the acceptance test for the exact-state fork:
# scripts/replay-exact.sh's output must boot and its pages/balances must match
# mainnet's at the last replayed height (1910636).
#
# usage: scripts/verify-exact.sh [height] [base]
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
source "$ROOT/scripts/env.sh"
cd "$ROOT"
F=.cache/fork
BASE="$F/base-exact"; GEN="$F/genesis_exact.json"; UNIT=foresight-exact
RUN="$F/exact-run"; NODE=127.0.0.1:26657
H="${1:-1910636}"
[ $# -ge 2 ] && BASE="$2"
[ -d "$BASE" ] || { echo "no base $BASE: run scripts/replay-exact.sh first" >&2; exit 1; }
[ -f "$GEN" ] || { echo "no genesis $GEN" >&2; exit 1; }

# One heavy node at a time (machine-wide), plus the port claim every cold node
# takes. Order matters: heavy first, port second, the same order as
# scripts/replay-exact.sh and scripts/fork.sh.
exec 9>"$F/heavy.lock"
flock -w 3600 9 || { echo "another heavy run holds $F/heavy.lock" >&2; exit 1; }
PLOCK="$(cold_lock_path 26657)"
exec 8>"$PLOCK"
flock -w 300 8 || { echo "another cold node holds port 26657" >&2; exit 1; }

GOMEMLIMIT_V="${FSNODE_GOMEMLIMIT:-6GiB}"
MEM_MAX="${FSNODE_MEMORY_MAX:-9000M}"
SWAP_MAX="${FSNODE_MEMORY_SWAP_MAX:-12G}"
LOG="$F/exact-node.log"
systemctl --user stop "$UNIT" 2>/dev/null || true
rm -rf "$RUN"; cp -a --reflink=always "$BASE" "$RUN"
: > "$LOG"
systemd-run --user --unit="$UNIT" --collect \
  --setenv=GOMAXPROCS=4 --setenv=GOGC=50 --setenv=GOMEMLIMIT="$GOMEMLIMIT_V" --setenv=GNOROOT="$GNOROOT" \
  -p Nice=5 -p MemoryMax="$MEM_MAX" -p MemorySwapMax="$SWAP_MAX" \
  -p StandardOutput=append:"$ROOT/$LOG" -p StandardError=append:"$ROOT/$LOG" \
  "$ROOT/bin/fsnode" start -data-dir "$ROOT/$RUN" -genesis "$ROOT/$GEN" \
  -skip-genesis-sig-verification -skip-failing-genesis-txs -log-level warn -log-format console
trap 'systemctl --user stop '"$UNIT"' 2>/dev/null || true' EXIT
t0=$(date +%s)
until curl -s -m2 "http://$NODE/status" >/dev/null; do
  systemctl --user is-active --quiet "$UNIT" || { echo "node died, see $LOG" >&2; tail -20 "$LOG"; exit 1; }
  [ $(( $(date +%s) - t0 )) -gt 900 ] && { echo "no RPC after 900s, see $LOG" >&2; exit 1; }
  sleep 2
done
H0=$(curl -s "http://$NODE/status" | jq -r .result.sync_info.latest_block_height)
echo "node up from $BASE in $(( $(date +%s) - t0 ))s at height $H0"
if [ "$H0" -lt 1910655 ]; then echo "height $H0 is below the base's 1910655" >&2; exit 1; fi
bash scripts/verify_fork.sh "$H" "http://$NODE"
