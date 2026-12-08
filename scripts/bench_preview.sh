#!/usr/bin/env bash
# Measure how long a proposal preview takes, cold (a node started per preview)
# and warm (a node pre-started by `foresight warm`, see docs/fast-preview.md).
#
#   scripts/bench_preview.sh                    # cold x1, warm hits x2, burst x2
#   scripts/bench_preview.sh --warm -n 5
#   scripts/bench_preview.sh --cold -n 1 --proposal testdata/proposals/h720843_Set_validator_Mithrandir_to_voting_power.gno
#
# Columns, per run:
#   wall    whole command, seconds (includes waiting for a warm node)
#   total   the run's own total (create/vote + execute/snapshots; node up on cold)
#   node    "reset+up" seconds on the cold path, "warm" when the node was ready
#   setup   create+vote
#   run     execute+snapshots
#   peak    systemd's memory peak for that node unit
#
# The cold path uses the shared `foresight-preview` unit and port 26657, so it
# refuses to run while that unit is active (another agent's preview). The warm
# path uses foresight-warm-<n> and ports 26667/26677/..., never foresight-preview.
#
# "warm" rows pre-fill the pool first, so they measure a hit: the pool spent its
# ~14s node start in the background, before the run. "warm-burst" rows run back to back
# with no wait in between: that is the case where the next refill has not
# finished yet, so the second one waits for it. Both numbers are honest; the
# first is what a human or the watcher sees when previews are minutes apart.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

MODE=both
N=2
PROPOSAL="testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno"
WARM_SIZE=1
while [ $# -gt 0 ]; do
  case "$1" in
    --cold) MODE=cold; shift;;
    --warm) MODE=warm; shift;;
    --both) MODE=both; shift;;
    -n) N="$2"; shift 2;;
    --proposal) PROPOSAL="$2"; shift 2;;
    --warm-size) WARM_SIZE="$2"; shift 2;;
    *) echo "unknown arg $1" >&2; exit 2;;
  esac
done

BIN="$ROOT/bin/foresight"
[ -x "$BIN" ] || { echo "missing $BIN: (cd $ROOT && go build -o bin/foresight ./cmd/foresight)" >&2; exit 1; }
[ -d .cache/fork/base ] || { echo "missing .cache/fork/base: run scripts/fork.sh once" >&2; exit 1; }
[ -f "$PROPOSAL" ] || { echo "missing proposal $PROPOSAL" >&2; exit 1; }
[ -x bin/fsnode ] || { echo "missing bin/fsnode: run scripts/build-gno.sh && cp bin/gnoland bin/fsnode" >&2; exit 1; }

# Info level puts the startup marks in the node log ("Starting RPC HTTP
# server", "Timed out", "Committed state"); warn is the normal level.
export FORESIGHT_NODE_LOG="${FORESIGHT_NODE_LOG:-info}"

now() { date +%s%N; }
secs() { awk -v a="$1" -v b="$2" 'BEGIN{printf "%.2f", (b-a)/1e9}'; }

# peak_mem prints systemd's memory peak for a unit since a timestamp, or "-".
peak_mem() { # unit since
  journalctl --user -u "$1" --since "$2" --no-pager 2>/dev/null \
    | grep -oE '[0-9.]+[MG] memory peak' | tail -1 | sed 's/ memory peak//'
}

# tval returns one value (seconds, unit stripped) from the tool's timings line.
tval() { # name
  tr ',' '\n' | sed 's/^ *//' | awk -v k="$1" 'index($0,k)==1{print $2}' | tr -d 's'
}

printf '%-10s %-4s %-7s %-7s %-7s %-7s %-7s %-6s\n' mode run wall total node setup run peak

cold_ok=1
if [ "$MODE" != "warm" ] && systemctl --user is-active --quiet foresight-preview; then
  echo "foresight-preview is active: not measuring cold (another preview owns it)." >&2
  cold_ok=0
fi

run_one() { # label unit
  local label=$1 unit=$2 since wall0 wall1 out wall node
  since=$(date -u +"%Y-%m-%d %H:%M:%S")
  wall0=$(now)
  out=$("$BIN" preview -proposal "$PROPOSAL" -warm="$WARMFLAG" -warm-size="$WARM_SIZE" 2>&1 >/dev/null) || true
  wall1=$(now)
  wall=$(secs "$wall0" "$wall1")
  local tm total setup runv
  tm=$(printf '%s\n' "$out" | grep 'timings:' || true)
  total=$(printf '%s\n' "$tm" | tval total)
  setup=$(printf '%s\n' "$tm" | tval 'create+vote')
  runv=$(printf '%s\n' "$tm" | tval 'execute+snapshots')
  if printf '%s\n' "$tm" | grep -q "warm node"; then
    node=warm
  else
    node=$(printf '%s\n' "$tm" | sed -n 's/.*node up \([0-9.]*\)s.*/\1/p')
  fi
  RUN=$((RUN+1))
  printf '%-10s %-4s %-7s %-7s %-7s %-7s %-7s %-6s\n' \
    "$label" "$RUN" "${wall:-?}" "${total:-?}" "${node:-?}" "${setup:-?}" "${runv:-?}" \
    "$(peak_mem "$unit" "$since")"
  if printf '%s\n' "$tm" | grep -q "warm node" && [ -n "${total:-}" ]; then
    awk -v t="$total" 'BEGIN{exit !(t>5)}' && echo "  ^ warm run over the 5s target" >&2 || true
  fi
}

RUN=0
if [ "$MODE" != "warm" ] && [ "$cold_ok" = 1 ]; then
  WARMFLAG=false
  for i in $(seq 1 "$N"); do run_one cold foresight-preview; done
fi

if [ "$MODE" != "cold" ]; then
  WARMFLAG=true
  "$BIN" warm down -size "$WARM_SIZE" >/dev/null 2>&1 || true
  for i in $(seq 1 "$N"); do
    # Fill the pool before the run: the ~21s start happens here, off the clock.
    "$BIN" warm up -size "$WARM_SIZE" >/dev/null 2>&1 || true
    run_one warm "foresight-warm-$(( (i-1) % WARM_SIZE ))"
  done
  # Burst: no wait between previews. Run 1 is a hit (pool was filled above);
  # run 2 hits the refill window and waits for the background start.
  run_one warm-burst "foresight-warm-0"
  run_one warm-burst "foresight-warm-0"
fi

echo
echo "Reading the numbers:"
echo "  cold        node up was measured at 13.9-14.2s on this box (11-17s of"
echo "              app state load before RPC plus ~1-5s of consensus start-up),"
echo "              so a cold run's total was 21.8-22.2s."
echo "  warm        the node was ready before the run: total should be under 5s"
echo "              (a hit measured 4.17s)."
echo "  warm-burst  the previous preview's refill may still be running, so this"
echo "              row pays part of the start. That is the cost of two"
echo "              previews inside one refill window (~25s apart)."
echo
echo "To attribute the pre-RPC startup (needs the local gno pprof patch, see"
echo "scripts/gno-local.patch):"
echo "  FORESIGHT_PPROF=127.0.0.1:6060 bin/fsnode start ... &"
echo "  go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=20"
