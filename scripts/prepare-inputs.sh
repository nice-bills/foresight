#!/usr/bin/env bash
# Fetch or create every ignored local input needed to build and preview the fork.
#
# This script is idempotent: on a fresh clone it downloads the public mainnet
# transaction exports and genesis, generates throw-away local test keys and
# local node config/secrets, and derives the replay indexes; on later runs it
# verifies what is already there and skips network work when possible.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
source "$ROOT/scripts/env.sh"
cd "$ROOT"

# Always use this checkout's Gno source tree, even if the caller exported a
# GNOROOT for another clone.
export GNOROOT="$ROOT/.cache/gno"

EXPORTS=data/tx-exports
GENESIS=.cache/dl/genesis.json.gz
GENESIS_URL=https://github.com/gnolang/gno/releases/download/chain/mainnet/genesis.json
GENESIS_SHA=ea22691003130eae3ba975b7d16460706b5d75ce6c04ae82c0c4faeab7de91f0
KEYHOME=data/local/keys
NODE=data/local/node
GNOKEY="$ROOT/bin/gnokey"
GNOLAND="$ROOT/bin/gnoland"

for tool in "$GNOKEY" "$GNOLAND"; do
  [ -x "$tool" ] || { echo "prepare-inputs: missing $tool; build the Gno tools first (foresight setup does this)" >&2; exit 1; }
done
for tool in git python3 curl gzip sha256sum; do
  command -v "$tool" >/dev/null 2>&1 || { echo "prepare-inputs: required command '$tool' is missing" >&2; exit 1; }
done

echo "Preparing local fork inputs (public chain data plus throw-away local keys)."
mkdir -p data .cache/dl .cache/work data/corpus "$KEYHOME" "$NODE"

# --- 1. public mainnet transaction exports -----------------------------------------------------
if [ ! -d "$EXPORTS/.git" ]; then
  if [ -e "$EXPORTS" ] && [ -n "$(find "$EXPORTS" -mindepth 1 -maxdepth 1 -print -quit)" ]; then
    echo "fork input error: $EXPORTS exists but is not a tx-exports git checkout; move it aside and rerun setup" >&2
    exit 1
  fi
  echo "Fetching public mainnet transaction exports (about 285 MB); this takes a few minutes."
  rmdir "$EXPORTS" 2>/dev/null || true
  git clone --depth 1 --filter=blob:none --sparse https://github.com/gnolang/tx-exports.git "$EXPORTS"
fi
want_exports=$(git -C "$EXPORTS" ls-tree -r --name-only HEAD mainnet.gno.land 2>/dev/null \
  | awk '/^mainnet\.gno\.land\/backup_.*\.jsonl$/{n++} END{print n+0}') || want_exports=0
have_exports=0
if [ -d "$EXPORTS/mainnet.gno.land" ]; then
  have_exports=$(find "$EXPORTS/mainnet.gno.land" -maxdepth 1 -name 'backup_*.jsonl' | wc -l)
fi
if [ "$want_exports" -eq 0 ] || [ "$have_exports" -lt "$want_exports" ]; then
  echo "Checking out mainnet.gno.land tx export files ($want_exports backup files)."
  git -C "$EXPORTS" sparse-checkout set mainnet.gno.land extractor
fi
compgen -G "$EXPORTS/mainnet.gno.land/backup_*.jsonl" >/dev/null || {
  echo "fork input error: $EXPORTS/mainnet.gno.land has no backup_*.jsonl files" >&2
  exit 1
}
echo "Transaction exports ready at $EXPORTS/mainnet.gno.land."

# --- 2. public mainnet genesis -----------------------------------------------------------------
genesis_ok() {
  [ -s "$GENESIS" ] || return 1
  gzip -t "$GENESIS" 2>/dev/null || return 1
  local sum
  sum=$(gzip -dc "$GENESIS" 2>/dev/null | sha256sum | awk '{print $1}') || return 1
  [ "$sum" = "$GENESIS_SHA" ]
}
if genesis_ok; then
  echo "Using verified mainnet genesis at $GENESIS."
else
  echo "Fetching the public gnoland-1 genesis (about 324 MB raw) and compressing it."
  raw=.cache/dl/genesis.json.part
  gz=.cache/dl/genesis.json.gz.part
  rm -f "$raw" "$gz"
  if ! curl -fL --retry 3 --retry-delay 2 -o "$raw" "$GENESIS_URL"; then
    rm -f "$raw"
    echo "fork input error: could not download the mainnet genesis from $GENESIS_URL" >&2
    exit 1
  fi
  actual=$(sha256sum "$raw" | awk '{print $1}')
  if [ "$actual" != "$GENESIS_SHA" ]; then
    rm -f "$raw"
    echo "fork input error: mainnet genesis checksum mismatch (got $actual, want $GENESIS_SHA)" >&2
    exit 1
  fi
  gzip -9 -c "$raw" > "$gz"
  gzip -t "$gz" || { rm -f "$raw" "$gz"; echo "fork input error: compressed genesis failed integrity check" >&2; exit 1; }
  mv "$gz" "$GENESIS"
  rm -f "$raw"
  echo "Mainnet genesis ready and verified at $GENESIS."
fi

# --- 3. throw-away local test keys -------------------------------------------------------------
has_key() {
  "$GNOKEY" list -home "$KEYHOME" 2>/dev/null \
    | awk -v n=" $1 " 'index($0,n){found=1} END{exit !found}'
}
for name in fs1 fs2 fs3 fsuser; do
  if has_key "$name"; then
    continue
  fi
  echo "Creating throw-away local test key $name in $KEYHOME (no real-chain funds)."
  printf '\n' | "$GNOKEY" add -insecure-password-stdin -nobackup -home "$KEYHOME" "$name" >/dev/null
  has_key "$name" || { echo "fork input error: failed to create local test key $name" >&2; exit 1; }
done
echo "Local test keys ready in $KEYHOME."

# --- 4. local node config and validator/node secrets -------------------------------------------
if [ ! -s "$NODE/config/config.toml" ]; then
  echo "Creating default local node config at $NODE/config/config.toml."
  mkdir -p "$NODE/config"
  "$GNOLAND" config init --config-path "$NODE/config/config.toml"
fi
# A restartable lone-validator local fork needs fast_sync off (the generated
# default is true) and a short commit timeout; otherwise a previewed copy of
# the base answers RPC but never starts consensus.
cfg="$NODE/config/config.toml"
grep -qE '^fast_sync[[:space:]]*=' "$cfg" || { echo "fork input error: $cfg has no fast_sync setting" >&2; exit 1; }
grep -qE '^timeout_commit[[:space:]]*=' "$cfg" || { echo "fork input error: $cfg has no timeout_commit setting" >&2; exit 1; }
sed -i 's|^fast_sync[[:space:]]*=.*|fast_sync = false|' "$cfg"
sed -i 's|^timeout_commit[[:space:]]*=.*|timeout_commit = "1s"|' "$cfg"
need_secrets=0
for file in priv_validator_key.json priv_validator_state.json node_key.json; do
  [ -s "$NODE/secrets/$file" ] || need_secrets=1
done
if [ "$need_secrets" -eq 1 ]; then
  echo "Creating local fork node secrets in $NODE/secrets."
  mkdir -p "$NODE/secrets"
  tmp="$NODE/secrets/.prepare.$$"
  rm -rf "$tmp"
  mkdir -p "$tmp"
  "$GNOLAND" secrets init --data-dir "$tmp"
  for file in priv_validator_key.json priv_validator_state.json node_key.json; do
    if [ ! -s "$NODE/secrets/$file" ]; then
      mv "$tmp/$file" "$NODE/secrets/$file"
    fi
  done
  rm -rf "$tmp"
fi
for file in priv_validator_key.json priv_validator_state.json node_key.json; do
  [ -s "$NODE/secrets/$file" ] || { echo "fork input error: missing $NODE/secrets/$file" >&2; exit 1; }
done
echo "Local node config and secrets ready."

# --- 5. transaction heights and results from the public indexer --------------------------------
export_count=$(wc -l "$EXPORTS"/mainnet.gno.land/backup_*.jsonl | awk '$2 != "total" {n += $1} END {print n+0}')
have_heights=0
[ -s data/heights.jsonl ] && have_heights=$(wc -l < data/heights.jsonl)
if [ "$have_heights" -lt "$export_count" ]; then
  echo "Fetching transaction heights and results from the public Gno indexer (about 2 minutes; resumes if interrupted)."
  python3 -I scripts/fetch_heights.py data/heights.jsonl
  have_heights=$(wc -l < data/heights.jsonl)
  if [ "$have_heights" -lt "$export_count" ]; then
    echo "fork input error: data/heights.jsonl has $have_heights rows, fewer than the $export_count exported txs" >&2
    exit 1
  fi
else
  echo "Using existing transaction heights at data/heights.jsonl ($have_heights rows)."
fi

# --- 6. GovDAO replay index and genesis balance allowlist --------------------------------------
if [ ! -s data/corpus/govdao.jsonl ]; then
  echo "Building the GovDAO replay index from the public transaction exports (offline)."
  python3 -I scripts/corpus_build.py --no-enrich
  [ -s data/corpus/govdao.jsonl ] || { echo "fork input error: corpus_build.py did not write data/corpus/govdao.jsonl" >&2; exit 1; }
else
  echo "Using existing GovDAO replay index at data/corpus/govdao.jsonl."
fi
if [ ! -s .cache/work/addrs_all.txt ]; then
  echo "Building the genesis balance allowlist."
  python3 -I scripts/gen-addrs.py -out .cache/work/addrs_all.txt
  [ -s .cache/work/addrs_all.txt ] || { echo "fork input error: gen-addrs.py did not write .cache/work/addrs_all.txt" >&2; exit 1; }
else
  echo "Using existing genesis balance allowlist at .cache/work/addrs_all.txt."
fi

echo "Local fork inputs are ready."
