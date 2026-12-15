#!/usr/bin/env bash
# Preview what one tx / one GovDAO proposal changes, on a throw-away copy of the forked mainnet.
#
#   scripts/preview.sh --proposal body.gno [--title T] [--page pkg:path]... [--addr g1..]...
#   scripts/preview.sh --tx body.gno       [--title T] ...      (plain MsgRun from local key fs1)
#
# For an arbitrary unsigned MsgCall/MsgSend (and the ordinary, non-member
# stand-in key fsuser), use `foresight preview -tx|-msg-call` instead: this
# script's --tx mode signs as fs1, which is a GovDAO T1 member on the fork.
#
# --proposal: body.gno is a MsgRun that CREATES the proposal (e.g. a body from data/corpus/govdao.jsonl).
#             Then the 3 local T1 keys vote YES and fs1 executes it.
# Output: note markdown on stdout; before/after JSON + timings in .cache/preview/<stamp>/.
# Needs .cache/fork/base (scripts/fork.sh). Uses systemd user unit "foresight-preview", port 26657.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
source "$ROOT/scripts/env.sh"
cd "$ROOT"
F=.cache/fork; UNIT=foresight-preview
KEYHOME="$ROOT/data/local/keys"; CHAIN=gnoland-1; REMOTE=127.0.0.1:26657; RPC=http://$REMOTE
MODE=""; BODY=""; TITLE="transaction"; PAGES=(); ADDRS=()
while [ $# -gt 0 ]; do case "$1" in
  --proposal) MODE=proposal; BODY="$2"; shift 2;;
  --tx) MODE=tx; BODY="$2"; shift 2;;
  --title) TITLE="$2"; shift 2;;
  --page) PAGES+=("$2"); shift 2;;
  --addr) ADDRS+=("$2"); shift 2;;
  *) echo "unknown arg $1" >&2; exit 2;; esac; done
[ -n "$MODE" ] && [ -f "$BODY" ] || { sed -n 2,10p "$0"; exit 2; }
[ -d "$F/base" ] || { echo "no $F/base: run scripts/fork.sh first" >&2; exit 1; }

# One cold node at a time: port 26657 and the foresight-preview unit are shared
# with `foresight preview`, `foresight watch`, predict-run.sh and fork.sh. The
# flock is the same machine-wide claim the Go preview takes (one lock per port,
# not per checkout), so no run can Reset another's node mid-run.
LOCK="$(cold_lock_path 26657)"
exec 9>"$LOCK"
flock -w 300 9 || { echo "another foresight run holds $LOCK; wait for it to finish" >&2; exit 1; }

now() { date +%s%N; }
T0=$(now); declare -A T
lap() { T[$1]=$(awk -v a="$(now)" -v b="$T0" 'BEGIN{printf "%.1f",(a-b)/1e9}'); }
addr() { gnokey list -home "$KEYHOME" | awk -v k=" $1 " 'index($0,k){print $6}'; }
gk() { gnokey "$@" -insecure-password-stdin -home "$KEYHOME" <<< "" ; }
run_body() { # key file
  gnokey maketx run -gas-fee 1000000ugnot -gas-wanted 200000000 -broadcast -chainid $CHAIN -remote $REMOTE \
    -insecure-password-stdin -home "$KEYHOME" "$1" "$2" <<< "" 2>&1; }
call() { # key func args...
  local key=$1 fn=$2; shift 2; local a=(); for x in "$@"; do a+=(-args "$x"); done
  gnokey maketx call -pkgpath gno.land/r/gov/dao -func "$fn" "${a[@]}" -gas-fee 1000000ugnot -gas-wanted 100000000 \
    -broadcast -chainid $CHAIN -remote $REMOTE -insecure-password-stdin -home "$KEYHOME" "$key" <<< "" 2>&1; }

OUT=".cache/preview/$(date +%Y%m%d-%H%M%S)"; mkdir -p "$OUT"
A1=$(addr fs1); A2=$(addr fs2); A3=$(addr fs3)
PAGES=('gno.land/r/gov/dao:' 'gno.land/r/gov/dao/memberstore/v0:members' 'gno.land/r/sys/validators/v2:' "${PAGES[@]}")
SNAP=(-rpc $RPC); for p in "${PAGES[@]}"; do SNAP+=(-page "$p"); done
for a in "$A1" "$A2" "$A3" "${ADDRS[@]}"; do SNAP+=(-addr "$a"); done

# 1. fresh copy of the pristine state (reflink on btrfs, plain copy elsewhere)
# and start the node. In containers without systemd, run fsnode as a child
# process and manage it by PID.
USE_DIRECT="${FORESIGHT_NO_SYSTEMD:-0}"
if [ "$USE_DIRECT" != 1 ] && ! command -v systemd-run >/dev/null 2>&1; then USE_DIRECT=1; fi
NODE_PID=""
node_stop() {
  if [ "$USE_DIRECT" = 1 ]; then
    if [ -n "$NODE_PID" ] && kill -0 "$NODE_PID" 2>/dev/null; then
      kill -TERM "$NODE_PID" 2>/dev/null || true
      for _ in $(seq 1 50); do kill -0 "$NODE_PID" 2>/dev/null || break; sleep 0.2; done
      kill -KILL "$NODE_PID" 2>/dev/null || true
      wait "$NODE_PID" 2>/dev/null || true
    fi
    NODE_PID=""
  else
    systemctl --user stop $UNIT 2>/dev/null || true
  fi
}
if [ "$USE_DIRECT" = 1 ]; then trap node_stop EXIT; fi
node_stop
BASE_SRC="$F/base"; [ -L "$BASE_SRC" ] && BASE_SRC="$(readlink -f "$BASE_SRC")"
FSTYPE=$(stat -f -c %T "$BASE_SRC" 2>/dev/null || true)
if [ -n "$FSTYPE" ] && [ "$FSTYPE" != "btrfs" ] && [ "$FSTYPE" != "xfs" ]; then
  echo "note: $BASE_SRC is on $FSTYPE, which may not support reflinks; copying the fork base (slow)" >&2
fi
rm -rf .cache/fork/run; cp -a --reflink=auto "$BASE_SRC" .cache/fork/run
lap reset
if [ "$USE_DIRECT" = 1 ]; then
  (
    export GOMAXPROCS=3 GNOROOT="$ROOT/.cache/gno"
    exec "$ROOT/bin/fsnode" start -data-dir "$ROOT/.cache/fork/run" -genesis "$ROOT/$F/genesis_full.json" \
      -skip-genesis-sig-verification -skip-failing-genesis-txs -log-level warn -log-format console
  ) >> "$OUT/node.log" 2>&1 &
  NODE_PID=$!
else
  systemd-run --user --unit=$UNIT --collect --setenv=GOMAXPROCS=3 --setenv=GNOROOT="$ROOT/.cache/gno" \
    -p StandardOutput=append:"$ROOT/$OUT/node.log" -p StandardError=append:"$ROOT/$OUT/node.log" \
    "$ROOT/bin/fsnode" start -data-dir "$ROOT/.cache/fork/run" -genesis "$ROOT/$F/genesis_full.json" \
    -skip-genesis-sig-verification -skip-failing-genesis-txs -log-level warn -log-format console >/dev/null
fi
TRIES=0
until curl -s -m1 $RPC/status >/dev/null; do
  if [ "$USE_DIRECT" = 1 ] && { ! kill -0 "$NODE_PID" 2>/dev/null || [ "$(ps -o stat= -p "$NODE_PID" 2>/dev/null | tr -d " ")" = "Z" ]; }; then
    echo "preview node died; see $OUT/node.log" >&2; tail -20 "$OUT/node.log" >&2 || true; exit 1
  fi
  TRIES=$((TRIES + 1))
  [ "$TRIES" -gt 300 ] && { echo "preview node did not answer in 90s; see $OUT/node.log" >&2; node_stop; exit 1; }
  sleep 0.3
done
lap node_up

# 2. before
foresight snapshot "${SNAP[@]}" > "$OUT/before.json"; lap before

# 3. the tx / proposal
if [ "$MODE" == tx ]; then
  run_body fs1 "$BODY" > "$OUT/tx.log"
else
  run_body fs1 "$BODY" > "$OUT/create.log"
  PID=$(curl -s "$RPC/abci_query?path=%22vm/qrender%22&data=0x$(printf 'gno.land/r/gov/dao:' | od -An -v -tx1 | tr -d ' \n')" \
        | jq -r '.result.response.ResponseBase.Data' | base64 -d | grep -o 'Prop #[0-9]*' | head -1 | tr -dc 0-9)
  echo "proposal id: $PID" | tee "$OUT/proposal_id"
  for k in fs1 fs2 fs3; do call $k MustVoteOnProposalSimple "$PID" YES > "$OUT/vote_$k.log" || true; done
  call fs1 ExecuteProposal "$PID" > "$OUT/execute.log" || true
fi
lap tx

# 4. after + note
foresight snapshot "${SNAP[@]}" > "$OUT/after.json"; lap after
foresight note -before "$OUT/before.json" -after "$OUT/after.json" -title "$TITLE" | tee "$OUT/note.md"
node_stop
lap total
echo "timings(s): ${T[reset]} reset, ${T[node_up]} node_up, ${T[before]} before, ${T[tx]} tx, ${T[after]} after, ${T[total]} total (cumulative)" | tee "$OUT/timings.txt" >&2
