#!/usr/bin/env bash
# Build gnoland, gnokey, gnogenesis (and gnodev) from .cache/gno into ./bin. Low-memory settings.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
source "$ROOT/scripts/env.sh"
export GNOROOT="$ROOT/.cache/gno"
mkdir -p "$ROOT/bin"
cd $ROOT/.cache/gno
VERSION=$(git describe --tags --exact-match --match 'v*')
FLAGS="-trimpath -buildvcs=false -ldflags -X=github.com/gnolang/gno/tm2/pkg/version.Version=$VERSION"
export CGO_ENABLED=0
t0=$(date +%s)
(cd gno.land && go build $FLAGS -o $ROOT/bin/gnoland ./cmd/gnoland)
echo "gnoland built $(( $(date +%s)-t0 ))s"
(cd gno.land && go build $FLAGS -o $ROOT/bin/gnokey ./cmd/gnokey)
echo "gnokey built $(( $(date +%s)-t0 ))s"
(cd contribs/gnogenesis && go build $FLAGS -o $ROOT/bin/gnogenesis .)
# fsreplay: chunked InitChain replay + consensus-state patch (scripts/gno-local.patch)
(cd gno.land && go build $FLAGS -o $ROOT/bin/fsreplay ./cmd/foresight-replay)
echo "gnogenesis built $(( $(date +%s)-t0 ))s"
(cd contribs/gnodev && go build $FLAGS -o $ROOT/bin/gnodev .) || echo "gnodev build failed (non-fatal)"
(cd "$ROOT/scripts/gentrim" && go build -o "$ROOT/bin/gentrim" .)
echo "gentrim built $(( $(date +%s)-t0 ))s"
echo "all done $(( $(date +%s)-t0 ))s"
