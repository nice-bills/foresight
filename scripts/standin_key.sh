#!/usr/bin/env bash
# Create the ordinary local test key that `foresight preview -tx` / -msg-call
# signs as, and print the genesis balance line that funds it.
#
#   scripts/standin_key.sh                  # key "fsuser", 100 GNOT
#   scripts/standin_key.sh -name fsx -amount 1000000000ugnot
#
# Why a separate key: fs1..fs3 are swapped in as GovDAO T1 members and added to
# run_submitters by scripts/gen_member_swap.py, so a -tx preview signed as fs1
# succeeds at membership-, permission- and balance-gated steps where the real
# sender fails on mainnet. fsuser is in neither list; it only holds the coins
# this script funds, which the note prints ("funded with N GNOT on this fork").
#
# The line goes into the fork's genesis through fork.sh's extra balances:
#
#   scripts/fork.sh --refresh --extra-balances "$(scripts/standin_key.sh -out .cache/fork/standin_bal.txt)"
#
# (fork.sh also needs to append that file to the default $F/extra_bal.txt; see
# docs/tx-preview.md. Until the base is rebuilt with it, fsuser exists but is
# unfunded, and the note says so.)
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
source "$ROOT/scripts/env.sh"
KEYHOME="$ROOT/data/local/keys"
NAME=fsuser
AMOUNT=100000000ugnot # 100 GNOT: enough for a 1 GNOT send plus fees
OUT=""
while [ $# -gt 0 ]; do case "$1" in
  -name) NAME="$2"; shift 2;;
  -amount) AMOUNT="$2"; shift 2;;
  -home) KEYHOME="$2"; shift 2;;
  -out) OUT="$2"; shift 2;;
  *) echo "unknown arg $1" >&2; exit 2;;
esac; done

if ! gnokey list -home "$KEYHOME" | awk -v n=" $NAME " 'index($0,n){found=1} END{exit !found}'; then
  echo "creating local test key $NAME in $KEYHOME (no funds on any real chain)" >&2
  # -nobackup: never print a seed phrase to a log; -insecure-password-stdin:
  # these are password-less throw-away keys, like fs1..fs3.
  printf '\n' | gnokey add -insecure-password-stdin -nobackup -home "$KEYHOME" "$NAME" >/dev/null
fi
ADDR=$(gnokey list -home "$KEYHOME" | awk -v n=" $NAME " 'index($0,n){print $6}')
[ -n "$ADDR" ] || { echo "could not read the address of $NAME" >&2; exit 1; }
LINE="$ADDR=$AMOUNT"
if [ -n "$OUT" ]; then
  mkdir -p "$(dirname "$OUT")"
  printf '%s\n' "$LINE" > "$OUT"
  echo "$NAME $ADDR funded line written to $OUT" >&2
fi
printf '%s\n' "$LINE"
