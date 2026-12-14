#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT"
VERSION=${1:-dev}
mkdir -p dist
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
  GOOS=${target%/*}; GOARCH=${target#*/}
  out="dist/foresight-${VERSION}-${GOOS}-${GOARCH}"
  CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -o "$out" ./cmd/foresight
done
if [ ! -d .cache/fork/base ]; then
  echo "missing .cache/fork/base; run scripts/fork.sh before packaging the fork base" >&2
  exit 1
fi
tar -C .cache/fork -czf "dist/fork-base-${VERSION}.tar.gz" base genesis_full.json
cd dist
sha256sum "fork-base-${VERSION}.tar.gz" > "fork-base-${VERSION}.tar.gz.sha256"
echo "Built artifacts in dist/. Nothing was uploaded."
