#!/bin/sh
set -eu

REPO=${FORESIGHT_REPO:-https://github.com/nice-bills/foresight.git}
DEST=${FORESIGHT_DIR:-"$PWD/foresight"}
CLIENT=${FORESIGHT_CLIENT:-claude}
DRY_RUN=0
while [ "$#" -gt 0 ]; do
  case "$1" in
    --dir) DEST=$2; shift 2 ;;
    --client) CLIENT=$2; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
done

if [ "$DRY_RUN" -eq 1 ]; then
  printf 'Would clone %s into %s\n' "$REPO" "$DEST"
  printf 'Would build Foresight, run setup, then install MCP client %s\n' "$CLIENT"
  exit 0
fi

if [ -e "$DEST" ]; then
  echo "destination already exists: $DEST" >&2
  exit 1
fi
command -v git >/dev/null 2>&1 || { echo "git is required" >&2; exit 1; }
command -v go >/dev/null 2>&1 || { echo "Go 1.23 or newer is required" >&2; exit 1; }
git clone --depth 1 "$REPO" "$DEST"
cd "$DEST"
mkdir -p bin
go build -o bin/foresight ./cmd/foresight
./bin/foresight setup -root "$DEST"
./bin/foresight mcp install --client "$CLIENT" --root "$DEST"
