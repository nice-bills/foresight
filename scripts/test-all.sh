#!/usr/bin/env bash
# Run every test: Go core + Gno packages.
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/env.sh
export GNOROOT="$PWD/.cache/gno"
go vet ./... && go test ./...
for d in gno/p/pagediff gno/r/notes; do (cd "$d" && gno test .); done
