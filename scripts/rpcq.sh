#!/usr/bin/env bash
# Query a realm's Render on a Gno RPC.  usage: rpcq.sh <pkgpath:render-path> [rpc-url]
# e.g. rpcq.sh 'gno.land/r/gov/dao/memberstore/v0:members'
set -euo pipefail
rpc="${2:-https://rpc.gno.land}"
hex=$(printf '%s' "$1" | od -An -v -tx1 | tr -d ' \n')
curl -s -m 60 "$rpc/abci_query?path=%22vm/qrender%22&data=0x${hex}" | jq -r '.result.response.ResponseBase.Data' | base64 -d
