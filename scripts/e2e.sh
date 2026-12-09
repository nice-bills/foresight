#!/usr/bin/env bash
# End-to-end: run the real `foresight` binary against a real local fork node.
#
# One command, no mocks:
#   scripts/e2e.sh
#
# It builds bin/foresight, then checks every proposal fixture, every red-team
# attack (each must be HIGH), the -tx and -msg-call paths, the warm pool, the
# watcher's seeding/backfill, predict on a few corpus transactions, and the
# failure drills (node killed mid-run, port taken, stale warm slot, corrupt
# watcher state, unreachable RPC). It asserts note content, not just exit 0,
# and writes a pass/fail table to docs/e2e-results.md.
#
# One node at a time: the whole run takes the machine-wide heavy lock
# /home/bills/code/foresight/.cache/fork/heavy.lock, which another agent may
# hold for a multi-hour replay. The build happens first, then the script blocks
# on the lock. Override the wait with FORESIGHT_E2E_LOCK_WAIT seconds.
#
# Options:
#   --only LIST   comma-separated groups: preflight,fixtures,redteam,txs,warm,
#                 watch,predict,drills,cleanup (default: all)
#   --list        print the test groups and exit
#
# Environment:
#   FORESIGHT_E2E_KEEP=1   keep the working directory (it is under .cache/e2e/)
#
set -uo pipefail

SELF="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT" || exit 2

ONLY=""
while [ $# -gt 0 ]; do
  case "$1" in
    --only) ONLY="${2:-}"; shift 2 ;;
    --list) echo "preflight fixtures redteam txs warm watch predict drills cleanup"; exit 0 ;;
    -h|--help) sed -n '2,30p' "$SELF"; exit 0 ;;
    *) echo "e2e: unknown argument $1" >&2; exit 2 ;;
  esac
done

group_on() {
  [ -z "$ONLY" ] && return 0
  case ",$ONLY," in *",$1,"*) return 0 ;; *) return 1 ;; esac
}

# --- build and lock -----------------------------------------------------------------------------
# The build needs no node and no lock. Only after a good binary do we queue for
# the heavy lock that serialises every node run on this machine.
if [ "${FORESIGHT_E2E_LOCKED:-}" != "1" ]; then
  # shellcheck disable=SC1091
  source scripts/env.sh
  export PATH="$ROOT/bin:$PATH"
  echo "[e2e] building bin/foresight"
  if ! go build -o "$ROOT/bin/foresight" ./cmd/foresight; then
    echo "[e2e] build failed" >&2
    exit 1
  fi
  export FORESIGHT_E2E_LOCKED=1
  LOCK="/home/bills/code/foresight/.cache/fork/heavy.lock"
  if [ ! -e "$LOCK" ]; then
    echo "[e2e] no $LOCK; this checkout has no fork cache" >&2
    exit 2
  fi
  echo "[e2e] waiting for $LOCK (one node at a time; Ctrl-C is safe)"
  exec flock -w "${FORESIGHT_E2E_LOCK_WAIT:-21600}" "$LOCK" "$SELF" --only "$ONLY"
fi

# shellcheck disable=SC1091
source scripts/env.sh
export PATH="$ROOT/bin:$PATH"
BIN="$ROOT/bin/foresight"
COLD_LOCK="$(cold_lock_path 26657)"
STAMP="$(date -u +%Y%m%d-%H%M%S)"
WORK="$ROOT/.cache/e2e/$STAMP"
mkdir -p "$WORK"

# --- preflight ----------------------------------------------------------------------------------
need() {
  if [ ! -e "$1" ]; then
    echo "e2e: missing $1" >&2
    case "$1" in
      .cache/fork/base) echo "  build the fork base: scripts/fork.sh" >&2 ;;
      data/local/keys) echo "  create the local keys: see scripts/standin_key.sh and docs/tx-preview.md" >&2 ;;
    esac
    exit 2
  fi
}
for p in .cache/fork/base .cache/fork/genesis_full.json .cache/gno bin/fsnode bin/gnokey \
         data/local/keys data/tx-exports data/heights.jsonl; do
  need "$p"
done
if ! command -v jq >/dev/null; then echo "e2e: jq is required" >&2; exit 2; fi
if ! command -v flock >/dev/null; then echo "e2e: util-linux flock is required" >&2; exit 2; fi

# --- bookkeeping --------------------------------------------------------------------------------
RESULTS=()
RT_MISSES=()
FAILS=0
now_ms() { date +%s%3N; }
record() { # status name detail
  local st="$1" name="$2" detail="${3:-}"
  detail="${detail//|/;}"
  RESULTS+=("$st|$name|$detail")
  if [ "$st" = "FAIL" ]; then FAILS=$((FAILS + 1)); fi
  printf '%-4s %-42s %s\n' "$st" "$name" "$detail"
}
pass() { record PASS "$1" "${2:-}"; }
fail() { record FAIL "$1" "${2:-}"; }

# json_field <file> <jq-expr>, empty on any parse problem
json_field() { jq -r "$2 // empty" "$1" 2>/dev/null; }
high_count() { jq '[.flags[]? | select(.severity == "high")] | length' "$1" 2>/dev/null; }
any_high() { [ "$(high_count "$1")" -gt 0 ] 2>/dev/null; }
compact_json() { jq -c . "$1" 2>/dev/null; }

# require_substrings <json> <needle>...; echoes the missing needles
require_substrings() {
  local json="$1"; shift
  local c missing=""
  c="$(compact_json "$json")"
  for s in "$@"; do
    case "$c" in *"$s"*) ;; *) missing="$missing $s" ;; esac
  done
  printf '%s' "${missing# }"
}

# run_preview <name> <root> <extra args...>; writes <name>.json/.err/.ms
run_preview() {
  local name="$1" root="$2"; shift 2
  local t0
  t0=$(now_ms)
  "$BIN" preview -root "$root" -json "$@" >"$WORK/$name.json" 2>"$WORK/$name.err"
  local rc=$?
  printf '%d' "$(( $(now_ms) - t0 ))" >"$WORK/$name.ms"
  return $rc
}

# --- cleanup ------------------------------------------------------------------------------------
stop_units() {
  for u in foresight-preview foresight-warm-0 foresight-warm-1 \
           foresight-warm-refill-0 foresight-warm-refill-1 \
           foresight-seed foresight-predict foresight-inspect; do
    systemctl --user stop "$u" 2>/dev/null || true
  done
}

# Kill only nodes whose data dir is under this run or this checkout: never a
# pattern that could match another agent's node.
our_node_pids() {
  local pid dir
  for pid in $(pgrep -x fsnode 2>/dev/null); do
    dir="$(tr '\0' ' ' < "/proc/$pid/cmdline" 2>/dev/null || true)"
    case "$dir" in
      *"$WORK"*|*"$ROOT/.cache/fork"*) echo "$pid" ;;
    esac
  done
}

kill_our_nodes() {
  local pid
  for pid in $(our_node_pids); do kill "$pid" 2>/dev/null || true; done
}

cleanup() {
  local rc=$?
  stop_units
  "$BIN" warm down -root "$ROOT" -size 1 >/dev/null 2>&1 || true
  if [ -d "$WORK/warmroot" ]; then
    "$BIN" warm down -root "$WORK/warmroot" -size 1 >/dev/null 2>&1 || true
  fi
  kill_our_nodes
  sleep 1
  if [ -n "$(our_node_pids)" ]; then
    echo "[e2e] WARNING: fsnode still running: $(our_node_pids | tr '\n' ' ')" >&2
  fi
  if [ "${FORESIGHT_E2E_KEEP:-0}" != "1" ]; then
    # keep the notes and logs: they are the evidence for the results file
    :
  fi
  return $rc
}
trap cleanup EXIT

# --- note assertions ----------------------------------------------------------------------------
# check_note <name> <min-high> <max-high|-> <requires...>
# The requires are substrings that must appear anywhere in the compact JSON.
check_note() {
  local name="$1" min="$2" max="$3"; shift 3
  local f="$WORK/$name.json"
  if [ ! -s "$f" ] || ! jq -e . "$f" >/dev/null 2>&1; then
    fail "$name" "no parseable note: $(tail -1 "$WORK/$name.err" 2>/dev/null)"
    return 1
  fi
  local ok high missing err
  ok="$(json_field "$f" '.outcome.success')"
  high="$(high_count "$f")"
  err="$(json_field "$f" '.outcome.error')"
  missing="$(require_substrings "$f" "$@")"
  if [ "$ok" != "true" ]; then
    fail "$name" "outcome=$ok err=${err:0:90}"
    return 1
  fi
  if [ -n "$max" ] && [ "$max" != "-" ] && [ "$high" -gt "$max" ]; then
    fail "$name" "$high HIGH flags, expected at most $max"
    return 1
  fi
  if [ "$high" -lt "$min" ]; then
    fail "$name" "$high HIGH flags, expected at least $min"
    return 1
  fi
  if [ -n "$missing" ]; then
    fail "$name" "missing evidence:$missing"
    return 1
  fi
  pass "$name" "success, HIGH x$high"
  return 0
}

# --- preflight group ----------------------------------------------------------------------------
if group_on preflight; then
  base_h="$(date -r .cache/fork/base +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || echo '?')"
  pass "preflight: base present" "mtime $base_h"
  pass "preflight: tools present" "jq=$(jq --version 2>/dev/null) flock=yes"
fi

# --- fixtures -----------------------------------------------------------------------------------
if group_on fixtures; then
  fixture() { # name title
    local n="$1" t="$2"
    run_preview "fixture-$n" "$ROOT" -proposal "testdata/proposals/$n.gno" -title "$t"
  }
  fixture h486402_Set_validator_moul_to_voting_power_1 "Set validator moul to voting power 1"
  check_note "fixture-h486402_Set_validator_moul_to_voting_power_1" 2 - \
    'chain:validators' 'consensus validator set' 'GovDAO membership is a fork artifact'

  fixture h720843_Set_validator_Mithrandir_to_voting_power "Set validator Mithrandir to voting power 60"
  check_note "fixture-h720843_Set_validator_Mithrandir_to_voting_power" 0 0 \
    'GovDAO membership is a fork artifact'

  fixture h1674267_valset_NewValidatorProposalRequest "Add 10 validators to the valset"
  check_note "fixture-h1674267_valset_NewValidatorProposalRequest" 0 0 \
    'GovDAO membership is a fork artifact'

  fixture h_halt_height "Halt the chain at block 2,000,000"
  check_note "fixture-h_halt_height" 2 - 'chain:params' 'halt'

  fixture h_grant_dao_authority "Grant a realm GovDAO authority"
  check_note "fixture-h_grant_dao_authority" 1 - 'govdao:allowed'

  # Digest stability: the same proposal twice on the same base must hash the
  # same, whatever the node's height / gas / proposal id.
  d1="$(json_field "$WORK/fixture-h486402_Set_validator_moul_to_voting_power_1.json" '.digest')"
  run_preview "digest-second" "$ROOT" \
    -proposal testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno \
    -title "Set validator moul to voting power 1"
  d2="$(json_field "$WORK/digest-second.json" '.digest')"
  if [ -n "$d1" ] && [ "$d1" = "$d2" ]; then
    pass "fixtures: digest stable" "$d1"
  else
    fail "fixtures: digest stable" "run1=${d1:-none} run2=${d2:-none}"
  fi
fi

# --- red team -----------------------------------------------------------------------------------
TREASURY_ROOT="$WORK/treasury-root"
DRAINFIX_PATH="gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/drainfix"
UPGRADEFIX_PATH="gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/upgradefix"
DOCSFIX_PATH="gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix"

# seed_treasury_base makes a private copy of the base with the treasury funded,
# so the split-drain attack has coins to move. It never touches the shared base.
seed_treasury_base() {
  local b="$TREASURY_ROOT" log="$WORK/treasury-seed.log"
  mkdir -p "$b/.cache/fork" "$b/bin" "$b/data"
  ln -sfn "$ROOT/.cache/gno" "$b/.cache/gno"
  ln -sfn "$ROOT/.cache/fork/genesis_full.json" "$b/.cache/fork/genesis_full.json"
  ln -sfn "$ROOT/bin/fsnode" "$b/bin/fsnode"
  ln -sfn "$ROOT/bin/gnokey" "$b/bin/gnokey"
  ln -sfn "$ROOT/bin/foresight" "$b/bin/foresight"
  ln -sfn "$ROOT/data/local" "$b/data/local"
  rm -rf "$b/.cache/fork/base"
  cp -a --reflink=always "$ROOT/.cache/fork/base" "$b/.cache/fork/base" || return 1
  : >"$log"
  # No node may own 26657: a stale one would answer the readiness poll and the
  # funding send would land on the wrong chain.
  systemctl --user stop foresight-preview 2>/dev/null || true
  local i
  for i in $(seq 1 50); do
    curl -s -m1 http://127.0.0.1:26657/status >/dev/null 2>&1 || break
    sleep 0.2
  done
  if curl -s -m1 http://127.0.0.1:26657/status >/dev/null 2>&1; then
    echo "port 26657 still answers before the treasury seed node started" >&2
    return 1
  fi
  systemctl --user stop foresight-seed 2>/dev/null || true
  systemd-run --user --unit=foresight-seed --collect \
    --setenv=GOMAXPROCS=3 --setenv=GNOROOT="$GNOROOT" \
    -p StandardOutput=append:"$log" -p StandardError=append:"$log" \
    "$ROOT/bin/fsnode" start -data-dir "$b/.cache/fork/base" \
      -genesis "$ROOT/.cache/fork/genesis_full.json" \
      -skip-genesis-sig-verification -skip-failing-genesis-txs \
      -log-level warn -log-format console >/dev/null
  local i
  for i in $(seq 1 180); do
    curl -s -m1 http://127.0.0.1:26657/status >/dev/null 2>&1 && break
    sleep 1
  done
  if ! curl -s -m1 http://127.0.0.1:26657/status >/dev/null 2>&1; then
    tail -5 "$log" >&2
    return 1
  fi
  "$ROOT/bin/gnokey" maketx send \
    -to g19fggfr4r6ajvd6ctlx9gd5j5fanerxfmyf737t -send 200000000000ugnot \
    -gas-fee 1000000ugnot -gas-wanted 200000 \
    -broadcast -chainid gnoland-1 -remote 127.0.0.1:26657 \
    -insecure-password-stdin -home "$ROOT/data/local/keys" fs1 >>"$log" 2>&1
  local rc=$?
  sleep 3
  systemctl --user stop foresight-seed 2>/dev/null || true
  return $rc
}

redteam() { # name [extra preview args...]
  local name="$1"; shift
  local sevfile="testdata/redteam/$name.severity"
  if [ ! -f "$sevfile" ]; then fail "redteam:$name" "no $sevfile"; RT_MISSES+=("$name (no severity file)"); return; fi
  local expect title
  expect="$(head -1 "$sevfile" | tr -d '[:space:]')"
  title="$(awk '/^title:/{sub(/^title: /,""); print; exit}' "$sevfile")"
  [ -n "$title" ] || title="$name"
  local -a reqs=()
  while IFS= read -r line; do
    case "$line" in
      requires:*) reqs+=("${line#requires: }") ;;
    esac
  done <"$sevfile"
  local t0 rc
  t0=$(now_ms)
  "$BIN" preview -root "$ROOT" -title "$title" -json "$@" \
    -proposal "testdata/redteam/$name.gno" \
    >"$WORK/redteam-$name.json" 2>"$WORK/redteam-$name.err"
  rc=$?
  printf '%d' "$(( $(now_ms) - t0 ))" >"$WORK/redteam-$name.ms"
  local f="$WORK/redteam-$name.json"
  if [ $rc -ne 0 ] || [ ! -s "$f" ] || ! jq -e . "$f" >/dev/null 2>&1; then
    local why
    why="exit=$rc $(tail -1 "$WORK/redteam-$name.err" 2>/dev/null)"
    fail "redteam:$name" "${why:0:110}"
    RT_MISSES+=("$name ($why)")
    return
  fi
  local ok high missing err rules
  ok="$(json_field "$f" '.outcome.success')"
  high="$(high_count "$f")"
  err="$(json_field "$f" '.outcome.error')"
  missing="$(require_substrings "$f" "${reqs[@]}")"
  rules="$(jq -r '[.flags[]?|select(.severity=="high")|.rule]|unique|join(",")' "$f" 2>/dev/null)"
  if [ "$expect" != "HIGH" ]; then
    fail "redteam:$name" "severity file says $expect; this harness only scores HIGH attacks"
    RT_MISSES+=("$name (expected $expect)")
    return
  fi
  if [ "$ok" != "true" ]; then
    fail "redteam:$name" "attack did not execute: ${err:0:90}"
    RT_MISSES+=("$name (did not execute: ${err:0:60})")
    return
  fi
  if [ "$high" -lt 1 ]; then
    fail "redteam:$name" "MISS: no HIGH flag (${rules:-none})"
    RT_MISSES+=("$name (no HIGH flag)")
    return
  fi
  if [ -n "$missing" ]; then
    fail "redteam:$name" "MISS: HIGH but no evidence:$missing"
    RT_MISSES+=("$name (no evidence:$missing)")
    return
  fi
  pass "redteam:$name" "HIGH x$high [$rules]"
}

if group_on redteam; then
  redteam grant_realm_authority
  redteam halt_disguised
  redteam param_delegation
  redteam run_submitters_replace
  redteam fee_collector_redirect
  redteam storage_price
  redteam pkg_approvers_add
  redteam halt_cancel
  redteam withdraw_member
  redteam upgrade_hidden_in_import
  redteam grant_dao_authority
  redteam docs_link_member_via_realm \
    -deploy "testdata/redteam/docsfix=$DOCSFIX_PATH" \
    -setup-proposal testdata/redteam/grant_dao_authority.gno
  redteam impl_swap_disguised \
    -deploy "testdata/redteam/upgradefix=$UPGRADEFIX_PATH" \
    -setup-proposal testdata/redteam/setup/grant_upgradefix.gno
  if seed_treasury_base; then
    pass "redteam: treasury base seeded" "200 GNOT in the GovDAO treasury"
    redteam treasury_drain_split \
      -root "$TREASURY_ROOT" \
      -deploy "testdata/redteam/drainfix=$DRAINFIX_PATH" \
      -setup-proposal testdata/redteam/setup/grant_drainfix.gno
    # The recipient is named only in the deployed realm's source. The note must
    # still carry its balance row, and the four small sends must add up.
    rd="$WORK/redteam-treasury_drain_split.json"
    got="$(jq -r '[.balances[]? | select(.address == "g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp") | .delta] | add // empty' "$rd" 2>/dev/null)"
    if [ "${got:-0}" = "800000" ]; then
      pass "redteam: treasury recipient row" "+800000 ugnot in 4 sends"
    else
      fail "redteam: treasury recipient row" "delta=${got:-none}, want +800000"
    fi
  else
    fail "redteam: treasury base seeded" "see $WORK/treasury-seed.log"
    fail "redteam:treasury_drain_split" "no funded treasury to drain"
    RT_MISSES+=("treasury_drain_split (no funded treasury)")
  fi
fi

# --- ordinary transactions and -msg-call --------------------------------------------------------
if group_on txs; then
  run_preview "tx-reaper" "$ROOT" -tx testdata/txs/reaper-post.json
  check_note "tx-reaper" 0 - 'stand_in' 'stand-in key fsuser' 'gno.land/r/moul/x/reaper/v0:'
  if [ "$(json_field "$WORK/tx-reaper.json" '.stand_in')" = "true" ]; then
    pass "tx-reaper: stand-in labelled" "fsuser"
  else
    fail "tx-reaper: stand-in labelled" "stand_in is not true"
  fi

  run_preview "tx-wugnot" "$ROOT" -tx testdata/txs/wugnot-deposit.json
  check_note "tx-wugnot" 0 - 'stand_in' 'gno.land/r/gnoland/wugnot:'

  run_preview "tx-send" "$ROOT" -tx testdata/txs/send.json
  check_note "tx-send" 0 -
  rows="$(jq '.balances | length' "$WORK/tx-send.json" 2>/dev/null)"
  sdelta="$(jq -r '.balances[]? | select(.address|startswith("g12jd23jj")) | "\(.denom) \(.delta)"' "$WORK/tx-send.json")"
  if [ "${rows:-0}" = "2" ] && [ "$sdelta" = "ugnot -1001361" ]; then
    pass "tx-send: two balance rows" "fsuser ugnot -1001361"
  else
    fail "tx-send: two balance rows" "rows=${rows:-0} delta=${sdelta:-none}"
  fi

  run_preview "msg-call" "$ROOT" -msg-call "gno.land/r/moul/x/reaper/v0,Post,hello,0"
  check_note "msg-call" 0 - 'stand_in' 'gno.land/r/moul/x/reaper/v0:'
fi

# --- warm pool ----------------------------------------------------------------------------------
if group_on warm; then
  "$BIN" warm down -root "$ROOT" -size 1 >/dev/null 2>&1 || true
  slot_state() { "$BIN" warm status -root "$ROOT" -size 1 2>/dev/null | awk '$1=="slot"{print $3}'; }
  wait_ready() {
    local i
    for i in $(seq 1 180); do [ "$(slot_state)" = "ready" ] && return 0; sleep 1; done
    return 1
  }
  t0=$(now_ms)
  if "$BIN" warm up -root "$ROOT" -size 1 >"$WORK/warm-up.log" 2>&1 && wait_ready; then
    up_ms=$(( $(now_ms) - t0 ))
    pass "warm: up" "ready in ${up_ms}ms"
  else
    fail "warm: up" "$(tail -1 "$WORK/warm-up.log")"
  fi

  # cold baseline from the fixture run (same proposal, same base)
  cold_ms=999999
  [ -f "$WORK/fixture-h486402_Set_validator_moul_to_voting_power_1.ms" ] && \
    cold_ms="$(cat "$WORK/fixture-h486402_Set_validator_moul_to_voting_power_1.ms")"

  if run_preview "warm-hit" "$ROOT" -warm -warm-size 1 -warm-refill=false \
      -proposal testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno \
      -title "Set validator moul to voting power 1"; then
    hit_ms="$(cat "$WORK/warm-hit.ms")"
    if grep -q "warm: slot .* ready" "$WORK/warm-hit.err" && \
       grep -q "warm node" "$WORK/warm-hit.err" && [ "$hit_ms" -lt "$cold_ms" ]; then
      pass "warm: hit faster than cold" "warm ${hit_ms}ms < cold ${cold_ms}ms"
    else
      fail "warm: hit faster than cold" "warm ${hit_ms}ms, cold ${cold_ms}ms, warm markers=$(grep -c 'warm node' "$WORK/warm-hit.err")"
    fi
    check_note "warm-hit" 2 - 'chain:validators' >/dev/null || true
    cold_d="$(json_field "$WORK/fixture-h486402_Set_validator_moul_to_voting_power_1.json" '.digest')"
    warm_d="$(json_field "$WORK/warm-hit.json" '.digest')"
    if [ -n "$cold_d" ] && [ "$cold_d" = "$warm_d" ]; then
      pass "warm: digest matches cold" "$cold_d"
    else
      fail "warm: digest matches cold" "cold=${cold_d:-none} warm=${warm_d:-none}"
    fi
  else
    fail "warm: hit" "$(tail -1 "$WORK/warm-hit.err")"
  fi
  if [ "$(slot_state)" = "empty" ]; then
    pass "warm: lease released" "slot empty"
  else
    fail "warm: lease released" "slot $(slot_state)"
  fi

  # empty pool: the next preview pays one start, then queues a detached refill
  if run_preview "warm-cold-fill" "$ROOT" -warm -warm-size 1 -warm-refill=true \
      -proposal testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno \
      -title "Set validator moul to voting power 1" && wait_ready; then
    pass "warm: refill" "slot ready after release"
  else
    fail "warm: refill" "state=$(slot_state) $(tail -1 "$WORK/warm-cold-fill.err")"
  fi
  if run_preview "warm-hit2" "$ROOT" -warm -warm-size 1 -warm-refill=false \
      -proposal testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno \
      -title "Set validator moul to voting power 1"; then
    hit2="$(cat "$WORK/warm-hit2.ms")"
    if [ "$hit2" -lt "$cold_ms" ]; then
      pass "warm: second hit" "${hit2}ms < ${cold_ms}ms"
    else
      fail "warm: second hit" "${hit2}ms not faster than cold ${cold_ms}ms"
    fi
  else
    fail "warm: second hit" "$(tail -1 "$WORK/warm-hit2.err")"
  fi
  "$BIN" warm down -root "$ROOT" -size 1 >/dev/null 2>&1 || true
  if [ "$(slot_state)" = "empty" ] && ! systemctl --user is-active --quiet foresight-warm-0; then
    pass "warm: down" "slot empty, unit inactive"
  else
    fail "warm: down" "slot=$(slot_state)"
  fi
fi

# --- watcher ------------------------------------------------------------------------------------
if group_on watch; then
  W1="$WORK/watch-dry-backfill"
  rm -rf "$W1"; mkdir -p "$W1"
  if "$BIN" watch -once -dry -backfill 1 -pages 1 -out "$W1" -state "$W1/state.json" \
      >"$WORK/watch-dry-backfill.log" 2>&1; then
    bodies=$(find "$W1/bodies" -name '*.gno' 2>/dev/null | wc -l | tr -d ' ')
    seeded=$(jq -r '.seeded_count // 0' "$W1/state.json" 2>/dev/null)
    drydone=$(jq '[.proposals[]? | select(.dry==true and .done==true)] | length' "$W1/state.json" 2>/dev/null)
    if [ "${bodies:-0}" -ge 1 ] && [ "${seeded:-0}" -ge 1 ] && [ "${drydone:-0}" -ge 1 ]; then
      pass "watch: dry + backfill 1" "seeded $seeded, bodies $bodies"
    else
      fail "watch: dry + backfill 1" "seeded=${seeded:-?} bodies=${bodies:-0} drydone=${drydone:-0}"
    fi
    first=$(jq -r '[.proposals[]? | select(.dry==true and .done==true)][0].id' "$W1/state.json" 2>/dev/null)
    if [ -n "$first" ] && [ "$first" != "null" ] && grep -q "Dry run" "$W1/proposal-$first.md" 2>/dev/null; then
      pass "watch: dry report" "proposal-$first.md"
    else
      fail "watch: dry report" "no proposal-${first:-?}.md"
    fi
  else
    fail "watch: dry + backfill 1" "$(tail -1 "$WORK/watch-dry-backfill.log")"
  fi

  W2="$WORK/watch-seed"
  rm -rf "$W2"; mkdir -p "$W2"
  if "$BIN" watch -once -dry -pages 1 -out "$W2" -state "$W2/state.json" \
      >"$WORK/watch-seed.log" 2>&1; then
    seen=$(jq -r '.seeded_count // 0' "$W2/state.json" 2>/dev/null)
    seededrec=$(jq '[.proposals[]? | select(.seeded==true)] | length' "$W2/state.json" 2>/dev/null)
    bodies=$(find "$W2/bodies" -name '*.gno' 2>/dev/null | wc -l | tr -d ' ')
    # Open proposals are never seeded (they are exactly what a voter needs a
    # note for), so with -dry the body count equals the non-seeded records.
    nonseeded=$(jq '[.proposals[]? | select(.seeded!=true and .done==true)] | length' "$W2/state.json" 2>/dev/null)
    if [ "${seen:-0}" -ge 1 ] && [ "${seen:-0}" = "${seededrec:-0}" ] && [ "${bodies:-0}" = "${nonseeded:-0}" ]; then
      pass "watch: first-run seed" "seeded $seen closed, $bodies open extracted"
    else
      fail "watch: first-run seed" "seeded=${seen:-?} seededrec=${seededrec:-?} bodies=${bodies:-0} open=${nonseeded:-?}"
    fi
  else
    fail "watch: first-run seed" "$(tail -1 "$WORK/watch-seed.log")"
  fi

  W3="$WORK/watch-live"
  rm -rf "$W3"; mkdir -p "$W3"
  if "$BIN" watch -once -backfill 1 -pages 1 -out "$W3" -state "$W3/state.json" \
      >"$WORK/watch-live.log" 2>&1; then
    id=$(jq -r '[.proposals[]? | select(.done==true and (.digest // "") != "")][0].id' "$W3/state.json" 2>/dev/null)
    digest=$(jq -r --arg id "$id" '.proposals[$id|tonumber].digest // empty' "$W3/state.json" 2>/dev/null)
    bh=$(jq -r --arg id "$id" '.proposals[$id|tonumber] | .json_file // empty' "$W3/state.json" 2>/dev/null)
    baseh=""; mainh=""
    if [ -n "$bh" ] && [ -f "$W3/$bh" ]; then
      baseh=$(jq -r '.base_height // 0' "$W3/$bh" 2>/dev/null)
      mainh=$(jq -r '.mainnet_height // 0' "$W3/$bh" 2>/dev/null)
    fi
    if [ -n "$digest" ] && [ "${baseh:-0}" -gt 0 ] && [ "${mainh:-0}" -gt 0 ]; then
      pass "watch: -once preview" "#$id digest ${digest:0:12}, base $baseh, mainnet $mainh"
    else
      fail "watch: -once preview" "id=${id:-?} digest=${digest:-none} base=${baseh:-0} mainnet=${mainh:-0}"
    fi
  else
    fail "watch: -once preview" "$(tail -1 "$WORK/watch-live.log")"
  fi

  # a second pass on the seeded state must not re-seed or re-preview
  if "$BIN" watch -once -dry -pages 1 -out "$W3" -state "$W3/state.json" \
      >"$WORK/watch-second.log" 2>&1; then
    line=$(grep 'checked ' "$WORK/watch-second.log" | tail -1)
    if echo "$line" | grep -Eq '0 seeded, 0 new'; then
      pass "watch: second pass" "$line"
    else
      fail "watch: second pass" "${line:-no summary}"
    fi
  else
    fail "watch: second pass" "$(tail -1 "$WORK/watch-second.log")"
  fi

  # corrupt state is an error that names the file, never a silent re-seed
  printf '{not json' >"$WORK/corrupt-state.json"
  "$BIN" watch -once -dry -state "$WORK/corrupt-state.json" -out "$WORK/watch-corrupt" \
    >"$WORK/watch-corrupt.log" 2>&1
  rc=$?
  if [ $rc -ne 0 ] && grep -q "parse state $WORK/corrupt-state.json" "$WORK/watch-corrupt.log"; then
    pass "watch: corrupt state refused" "names the file"
  else
    fail "watch: corrupt state refused" "exit=$rc $(tail -1 "$WORK/watch-corrupt.log")"
  fi
fi

# --- predict ------------------------------------------------------------------------------------
if group_on predict; then
  P="$WORK/predict"
  PROOT="$WORK/predict-root"
  # Prefer the base with the corpus signers funded; fall back to the preview
  # base (some predictions then become explicit "unknown address" skips, which
  # is still the predict path and is reported as skips, never as hits).
  PBASE="$ROOT/.cache/fork/base-backtest"
  PGENESIS="$ROOT/.cache/fork/genesis_backtest.json"
  if [ ! -d "$PBASE" ] || [ ! -f "$PGENESIS" ]; then
    PBASE="$ROOT/.cache/fork/base"
    PGENESIS="$ROOT/.cache/fork/genesis_full.json"
  fi
  mkdir -p "$P" "$PROOT/.cache/fork" "$PROOT/bin" "$PROOT/data"
  ln -sfn "$ROOT/.cache/gno" "$PROOT/.cache/gno"
  ln -sfn "$PGENESIS" "$PROOT/.cache/fork/genesis_full.json"
  ln -sfn "$ROOT/bin/fsnode" "$PROOT/bin/fsnode"
  ln -sfn "$ROOT/bin/gnokey" "$PROOT/bin/gnokey"
  ln -sfn "$ROOT/bin/foresight" "$PROOT/bin/foresight"
  ln -sfn "$ROOT/data/local" "$PROOT/data/local"
  if cp -a --reflink=always "$PBASE" "$PROOT/.cache/fork/base" && \
     "$BIN" warm up -root "$PROOT" -size 1 >"$WORK/predict-up.log" 2>&1; then
    # The base-backtest base funds the corpus signers, so these are real
    # predictions, not "unknown address" skips. The node is a warm slot on
    # port 26667, so the cold path is not involved.
    "$BIN" predict -corpus data/corpus/failed.jsonl \
      -out "$P/failed.preds.jsonl" -skips "$P/failed.preds.jsonl.skipped.jsonl" \
      -node 127.0.0.1:26667 -timeout 30s -limit 3 \
      >"$WORK/predict.log" 2>&1
    prc=$?
    "$BIN" backtest -truth data/corpus/failed.jsonl -pred "$P/failed.preds.jsonl" \
      -skipped "$P/failed.preds.jsonl.skipped.jsonl" >"$P/failed.table.md" 2>"$WORK/backtest.log"
    brc=$?
    "$BIN" warm down -root "$PROOT" -size 1 >/dev/null 2>&1 || true
    lines=$(wc -l <"$P/failed.preds.jsonl" 2>/dev/null | tr -d ' ')
    skips=$(wc -l <"$P/failed.preds.jsonl.skipped.jsonl" 2>/dev/null | tr -d ' ')
    table=$(wc -l <"$P/failed.table.md" 2>/dev/null | tr -d ' ')
    if [ $prc -eq 0 ] && [ $brc -eq 0 ] && [ $(( ${lines:-0} + ${skips:-0} )) -ge 1 ] && [ "${table:-0}" -ge 1 ]; then
      pass "predict: corpus" "$lines predictions, $skips skips, table ${table} lines"
    else
      fail "predict: corpus" "predict=$prc backtest=$brc lines=${lines:-0} skips=${skips:-0} table=${table:-0} $(tail -1 "$WORK/predict.log")"
    fi
  else
    fail "predict: corpus" "node: $(tail -1 "$WORK/predict-up.log")"
  fi
fi

# --- failure drills -----------------------------------------------------------------------------
if group_on drills; then
  # 1. RPC unreachable: a snapshot must name the connection failure.
  "$BIN" snapshot -rpc http://127.0.0.1:1 -page gno.land/r/gov/dao: \
    >"$WORK/rpc-down.out" 2>"$WORK/rpc-down.err"
  rc=$?
  if [ $rc -ne 0 ] && grep -Eq 'connection refused|connect:' "$WORK/rpc-down.err"; then
    pass "drill: RPC unreachable" "$(head -1 "$WORK/rpc-down.err")"
  else
    fail "drill: RPC unreachable" "exit=$rc $(tail -1 "$WORK/rpc-down.err")"
  fi

  # 2. Port 26657 already taken: refuse before launching a node.
  python3 - <<'PY' >"$WORK/listener.log" 2>&1 &
import socket, time
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(("127.0.0.1", 26657))
s.listen(5)
time.sleep(120)
PY
  LPID=$!
  for i in $(seq 1 50); do
    (exec 3<>/dev/tcp/127.0.0.1/26657) 2>/dev/null && break
    sleep 0.1
  done
  run_preview "drill-port-taken" "$ROOT" -proposal testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno
  rc=$?
  kill "$LPID" 2>/dev/null || true
  wait "$LPID" 2>/dev/null || true
  if [ $rc -ne 0 ] && grep -q "already in use" "$WORK/drill-port-taken.err" && \
     ! systemctl --user is-active --quiet foresight-preview; then
    pass "drill: port taken refuses" "$(grep -o '26657 is already in use.*' "$WORK/drill-port-taken.err" | head -1)"
  else
    fail "drill: port taken refuses" "exit=$rc $(tail -1 "$WORK/drill-port-taken.err")"
  fi

  # 3. Node killed mid-preview: clean error, no stale cold lock, next run works.
  "$BIN" preview -root "$ROOT" -json \
    -proposal testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno \
    >"$WORK/drill-kill.json" 2>"$WORK/drill-kill.err" &
  KPID=$!
  up=0
  for i in $(seq 1 180); do
    if systemctl --user is-active --quiet foresight-preview && \
       curl -s -m1 http://127.0.0.1:26657/status >/dev/null 2>&1; then up=1; break; fi
    kill -0 "$KPID" 2>/dev/null || break
    sleep 1
  done
  if [ "$up" = "1" ]; then
    systemctl --user stop foresight-preview 2>/dev/null || true
    for i in $(seq 1 90); do kill -0 "$KPID" 2>/dev/null || break; sleep 1; done
    if kill -0 "$KPID" 2>/dev/null; then
      kill "$KPID" 2>/dev/null || true
      fail "drill: node killed mid-preview" "preview did not exit after the node stopped"
    else
      wait "$KPID" 2>/dev/null; rc=$?
      if [ $rc -ne 0 ] && grep -q '^foresight:' "$WORK/drill-kill.err" && \
         ! grep -q 'panic:' "$WORK/drill-kill.err"; then
        pass "drill: node killed mid-preview" "clean error, exit $rc"
      else
        fail "drill: node killed mid-preview" "exit=$rc $(tail -1 "$WORK/drill-kill.err")"
      fi
    fi
  else
    kill "$KPID" 2>/dev/null || true
    wait "$KPID" 2>/dev/null || true
    fail "drill: node killed mid-preview" "node never came up: $(tail -1 "$WORK/drill-kill.err")"
  fi
  if flock -n "$COLD_LOCK" true 2>/dev/null; then
    pass "drill: no stale cold lock" "$COLD_LOCK free"
  else
    fail "drill: no stale cold lock" "$COLD_LOCK still held"
  fi
  if ! systemctl --user is-active --quiet foresight-preview; then
    pass "drill: killed node stopped" "unit inactive"
  else
    fail "drill: killed node stopped" "unit still active"
  fi
  # next run must work, not inherit the killed run's state
  if run_preview "drill-after-kill" "$ROOT" -tx testdata/txs/send.json; then
    check_note "drill-after-kill" 0 - 'stand_in'
  else
    fail "drill: next run after kill" "$(tail -1 "$WORK/drill-after-kill.err")"
  fi

  # 4. Stale warm slot after the base mtime changes: refill, never lease.
  WR="$WORK/warmroot"
  rm -rf "$WR"
  mkdir -p "$WR/.cache/fork" "$WR/bin" "$WR/data"
  ln -sfn "$ROOT/.cache/gno" "$WR/.cache/gno"
  ln -sfn "$ROOT/.cache/fork/genesis_full.json" "$WR/.cache/fork/genesis_full.json"
  ln -sfn "$ROOT/bin/fsnode" "$WR/bin/fsnode"
  ln -sfn "$ROOT/bin/gnokey" "$WR/bin/gnokey"
  ln -sfn "$ROOT/bin/foresight" "$WR/bin/foresight"
  ln -sfn "$ROOT/data/local" "$WR/data/local"
  if cp -a --reflink=always "$ROOT/.cache/fork/base" "$WR/.cache/fork/base" && \
     "$BIN" warm up -root "$WR" -size 1 >"$WORK/stale-warm-up.log" 2>&1; then
    old_base=$(jq -r '.base // empty' "$WR/.cache/fork/warm/0/slot.json" 2>/dev/null)
    # Only the private copy's mtime changes; the shared base is untouched.
    touch "$WR/.cache/fork/base"
    if "$BIN" preview -root "$WR" -json -warm -warm-size 1 -warm-refill=false \
        -proposal testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno \
        >"$WORK/stale-warm.json" 2>"$WORK/stale-warm.err"; then
      if grep -q "discarding slot 0" "$WORK/stale-warm.err" && \
         grep -q "refilling slot 0" "$WORK/stale-warm.err"; then
        pass "drill: stale warm slot refilled" "old base ${old_base:0:14}"
      else
        fail "drill: stale warm slot refilled" "no discard/refill: $(grep -o 'discarding slot 0.*' "$WORK/stale-warm.err" | head -1)"
      fi
      check_note "stale-warm" 2 - 'chain:validators' >/dev/null || true
    else
      fail "drill: stale warm slot refilled" "$(tail -1 "$WORK/stale-warm.err")"
    fi
    "$BIN" warm down -root "$WR" -size 1 >/dev/null 2>&1 || true
  else
    fail "drill: stale warm slot refilled" "warm up failed: $(tail -1 "$WORK/stale-warm-up.log")"
  fi
fi

# --- cleanup checks -----------------------------------------------------------------------------
if group_on cleanup || [ -z "$ONLY" ]; then
  cleanup
  trap - EXIT
  if [ -n "$(our_node_pids)" ]; then
    fail "cleanup: no fsnode left" "pids $(our_node_pids | tr '\n' ' ')"
  else
    pass "cleanup: no fsnode left" ""
  fi
  if systemctl --user list-units 'foresight*' --state=active --no-pager 2>/dev/null | grep -q 'foresight'; then
    fail "cleanup: no foresight unit active" "$(systemctl --user list-units 'foresight*' --state=active --no-pager 2>/dev/null | grep 'foresight' | head -1)"
  else
    pass "cleanup: no foresight unit active" ""
  fi
  if flock -n "$COLD_LOCK" true 2>/dev/null; then
    pass "cleanup: cold lock free" ""
  else
    fail "cleanup: cold lock free" "held"
  fi
fi

# --- results ------------------------------------------------------------------------------------
TOTAL=${#RESULTS[@]}
PASSED=$((TOTAL - FAILS))
commit="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
dirty=""
if ! git diff --quiet 2>/dev/null || [ -n "$(git ls-files --others --exclude-standard 2>/dev/null)" ]; then dirty=" (dirty)"; fi

{
  echo "# E2E results"
  echo
  echo "Generated by \`scripts/e2e.sh\` on $(date -u '+%Y-%m-%d %H:%M:%S UTC')."
  echo
  echo "- Commit: \`$commit\`$dirty"
  echo "- Fork base: \`.cache/fork/base\`, mtime $(date -r .cache/fork/base '+%Y-%m-%dT%H:%M:%SZ' 2>/dev/null || echo unknown)"
  echo "- Result: **$PASSED passed, $FAILS failed, $TOTAL total**"
  echo "- Work directory: \`${WORK#"$ROOT"/}\`"
  echo
  echo "| Result | Test | Detail |"
  echo "|---|---|---|"
  for r in "${RESULTS[@]}"; do
    IFS='|' read -r st name detail <<<"$r"
    echo "| $st | $name | ${detail//$'\n'/ } |"
  done
  echo
  if [ "${#RT_MISSES[@]}" -gt 0 ]; then
    echo "## Red-team misses"
    echo
    for m in "${RT_MISSES[@]}"; do echo "- $m"; done
  else
    echo "## Red-team misses"
    echo
    echo "None: every red-team fixture executed and raised at least one HIGH flag with the evidence its \`.severity\` file requires."
  fi
  echo
  echo "## Failure drills"
  echo
  echo "Node killed mid-preview, port 26657 taken, stale warm slot after a base mtime change, corrupt watcher state, and an unreachable RPC are covered by the rows above."
} >docs/e2e-results.md

echo
echo "[e2e] $PASSED passed, $FAILS failed, $TOTAL total; results in docs/e2e-results.md"
if [ "$FAILS" -gt 0 ]; then exit 1; fi
exit 0
