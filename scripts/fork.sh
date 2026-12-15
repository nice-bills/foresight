#!/usr/bin/env bash
# Build (or refresh) the local fork of gno.land mainnet.
#
#   scripts/fork.sh            build the SLIM base if missing (~3 min): governance-faithful, see below
#   scripts/fork.sh --full     replay ALL 351k txs (hours; exact balances + every realm)
#   scripts/fork.sh --refresh  re-fetch heights (new blocks), rebuild replay + genesis, replay again
#   scripts/fork.sh --base .cache/fork/base-backtest --genesis .cache/fork/genesis_backtest.json \
#     --unit foresight-fork-backtest --extra-balances .cache/fork/corpus_bal.txt
#                              backtest base: SLIM replay + a balance for every corpus signer
#                              that genesis does not have. The default .cache/fork/base is
#                              left untouched, so previews keep working.
#   scripts/fork.sh --keep-balances
#                              keep every genesis balance (3.26M). Builds, but needs >5 GB
#                              RSS; see docs/backtest.md §5.3.
# SLIM keeps deploys/enables/runs + calls into r/gov, r/sys, r/gnops and drops bank sends and other
# realms' calls (games, gnoswap, ...). GovDAO, memberstore, validators, valopers match mainnet exactly;
# balances and non-governance realms do not.
#
# Result: .cache/fork/base/  = pristine node data dir (state right after the last replayed block,
#                              GovDAO T1 swapped to the local test keys). preview.sh copies it
#                              (btrfs reflink, instant) for every preview. --base/--genesis move both
#                              the data dir and the genesis that matches it, so variants can coexist.
# Needs: data/tx-exports (git clone of gnolang/tx-exports, mainnet.gno.land), .cache/dl/genesis.json.gz,
#        bin/{gnoland,gnokey,gentrim}, a gnokey home with the test keys (data/local/keys).
# Takes ~3 min for the slim base; --full replays every tx and takes hours (docs/replay-findings.md).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
source "$ROOT/scripts/env.sh"
cd "$ROOT"
F=.cache/fork
UNIT=foresight-fork
BASE="$F/base"; GENESIS="$F/genesis_full.json"; KEEP_ALL=0; EXTRA_BAL=()

REFRESH=0; FULL=0
while [ $# -gt 0 ]; do case "$1" in
  --refresh) REFRESH=1; shift;;
  --full) FULL=1; shift;;
  --base) BASE="$2"; shift 2;;
  --genesis) GENESIS="$2"; shift 2;;
  --unit) UNIT="$2"; shift 2;;
  --keep-balances) KEEP_ALL=1; shift;;
  --extra-balances) EXTRA_BAL+=("$2"); shift 2;;
  *) echo "unknown arg $1" >&2; exit 2;;
esac; done
SLIM=(--slim); TOPUP=(-topup "$F/replay.jsonl.topup"); GOGC_V=100
if [ "$FULL" == 1 ]; then SLIM=(); TOPUP=(); GOGC_V=50; KEEP_ALL=0; fi
if [ "$KEEP_ALL" == 1 ]; then GOGC_V=50; fi
if [ -d "$BASE" ] && [ "$REFRESH" == 0 ]; then echo "base exists: $BASE (use --refresh to rebuild)"; exit 0; fi

# --- validate ignored inputs early -------------------------------------------------------------
# A fresh clone has none of these (they live under gitignored data/ and .cache/).
# Fail before touching the port, the base, or bin/fsnode, with a plain message.
missing_input() {
  echo "fork input missing: $1" >&2
  echo "  run 'foresight setup' (or 'bash scripts/prepare-inputs.sh') to fetch or create it" >&2
  exit 1
}
need_file() { [ -s "$1" ] || missing_input "$1"; }
need_dir() { [ -d "$1" ] || missing_input "$1"; }
need_dir .cache/gno/gno.land
need_file bin/gnoland
need_file bin/gnokey
need_file bin/gentrim
need_dir data/tx-exports/mainnet.gno.land
compgen -G 'data/tx-exports/mainnet.gno.land/backup_*.jsonl' >/dev/null || \
  missing_input "mainnet tx export files under data/tx-exports/mainnet.gno.land"
need_file .cache/dl/genesis.json.gz
need_file data/heights.jsonl
need_file data/corpus/govdao.jsonl
need_file .cache/work/addrs_all.txt
need_file data/local/node/config/config.toml
need_file data/local/node/secrets/priv_validator_key.json
need_file data/local/node/secrets/priv_validator_state.json
need_file data/local/node/secrets/node_key.json
need_dir data/local/keys
for key in fs1 fs2 fs3; do
  "$ROOT/bin/gnokey" list -home data/local/keys 2>/dev/null \
    | awk -v n=" $key " 'index($0,n){found=1} END{exit !found}' || \
    missing_input "local test key '$key' in data/local/keys"
done
mkdir -p "$F"; rm -f bin/fsnode; cp bin/gnoland bin/fsnode

# --- one cold node at a time -------------------------------------------------------------------
# The build node shares port 26657 (and the unit/port with preview, watch and
# predict, whichever --unit is used). Take the same machine-wide claim they take
# before touching the port or the base, so a preview can never copy or read the
# base while this script replaces it, and this script never trusts a preview
# node's /status for its own build.
LOCK="$(cold_lock_path 26657)"
exec 9>"$LOCK"
flock -w 300 9 || { echo "another foresight run holds $LOCK; stop it and retry" >&2; exit 1; }

# --- node memory guard -------------------------------------------------------------------------
# A keep-all-balances genesis makes the node hold 3.26M accounts: ~5 GB RSS and a long
# commit of the first block. Run it under a Go soft heap cap and a cgroup ceiling so it
# spills into swap instead of taking the desktop down with it. Measured on this 10 GB box:
# InitChain 5m17s, peak RSS 5.3 GB, first commit several minutes; RPC answers only after
# InitChain, so wait and watch RSS in the log, never a short curl timeout.
GOMEMLIMIT_V="${FSNODE_GOMEMLIMIT:-5GiB}"
MEM_HIGH="${FSNODE_MEMORY_HIGH:-5500M}"
MEM_MAX="${FSNODE_MEMORY_MAX:-7000M}"
SWAP_MAX="${FSNODE_MEMORY_SWAP_MAX:-8G}"
NPROC="${FSNODE_GOMAXPROCS:-4}"
INITCHAIN_WAIT="${FSNODE_INITCHAIN_WAIT:-1800}"  # seconds until RPC must answer
BLOCK_WAIT="${FSNODE_BLOCK_WAIT:-900}"          # seconds until the first block must commit
rss() {
  local pid
  if [ "${USE_DIRECT:-0}" = 1 ] && [ -n "${NODE_PID:-}" ]; then pid="$NODE_PID"; else pid="$(pgrep -x fsnode | head -1)"; fi
  [ -n "$pid" ] && ps -o rss= -p "$pid" 2>/dev/null | awk '{printf "%.0f MiB", $1/1024}'
}

# --- 0. test keys (addresses of fs1..fs3 in data/local/keys) -----------------------------------
KEYHOME="$ROOT/data/local/keys"
K1=$("$ROOT/bin/gnokey" list -home "$KEYHOME" | awk '/ fs1 /{print $6}')
K2=$("$ROOT/bin/gnokey" list -home "$KEYHOME" | awk '/ fs2 /{print $6}')
K3=$("$ROOT/bin/gnokey" list -home "$KEYHOME" | awk '/ fs3 /{print $6}')
if [ -z "$K1" ] || [ -z "$K2" ] || [ -z "$K3" ]; then
  missing_input "could not read fs1..fs3 addresses from data/local/keys"
fi
echo "keys: $K1 $K2 $K3"

# --- 1. heights + results from the public indexer (resumable) ----------------------------------
if [ "$REFRESH" == 1 ] || [ ! -s data/heights.jsonl ]; then python3 -I scripts/fetch_heights.py data/heights.jsonl; fi

# --- 2. replay txs ---------------------------------------------------------------------------
python3 -I scripts/make_replay.py "${SLIM[@]}" "$F/replay.jsonl" 2> "$F/make_replay.log"; cat "$F/make_replay.log"
LAST_H=$(sed -n 's/.*last height \([0-9]*\).*/\1/p' "$F/make_replay.log")
if [ ! -s "$F/replay.jsonl" ] || ! [[ "$LAST_H" =~ ^[0-9]+$ ]] || [ "$LAST_H" -le 0 ]; then
  echo "fork input error: replay produced no transactions (last height '$LAST_H'); check data/tx-exports and data/heights.jsonl" >&2
  exit 1
fi
LAST_TS=$(tail -n1 "$F/replay.jsonl" | python3 -I -c 'import sys,json;print(json.loads(sys.stdin.read())["metadata"]["timestamp"])') || {
  echo "fork input error: could not read the last replay transaction timestamp" >&2
  exit 1
}
[ -n "$LAST_TS" ] || { echo "fork input error: empty last replay timestamp" >&2; exit 1; }

# --- 3. GovDAO T1 -> local keys (genesis-mode proposals appended after history) -----------------
REAL=$(bash scripts/rpcq.sh 'gno.land/r/gov/dao/memberstore/v0:members' | grep -o 'g1[a-z0-9]\{38\}' | sort -u | paste -sd,)
[ -n "$REAL" ] || { echo "fork failed: could not read current GovDAO members from rpc.gno.land" >&2; exit 1; }
# MsgRun is gated by the vm param run_submitters; keep mainnet's list and add our keys.
SUBMITTERS=$(python3 -I - <<'PY'
import json,base64,urllib.request
b=json.dumps({"jsonrpc":"2.0","id":1,"method":"abci_query","params":{"path":"params/vm:p:run_submitters","data":""}}).encode()
r=json.load(urllib.request.urlopen(urllib.request.Request("https://rpc.gno.land/",b,{"Content-Type":"application/json"}),timeout=30))
print(",".join(json.loads(base64.b64decode(r["result"]["response"]["ResponseBase"]["Data"]))))
PY
)
echo "mainnet run_submitters: $SUBMITTERS"
[ -n "$SUBMITTERS" ] || { echo "fork failed: could not read run_submitters from rpc.gno.land" >&2; exit 1; }
NEXT_ID=$(python3 -I -c 'import json;print(sum(1 for l in open("data/corpus/govdao.jsonl") if "create" in json.loads(l)["actions"]))')
python3 -I scripts/gen_member_swap.py --keys "$K1,$K2,$K3" --real "$REAL" \
  --proposer g1aeddlftlfk27ret5rf750d7w5dume3kcsm8r8m --next-id "$NEXT_ID" \
  --ts $((LAST_TS + 10)) --height "$LAST_H" --run-submitters "$SUBMITTERS" > "$F/swap.jsonl"

# --- 4. genesis ---------------------------------------------------------------------------------
printf '%s=1000000000000ugnot\n' "$K1" "$K2" "$K3" > "$F/extra_bal.txt"
scripts/standin_key.sh -home "$KEYHOME" >> "$F/extra_bal.txt"   # fund the ordinary -tx stand-in key (fsuser)
EB="$F/extra_bal.txt"
if [ ${#EXTRA_BAL[@]} -gt 0 ]; then
  cat "$F/extra_bal.txt" "${EXTRA_BAL[@]}" > "$F/extra_bal_merged.txt"
  EB="$F/extra_bal_merged.txt"
fi
# The genesis validator must be the local node's own key, or the freshly
# generated node cannot sign blocks.
python3 -I - "$ROOT/data/local/node/secrets/priv_validator_key.json" > "$F/validators.json.tmp" <<'PY'
import json, sys
with open(sys.argv[1]) as fh:
    key = json.load(fh)
json.dump([{
    "address": key["address"],
    "pub_key": key["pub_key"],
    "power": "1000000",
    "name": "foresight-local",
}], sys.stdout)
sys.stdout.write("\n")
PY
mv "$F/validators.json.tmp" "$F/validators.json"
GT=$(date -u -d "@$((LAST_TS + 3600))" +%Y-%m-%dT%H:%M:%SZ)
ADDRS=(-addrs .cache/work/addrs_all.txt)
[ "$KEEP_ALL" == 1 ] && ADDRS=(-keep-all-balances)
gentrim -genesis .cache/dl/genesis.json.gz "${ADDRS[@]}" \
  -txs "$F/replay.jsonl" -extra-txs "$F/swap.jsonl" "${TOPUP[@]}" -extra-balances "$EB" \
  -validators "$F/validators.json" -gas-replay-mode source -initial-height $((LAST_H + 1)) \
  -genesis-time "$GT" -out "$GENESIS"

# --- 5. replay: InitChain executes every tx ----------------------------------------------------
D="$ROOT/$F/node-build"; rm -rf "$D"; mkdir -p "$D"; BLOG="$F/build-$(basename "$BASE").log"
cp -r data/local/node/secrets data/local/node/config "$D/"
# The build node must be identifiable: the port may answer from a leftover
# process, and a height above LAST_H from another chain would end both wait
# loops at once and let this script replace the base with a dead dir. Give this
# build its own moniker and require it back from /status before trusting a
# height.
MONIKER="foresight-fork-$(basename "$BASE")-$$"
MONIKER="${MONIKER//[^a-zA-Z0-9-]/-}"
CFG="$D/config/config.toml"
if grep -qE '^moniker[[:space:]]*=' "$CFG"; then
  sed -i "s|^moniker[[:space:]]*=.*|moniker = \"$MONIKER\"|" "$CFG"
else
  printf 'moniker = "%s"\n' "$MONIKER" >> "$CFG"
fi
# The previewed base is restarted as a lone validator: keep fast_sync off and
# a short commit timeout, or the restarted node never starts consensus.
sed -i 's|^fast_sync[[:space:]]*=.*|fast_sync = false|' "$CFG"
sed -i 's|^timeout_commit[[:space:]]*=.*|timeout_commit = "1s"|' "$CFG"
status_field() { curl -s -m2 localhost:26657/status 2>/dev/null | jq -r "$1 // empty" 2>/dev/null; }
node_is_ours() { [ "$(status_field '.result.node_info.moniker')" = "$MONIKER" ]; }
node_height() { status_field '.result.sync_info.latest_block_height'; }

# Container-safe path: Modal/Docker have no systemd user session. When
# FORESIGHT_NO_SYSTEMD=1 (or systemd-run is absent) start fsnode as a plain
# child process and manage it by PID instead of a systemd unit.
USE_DIRECT="${FORESIGHT_NO_SYSTEMD:-0}"
if [ "$USE_DIRECT" != 1 ] && ! command -v systemd-run >/dev/null 2>&1; then USE_DIRECT=1; fi
NODE_PID=""
node_active() {
  if [ "$USE_DIRECT" = 1 ]; then
    [ -n "$NODE_PID" ] && kill -0 "$NODE_PID" 2>/dev/null && [ "$(ps -o stat= -p "$NODE_PID" 2>/dev/null | tr -d " ")" != "Z" ]
  else
    systemctl --user is-active --quiet "$UNIT"
  fi
}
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
    systemctl --user stop "$UNIT" 2>/dev/null || true
  fi
}
node_start() {
  if [ "$USE_DIRECT" = 1 ]; then
    (
      export GOMAXPROCS="$NPROC" GOGC="$GOGC_V" GOMEMLIMIT="$GOMEMLIMIT_V" GNOROOT="$ROOT/.cache/gno"
      exec "$ROOT/bin/fsnode" start -data-dir "$D" -genesis "$ROOT/$GENESIS" \
        -skip-genesis-sig-verification -skip-failing-genesis-txs -log-level info -log-format console
    ) >> "$ROOT/$BLOG" 2>&1 &
    NODE_PID=$!
  else
    systemctl --user stop "$UNIT" 2>/dev/null || true
    systemd-run --user --unit="$UNIT" --collect \
      --setenv=GOMAXPROCS="$NPROC" --setenv=GOGC="$GOGC_V" --setenv=GOMEMLIMIT="$GOMEMLIMIT_V" --setenv=GNOROOT="$ROOT/.cache/gno" \
      -p Nice=5 -p MemoryHigh="$MEM_HIGH" -p MemoryMax="$MEM_MAX" -p MemorySwapMax="$SWAP_MAX" \
      -p StandardOutput=append:"$ROOT/$BLOG" -p StandardError=append:"$ROOT/$BLOG" \
      "$ROOT/bin/fsnode" start -data-dir "$D" -genesis "$ROOT/$GENESIS" \
      -skip-genesis-sig-verification -skip-failing-genesis-txs -log-level info -log-format console
  fi
}
if [ "$USE_DIRECT" = 1 ]; then trap node_stop EXIT; fi
node_stop
node_start
echo "unit $UNIT: InitChain can take minutes for a big genesis (gomemlimit=$GOMEMLIMIT_V, MemoryHigh=$MEM_HIGH, MemoryMax=$MEM_MAX)"
t0=$(date +%s); i=0
until H=$(node_height) && [ -n "$H" ] && node_is_ours; do
  node_active || { echo "node died, see $BLOG"; exit 1; }
  elapsed=$(( $(date +%s) - t0 ))
  if [ "$elapsed" -gt "$INITCHAIN_WAIT" ]; then
    echo "no RPC after ${elapsed}s (rss $(rss)), see $BLOG"; node_stop; exit 1
  fi
  i=$((i + 1)); [ $((i % 3)) -eq 0 ] && echo "  ${elapsed}s: RPC not up yet, rss $(rss)"
  sleep 20
done
echo "replay done in $(( $(date +%s) - t0 ))s (rss $(rss))"
grep 'Genesis replay report' "$BLOG" | cut -c1-300
# Let it commit a couple of blocks, then stop cleanly and keep the data dir as the pristine base.
# With every balance kept the *first* commit writes millions of accounts and can take minutes on
# its own; an empty /status reply during it is a busy node, not a dead one.
t1=$(date +%s); i=0
until H=$(node_height) && [ -n "$H" ] && [ "$H" -gt "$LAST_H" ] 2>/dev/null && node_is_ours; do
  node_active || { echo "node died before committing, see $BLOG"; exit 1; }
  elapsed=$(( $(date +%s) - t1 ))
  if [ "$elapsed" -gt "$BLOCK_WAIT" ]; then
    echo "no committed block after ${elapsed}s (rss $(rss)), see $BLOG"; node_stop; exit 1
  fi
  i=$((i + 1)); [ $((i % 6)) -eq 0 ] && echo "  ${elapsed}s: waiting for the first commit, rss $(rss)"
  sleep 5
done
echo "first block $H committed in $(( $(date +%s) - t1 ))s (rss $(rss))"
node_stop
rm -rf "$BASE"; mkdir -p "$(dirname "$BASE")"; mv "$D" "$BASE"
du -sh "$BASE"
echo "base ready: $BASE (genesis $GENESIS)"
