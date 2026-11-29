#!/usr/bin/env bash
# Compare the local fork with mainnet AT THE SAME HEIGHT (default 1910636 = last replayed block).
# usage: scripts/verify_fork.sh [height] [local-rpc]
# Pages: Render outputs; Accounts: coins. Prints OK/DIFF per item; exit 1 if any DIFF.
set -uo pipefail
H="${1:-1910636}"
LOCAL="${2:-http://127.0.0.1:26657}"
MAIN="https://rpc.gno.land"
PAGES=(
  'gno.land/r/gov/dao:' 'gno.land/r/gov/dao:0' 'gno.land/r/gov/dao:20'
  'gno.land/r/gov/dao/memberstore/v0:' 'gno.land/r/gov/dao/memberstore/v0:members'
  'gno.land/r/sys/validators/v2:' 'gno.land/r/gnops/valopers:'
  'gno.land/r/gnoland/blog:' 'gno.land/r/gnoland/wugnot:' 'gno.land/r/sys/users:' 'gno.land/r/gnoswap/gns:'
)
ADDRS=(
  g1aeddlftlfk27ret5rf750d7w5dume3kcsm8r8m g1manfred47kzduec920z88wfr64ylksmdcedlf5
  g1m0rgan0rla00ygmdmp55f5m0unvsvknluyg2a4 g1ecsuj0q572jr0dhu29q9njtnmw03hyu7tyyvv6
  g1gzhj234kpajz963z5vf42j4ylddscnkez2wvly g1mpkp5lm8lwpm0pym4388836d009zfe4maxlqsq
  g1qv3dqyw46fut94z9t90jka58saw2e7l99nzqtr g1y7h659patawdy99mlufj9lp3t9cwpt8fq852zq
)
q() { # rpc path data(hex) [height]
  local h=""; [ -n "${4:-}" ] && h="&height=$4"
  curl -s -m 60 "$1/abci_query?path=%22$2%22&data=0x$3$h" | jq -r '.result.response | (.ResponseBase.Error // empty | tostring), (.ResponseBase.Data // "" | @base64d)' 2>/dev/null
}
hex() { printf '%s' "$1" | od -An -v -tx1 | tr -d ' \n'; }
bad=0
for p in "${PAGES[@]}"; do
  a=$(q "$LOCAL" vm/qrender "$(hex "$p")"); b=$(q "$MAIN" vm/qrender "$(hex "$p")" "$H")
  if [ "$a" == "$b" ]; then echo "OK   page $p ($(printf '%s' "$a" | wc -c) bytes)"; else echo "DIFF page $p (local $(printf '%s' "$a" | wc -c) / mainnet $(printf '%s' "$b" | wc -c) bytes)"; bad=1; fi
done
for ad in "${ADDRS[@]}"; do
  a=$(q "$LOCAL" "auth/accounts/$ad" "" | jq -r '.BaseAccount.coins' 2>/dev/null); b=$(q "$MAIN" "auth/accounts/$ad" "" "$H" | jq -r '.BaseAccount.coins' 2>/dev/null)
  if [ "$a" == "$b" ]; then echo "OK   balance $ad $a"; else echo "DIFF balance $ad local=$a mainnet=$b"; bad=1; fi
done
exit $bad
