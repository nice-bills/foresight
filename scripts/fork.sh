#!/usr/bin/env bash
# Build (or refresh) the local fork of gno.land mainnet.
#
#   scripts/fork.sh            build the SLIM base if missing (~3 min): governance-faithful, see below
#   scripts/fork.sh --full     replay ALL 351k txs (hours; exact balances + every realm)
#   scripts/fork.sh --refresh  re-fetch heights (new blocks), rebuild replay + genesis, replay again
# SLIM keeps deploys/enables/runs + calls into r/gov, r/sys, r/gnops and drops bank sends and other
# realms' calls (games, gnoswap, ...). GovDAO, memberstore, validators, valopers match mainnet exactly;
# balances and non-governance realms do not.
#
# Result: .cache/fork/base/  = pristine node data dir (state right after the last replayed block,
#                              GovDAO T1 swapped to the local test keys). preview.sh copies it
#                              (btrfs reflink, instant) for every preview.
# Needs: data/tx-exports (git clone of gnolang/tx-exports, mainnet.gno.land), .cache/dl/genesis.json.gz,
#        bin/{gnoland,gnokey,gentrim}, a gnokey home with the test keys (data/local/keys).
# Takes HOURS on a loaded 10 GB box (see docs/replay-findings.md); run it once.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
source "$ROOT/scripts/env.sh"
cd "$ROOT"
F=.cache/fork
UNIT=foresight-fork
mkdir -p "$F"; cp -f bin/gnoland bin/fsnode

REFRESH=0; FULL=0
for a in "$@"; do case "$a" in --refresh) REFRESH=1;; --full) FULL=1;; esac; done
SLIM=(--slim); TOPUP=(-topup "$F/replay.jsonl.topup"); GOGC_V=100
if [ "$FULL" == 1 ]; then SLIM=(); TOPUP=(); GOGC_V=50; fi
if [ -d "$F/base" ] && [ "$REFRESH" == 0 ]; then echo "base exists: $F/base (use --refresh to rebuild)"; exit 0; fi

# --- 0. test keys (addresses of fs1..fs3 in data/local/keys) -----------------------------------
KEYHOME="$ROOT/data/local/keys"
K1=$(gnokey list -home "$KEYHOME" | awk '/ fs1 /{print $6}')
K2=$(gnokey list -home "$KEYHOME" | awk '/ fs2 /{print $6}')
K3=$(gnokey list -home "$KEYHOME" | awk '/ fs3 /{print $6}')
echo "keys: $K1 $K2 $K3"

# --- 1. heights + results from the public indexer (resumable) ----------------------------------
if [ "$REFRESH" == 1 ] || [ ! -s data/heights.jsonl ]; then python3 -I scripts/fetch_heights.py data/heights.jsonl; fi

# --- 2. replay txs ---------------------------------------------------------------------------
python3 -I scripts/make_replay.py "${SLIM[@]}" "$F/replay.jsonl" 2> "$F/make_replay.log"; cat "$F/make_replay.log"
LAST_H=$(sed -n 's/.*last height \([0-9]*\).*/\1/p' "$F/make_replay.log")
LAST_TS=$(tail -n1 "$F/replay.jsonl" | python3 -I -c 'import sys,json;print(json.loads(sys.stdin.read())["metadata"]["timestamp"])')

# --- 3. GovDAO T1 -> local keys (genesis-mode proposals appended after history) -----------------
REAL=$(bash scripts/rpcq.sh 'gno.land/r/gov/dao/memberstore/v0:members' | grep -o 'g1[a-z0-9]\{38\}' | sort -u | paste -sd,)
# MsgRun is gated by the vm param run_submitters; keep mainnet's list and add our keys.
SUBMITTERS=$(python3 -I - <<'PY'
import json,base64,urllib.request
b=json.dumps({"jsonrpc":"2.0","id":1,"method":"abci_query","params":{"path":"params/vm:p:run_submitters","data":""}}).encode()
r=json.load(urllib.request.urlopen(urllib.request.Request("https://rpc.gno.land/",b,{"Content-Type":"application/json"}),timeout=30))
print(",".join(json.loads(base64.b64decode(r["result"]["response"]["ResponseBase"]["Data"]))))
PY
)
echo "mainnet run_submitters: $SUBMITTERS"
NEXT_ID=$(python3 -I -c 'import json;print(sum(1 for l in open("data/corpus/govdao.jsonl") if "create" in json.loads(l)["actions"]))')
python3 -I scripts/gen_member_swap.py --keys "$K1,$K2,$K3" --real "$REAL" \
  --proposer g1aeddlftlfk27ret5rf750d7w5dume3kcsm8r8m --next-id "$NEXT_ID" \
  --ts $((LAST_TS + 10)) --height "$LAST_H" --run-submitters "$SUBMITTERS" > "$F/swap.jsonl"

# --- 4. genesis ---------------------------------------------------------------------------------
printf '%s=1000000000000ugnot\n' "$K1" "$K2" "$K3" > "$F/extra_bal.txt"
[ -f "$F/validators.json" ] || cat > "$F/validators.json" <<'JSON'
[{"address":"g1x6gcfcrp4anz3hvjuemk5da0rqa99g0d8y3n83","pub_key":{"@type":"/tm.PubKeyEd25519","value":"Z2ONbQIUqFyTLgNLoY4KLi+UuVgaBD31YeJw/Rg53SE="},"power":"1000000","name":"foresight-local"}]
JSON
GT=$(date -u -d "@$((LAST_TS + 3600))" +%Y-%m-%dT%H:%M:%SZ)
gentrim -genesis .cache/dl/genesis.json.gz -addrs .cache/work/addrs_all.txt \
  -txs "$F/replay.jsonl" -extra-txs "$F/swap.jsonl" "${TOPUP[@]}" -extra-balances "$F/extra_bal.txt" \
  -validators "$F/validators.json" -gas-replay-mode source -initial-height $((LAST_H + 1)) \
  -genesis-time "$GT" -out "$F/genesis_full.json"

# --- 5. replay: InitChain executes every tx ----------------------------------------------------
D="$ROOT/$F/node-build"; rm -rf "$D"; mkdir -p "$D"
cp -r data/local/node/secrets data/local/node/config "$D/"
systemctl --user stop "$UNIT" 2>/dev/null || true
systemd-run --user --unit="$UNIT" --collect --setenv=GOMAXPROCS=3 --setenv=GOGC=$GOGC_V --setenv=GNOROOT="$GNOROOT" -p Nice=5 \
  -p StandardOutput=append:"$ROOT/$F/build.log" -p StandardError=append:"$ROOT/$F/build.log" \
  "$ROOT/bin/fsnode" start -data-dir "$D" -genesis "$ROOT/$F/genesis_full.json" \
  -skip-genesis-sig-verification -skip-failing-genesis-txs -log-level info -log-format console
t0=$(date +%s)
until curl -s -m2 localhost:26657/status >/dev/null; do
  systemctl --user is-active --quiet "$UNIT" || { echo "node died, see $F/build.log"; exit 1; }
  sleep 20
done
echo "replay done in $(( $(date +%s) - t0 ))s"
grep 'Genesis replay report' "$F/build.log" | cut -c1-300
# let it commit a couple of blocks, then stop cleanly and keep the data dir as the pristine base
until [ "$(curl -s localhost:26657/status | jq -r '.result.sync_info.latest_block_height')" -gt "$LAST_H" ]; do sleep 2; done
systemctl --user stop "$UNIT"
rm -rf "$F/base"; mv "$D" "$F/base"
du -sh "$F/base"
echo "base ready: $F/base"
