#!/usr/bin/env bash
# flaky network: retry `go mod download` until it succeeds, for each gno module we build
source /home/bills/code/foresight/scripts/env.sh
cd /home/bills/code/foresight/.cache/gno
for d in . contribs/gnogenesis contribs/gnodev; do
  for i in $(seq 1 15); do
    (cd $d && go mod download 2>&1 | grep -v '^go: downloading' ) && break
    echo "retry $d $i"; sleep 3
  done
done
echo FETCH-DONE
