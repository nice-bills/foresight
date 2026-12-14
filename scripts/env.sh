# source me: puts Go + foresight bin on PATH, low-memory build settings
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_BIN="$HOME/.local/share/mise/installs/go/1.25.14/bin"
[ -x "$GO_BIN/go" ] || GO_BIN=""
export PATH="$GO_BIN:$ROOT/bin:$PATH"
export GOFLAGS="-p=3"
export GOMAXPROCS=4
export GOGC=50
export GOPROXY="https://proxy.golang.org,direct"
export GNOROOT="${GNOROOT:-$ROOT/.cache/gno}"

# cold_lock_path [port] prints the machine-wide claim for the cold node's RPC
# port. Keyed by port, not by checkout: every clone uses the same unit and
# port, so a per-clone lock let one clone Reset another's node mid-run.
# Keep this identical to fork.MachineLockPath in Go (internal/fork/lock.go).
cold_lock_path() {
  local port="${1:-26657}"
  if [ -n "${XDG_RUNTIME_DIR:-}" ]; then
    printf '%s/foresight-%s.lock' "$XDG_RUNTIME_DIR" "$port"
  else
    printf '%s/foresight-%s-%s.lock' "${TMPDIR:-/tmp}" "$(id -u)" "$port"
  fi
}
