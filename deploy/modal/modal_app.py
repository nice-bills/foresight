"""Hosted Foresight on Modal.

Functions share one Modal Volume at /data:
  * build_fork - run ONCE: builds the Gno toolchain, inputs and slim mainnet
    fork base on the volume. Takes tens of minutes; run with
    `modal run deploy/modal/modal_app.py --cmd build`.
  * serve - the LIGHT always-on-demand web server (cpu=0.125, memory=256 MiB,
    concurrent inputs, no fork). It serves Go `foresight mcp -http :8080
    -public`, answers from cached notes on the volume plus cheap RPC calls, and
    calls the heavy preview function only for a real, uncached proposal id.
  * preview_proposal_heavy - the HEAVY one-at-a-time fork preview function
    (max_containers=1, timeout=300s) reached only through the light server's
    local bridge. A Modal Dict caps global heavy runs per UTC day.
  * precompute_notes - run ONCE after deploy to fill the note cache for every
    existing mainnet GovDAO proposal (`--cmd precompute`), bypassing the daily
    public cap because only the owner can invoke it.
  * precompute_test_proposals - run ONCE after deploy to fill the note cache
    for the 14 fixed red-team test fixtures (`--cmd precompute-test`), also
    bypassing the daily public cap and never counting toward it.

The container-safe code paths are selected with FORESIGHT_NO_SYSTEMD=1:
fork.sh/Go fork.Node launch fsnode as a child process instead of a systemd
unit, and the fork base copy uses --reflink=auto (falling back to a plain copy
on filesystems without reflinks).
"""

from __future__ import annotations

import base64
import http.server
import json
import os
import re
import shutil
import subprocess
import threading
import time
import urllib.request
from pathlib import Path

import modal

APP_NAME = "foresight-hosted"
VOLUME_NAME = "foresight-modal-data"
USAGE_DICT_NAME = "foresight-heavy-usage"
PORT = 8080
BRIDGE_PORT = 8090
CONTAINER_REPO = "/app/foresight"
HEAVY_DAILY_CAP = 5
HEAVY_TIMEOUT_SECONDS = 300
NOT_FOUND_CACHE_TTL_SECONDS = 10 * 60
FAILED_CACHE_TTL_SECONDS = 6 * 3600
MAINNET_RPC = "https://rpc.gno.land/"
_HERE = Path(__file__).resolve()
# Locally this file is deploy/modal/modal_app.py inside the repo; in a Modal
# container it is mounted at /root/modal_app.py and the repo is /app/foresight.
REPO_ROOT = _HERE.parents[2] if len(_HERE.parents) > 2 else Path(CONTAINER_REPO)
DATA_ROOT = "/data"
PATH_ENV = "/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

app = modal.App(APP_NAME)
volume = modal.Volume.from_name(VOLUME_NAME, create_if_missing=True)
usage = modal.Dict.from_name(USAGE_DICT_NAME, create_if_missing=True)

# Small CPU-only image with Go and the shell tools fork.sh needs. The repo is
# baked into the image and bin/foresight is built once here.
image = (
    modal.Image.debian_slim(python_version="3.11")
    .apt_install(
        "bash",
        "ca-certificates",
        "coreutils",
        "curl",
        "git",
        "gzip",
        "jq",
        "procps",
        "python3",
        "tar",
        "util-linux",
    )
    .run_commands(
        "curl -fsSL https://go.dev/dl/go1.25.14.linux-amd64.tar.gz -o /tmp/go.tgz",
        "tar -C /usr/local -xzf /tmp/go.tgz && rm -f /tmp/go.tgz",
        "ln -sf /usr/local/go/bin/go /usr/local/bin/go && ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt",
        "go version",
        env={"PATH": PATH_ENV},
    )
    .env({"PATH": PATH_ENV, "HOME": "/root", "GOPATH": "/root/go", "GOCACHE": "/root/.cache/go-build"})
    .add_local_dir(
        str(REPO_ROOT),
        "/app/foresight",
        copy=True,
        ignore=[
            ".git",
            ".git/**",
            ".cache",
            ".cache/**",
            "bin",
            "bin/**",
            "web",
            "web/**",
            "video",
            "video/**",
            "submission",
            "submission/**",
            "data/local",
            "data/tx-exports",
            "**/__pycache__",
            "**/*.pyc",
            "**/node_modules",
        ],
    )
    .run_commands(
        "cd /app/foresight && mkdir -p bin && CGO_ENABLED=0 go build -o bin/foresight ./cmd/foresight",
        "test -x /app/foresight/bin/foresight",
        env={
            "PATH": PATH_ENV,
            "HOME": "/root",
            "GOPATH": "/root/go",
            "GOCACHE": "/root/.cache/go-build",
            "CGO_ENABLED": "0",
        },
    )
)

HEAVY_ENV = {
    "PATH": PATH_ENV,
    "HOME": "/root",
    "GOPATH": "/root/go",
    "GOCACHE": "/root/.cache/go-build",
    "FORESIGHT_NO_SYSTEMD": "1",
    "FORESIGHT_NODE_LOG": "warn",
}


def _utc_day() -> str:
    return time.strftime("%Y-%m-%d", time.gmtime())


def _daily_count() -> int:
    try:
        return int(usage.get(_utc_day(), 0) or 0)
    except Exception as exc:  # pragma: no cover - best effort
        print(f"usage dict read failed: {exc}", flush=True)
        return 0


def _link(path: str | Path, target: str) -> None:
    """Point path at target, replacing a previous file/link but never a repo directory."""
    p = Path(path)
    p.parent.mkdir(parents=True, exist_ok=True)
    if p.is_symlink():
        if os.readlink(p) == target:
            return
        p.unlink()
    elif p.exists():
        if p.is_dir():
            shutil.rmtree(p)
        else:
            p.unlink()
    os.symlink(target, p)


def _prepare_build_layout() -> None:
    root = Path(CONTAINER_REPO)
    for d in (
        f"{DATA_ROOT}/cache",
        f"{DATA_ROOT}/cache/fork",
        f"{DATA_ROOT}/data/local",
        f"{DATA_ROOT}/bin",
        f"{DATA_ROOT}/notes",
    ):
        Path(d).mkdir(parents=True, exist_ok=True)
    # Everything ignored by git that the fork build needs survives in /data:
    # .cache holds the Gno source tree, the slim fork base and genesis; data/local
    # holds the local test keys and node secrets the base was built against.
    _link(root / ".cache", f"{DATA_ROOT}/cache")
    _link(root / "data" / "local", f"{DATA_ROOT}/data/local")


def _prepare_heavy_layout() -> None:
    root = Path(CONTAINER_REPO)
    cache_fork = root / ".cache" / "fork"
    cache_fork.mkdir(parents=True, exist_ok=True)
    # Keep the working copy of the node (.cache/fork/run) on the container's
    # local disk; only the immutable base/genesis and Gno source come from the
    # volume. fork.Node.Reset resolves the base symlink before copying.
    _link(root / ".cache" / "gno", f"{DATA_ROOT}/cache/gno")
    _link(cache_fork / "base", f"{DATA_ROOT}/cache/fork/base")
    _link(cache_fork / "genesis_full.json", f"{DATA_ROOT}/cache/fork/genesis_full.json")
    _link(root / "data" / "local", f"{DATA_ROOT}/data/local")
    for name in ("gnoland", "gnokey", "gentrim", "fsnode"):
        _link(root / "bin" / name, f"{DATA_ROOT}/bin/{name}")
    Path(f"{DATA_ROOT}/notes").mkdir(parents=True, exist_ok=True)


def _check_volume_ready() -> None:
    needed = [
        f"{DATA_ROOT}/cache/fork/base/config/config.toml",
        f"{DATA_ROOT}/cache/fork/genesis_full.json",
        f"{DATA_ROOT}/cache/gno/gno.land",
        f"{DATA_ROOT}/data/local/keys",
        f"{DATA_ROOT}/bin/gnokey",
        f"{DATA_ROOT}/bin/fsnode",
        f"{DATA_ROOT}/bin/gnoland",
        f"{DATA_ROOT}/bin/gentrim",
    ]
    missing = [p for p in needed if not Path(p).exists()]
    if missing:
        raise RuntimeError(
            "Modal volume is missing fork build outputs: "
            + ", ".join(missing)
            + ". Run `modal run deploy/modal/modal_app.py --cmd build` once first."
        )


def _reload_volume(label: str) -> None:
    try:
        volume.reload()
    except Exception as exc:  # pragma: no cover - best effort logging
        print(f"{label}: volume reload failed: {exc}", flush=True)


def _cached_outcome(proposal_id: int) -> dict | None:
    """Return an existing cache outcome without starting a preview.

    Successful notes are kept until explicitly refreshed (force=True). Only
    failures expire (6 h) and not-found ids expire quickly (10 min).
    """
    now = time.time()
    ok_path = Path(f"{DATA_ROOT}/notes/proposal-{proposal_id}.json")
    try:
        if ok_path.exists():
            return {"status": "ok", "proposal_id": proposal_id, "cached": True}
    except OSError:
        pass
    err_path = Path(f"{DATA_ROOT}/notes/proposal-{proposal_id}.err.json")
    try:
        if err_path.exists():
            data = json.loads(err_path.read_text(encoding="utf-8"))
            outcome = data.get("outcome") or "failed"
            ttl = NOT_FOUND_CACHE_TTL_SECONDS if outcome == "not_found" else FAILED_CACHE_TTL_SECONDS
            if now - err_path.stat().st_mtime < ttl:
                status = "not_found" if outcome == "not_found" else "failed"
                return {"status": status, "proposal_id": proposal_id, "cached": True,
                        "message": data.get("error") or ""}
    except Exception:
        pass
    return None


def _run_preview_cli(proposal_id: int, force: bool = False) -> dict:
    """Run the Go heavy worker CLI for one proposal and commit the volume."""
    env = os.environ.copy()
    env["PATH"] = PATH_ENV
    env["FORESIGHT_NO_SYSTEMD"] = "1"
    env["FORESIGHT_NODE_LOG"] = "warn"
    cmd = [
        f"{CONTAINER_REPO}/bin/foresight",
        "preview-note",
        "-root",
        CONTAINER_REPO,
        "-notes-dir",
        f"{DATA_ROOT}/notes",
        "-proposal",
        str(proposal_id),
        "-timeout",
        "120s",
    ]
    if force:
        cmd.append("-force")
    try:
        proc = subprocess.run(
            cmd,
            cwd=CONTAINER_REPO,
            env=env,
            capture_output=True,
            text=True,
            timeout=180,
        )
    except subprocess.TimeoutExpired:
        print(f"preview-note #{proposal_id}: timed out", flush=True)
        return {"status": "failed", "proposal_id": proposal_id, "message": "preview timed out"}
    if proc.stdout.strip():
        print(proc.stdout.strip(), flush=True)
    if proc.stderr.strip():
        print(proc.stderr.strip(), flush=True)
    try:
        volume.commit()
    except Exception as exc:  # pragma: no cover - best effort logging
        print(f"preview-note #{proposal_id}: volume commit failed: {exc}", flush=True)
    if proc.returncode != 0:
        return {"status": "error", "proposal_id": proposal_id, "message": "preview failed"}
    outcome = None
    for line in reversed(proc.stdout.strip().splitlines()):
        try:
            outcome = json.loads(line)
            break
        except Exception:
            continue
    if not isinstance(outcome, dict):
        return {"status": "error", "proposal_id": proposal_id, "message": "preview finished"}
    kind = outcome.get("outcome")
    if kind == "ok":
        return {"status": "ok", "proposal_id": proposal_id}
    if kind == "not_found":
        return {"status": "not_found", "proposal_id": proposal_id,
                "message": outcome.get("error") or ""}
    return {"status": "failed", "proposal_id": proposal_id,
            "message": f"preview failed for proposal #{proposal_id}; cached result saved"}


def _run_test_preview_cli(name: str, force: bool = False) -> dict:
    """Run the Go heavy worker CLI for one allowlisted test proposal and commit."""
    env = os.environ.copy()
    env["PATH"] = PATH_ENV
    env["FORESIGHT_NO_SYSTEMD"] = "1"
    env["FORESIGHT_NODE_LOG"] = "warn"
    cmd = [
        f"{CONTAINER_REPO}/bin/foresight",
        "preview-note",
        "-root",
        CONTAINER_REPO,
        "-notes-dir",
        f"{DATA_ROOT}/notes",
        "-test-proposal",
        name,
        "-timeout",
        "120s",
    ]
    if force:
        cmd.append("-force")
    try:
        proc = subprocess.run(
            cmd,
            cwd=CONTAINER_REPO,
            env=env,
            capture_output=True,
            text=True,
            timeout=180,
        )
    except subprocess.TimeoutExpired:
        print(f"preview-note test {name}: timed out", flush=True)
        return {"status": "failed", "test_proposal": name, "message": "preview timed out"}
    if proc.stdout.strip():
        print(proc.stdout.strip(), flush=True)
    if proc.stderr.strip():
        print(proc.stderr.strip(), flush=True)
    try:
        volume.commit()
    except Exception as exc:  # pragma: no cover - best effort logging
        print(f"preview-note test {name}: volume commit failed: {exc}", flush=True)
    if proc.returncode != 0:
        return {"status": "error", "test_proposal": name, "message": "preview failed"}
    outcome = None
    for line in reversed(proc.stdout.strip().splitlines()):
        try:
            outcome = json.loads(line)
            break
        except Exception:
            continue
    if not isinstance(outcome, dict):
        return {"status": "error", "test_proposal": name, "message": "preview finished"}
    if outcome.get("outcome") == "ok":
        return {"status": "ok", "test_proposal": name}
    return {"status": "failed", "test_proposal": name,
            "message": f"preview failed for test proposal {name}; cached result saved"}


def _list_test_proposal_entries() -> list[dict]:
    """Ask the Go binary for its startup-built fixed test-proposal allowlist."""
    env = os.environ.copy()
    env["PATH"] = PATH_ENV
    cmd = [
        f"{CONTAINER_REPO}/bin/foresight",
        "preview-note",
        "-root",
        CONTAINER_REPO,
        "-list-test-proposals",
    ]
    proc = subprocess.run(cmd, cwd=CONTAINER_REPO, env=env,
                          capture_output=True, text=True, timeout=60, check=True)
    entries = json.loads(proc.stdout)
    if not isinstance(entries, list):
        raise RuntimeError("unexpected test proposal allowlist output")
    return entries


def _list_mainnet_proposal_ids() -> list[int]:
    """Read every positive GovDAO proposal id from mainnet list pages."""
    ids: set[int] = set()
    for page in range(1, 11):
        path = "gno.land/r/gov/dao:" + ("" if page == 1 else f"?page={page}")
        body = json.dumps({
            "jsonrpc": "2.0",
            "id": 1,
            "method": "abci_query",
            "params": {
                "path": "vm/qrender",
                "data": base64.b64encode(path.encode()).decode(),
            },
        }).encode()
        req = urllib.request.Request(MAINNET_RPC, body, {"Content-Type": "application/json"})
        with urllib.request.urlopen(req, timeout=30) as resp:
            data = json.load(resp)
        raw = data["result"]["response"]["ResponseBase"]["Data"]
        text = base64.b64decode(raw).decode("utf-8")
        found = [int(m.group(1)) for m in re.finditer(r"\[Prop #(\d+) - ", text)]
        if not found:
            break
        for proposal_id in found:
            if proposal_id > 0:
                ids.add(proposal_id)
    return sorted(ids)


@app.function(
    image=image,
    volumes={DATA_ROOT: volume},
    cpu=4,
    memory=8192,
    timeout=7200,
    max_containers=1,
    scaledown_window=5,
    retries=0,
    env=HEAVY_ENV,
)
def build_fork() -> str:
    """Build the slim mainnet fork base and toolchain into the volume once."""
    _prepare_build_layout()
    env = os.environ.copy()
    env["FORESIGHT_NO_SYSTEMD"] = "1"
    env["GOFLAGS"] = "-p=3"
    env["GOMAXPROCS"] = "4"
    env["GOGC"] = "50"
    env["GNOROOT"] = f"{CONTAINER_REPO}/.cache/gno"
    # `foresight setup` builds Gno and runs prepare-inputs.sh + fork.sh. The
    # scripts take the container-safe direct-process path because
    # FORESIGHT_NO_SYSTEMD=1 is exported above.
    subprocess.run(
        ["bash", "-lc", f"cd {CONTAINER_REPO} && ./bin/foresight setup -root {CONTAINER_REPO}"],
        check=True,
        env=env,
        timeout=6900,
    )
    # Persist the Gno binaries next to the keys/base on the volume. The
    # heavy container builds its own bin/foresight from the image and links
    # these four tools from /data/bin.
    for name in ("gnoland", "gnokey", "gentrim", "fsnode"):
        src = Path(CONTAINER_REPO) / "bin" / name
        if not src.exists():
            raise RuntimeError(f"foresight setup did not produce {src}")
        dst = Path(DATA_ROOT) / "bin" / name
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(src, dst)
        dst.chmod(0o755)
    Path(f"{DATA_ROOT}/fork-ready.txt").write_text(
        "foresight fork base built for Modal\n", encoding="utf-8"
    )
    volume.commit()
    return "fork base ready on volume"


@app.function(
    image=image,
    volumes={DATA_ROOT: volume},
    cpu=2,
    memory=4096,
    timeout=HEAVY_TIMEOUT_SECONDS,
    max_containers=1,
    scaledown_window=10,
    retries=0,
    env=HEAVY_ENV,
)
def preview_proposal_heavy(proposal_id: int, bypass_limit: bool = False, force: bool = False) -> dict:
    """Run one cold preview on the fork. max_containers=1 serialises runs."""
    if proposal_id <= 0:
        return {"status": "error", "message": "proposal id must be positive"}
    _prepare_heavy_layout()
    _check_volume_ready()
    _reload_volume("heavy")
    if not force:
        cached = _cached_outcome(proposal_id)
        if cached is not None:
            return cached
    if not bypass_limit:
        day = _utc_day()
        count = _daily_count()
        if count >= HEAVY_DAILY_CAP:
            return {"status": "limit",
                    "message": "daily preview limit reached, cached notes still available"}
        usage[day] = count + 1
    return _run_preview_cli(proposal_id, force=force)


@app.function(
    image=image,
    volumes={DATA_ROOT: volume},
    cpu=2,
    memory=4096,
    timeout=3600,
    max_containers=1,
    scaledown_window=5,
    retries=0,
    env=HEAVY_ENV,
)
def precompute_notes() -> dict:
    """Fill the cache for all existing mainnet GovDAO proposals once."""
    _prepare_heavy_layout()
    _check_volume_ready()
    _reload_volume("precompute")
    ids = _list_mainnet_proposal_ids()
    print(f"precompute: mainnet proposal ids {ids[0]}..{ids[-1]} (count {len(ids)})", flush=True)
    summary = {"total": len(ids), "ok": 0, "cached": 0, "failed": 0, "not_found": 0, "results": {}}
    for proposal_id in ids:
        cached = _cached_outcome(proposal_id)
        if cached is not None:
            status = cached.get("status", "ok")
            print(f"precompute #{proposal_id}: cached ({status})", flush=True)
        else:
            print(f"precompute #{proposal_id}: running...", flush=True)
            out = _run_preview_cli(proposal_id)
            status = out.get("status", "error")
            print(f"precompute #{proposal_id}: {status}", flush=True)
        summary["results"][str(proposal_id)] = status
        if status == "ok":
            if cached is not None:
                summary["cached"] += 1
            else:
                summary["ok"] += 1
        elif status == "not_found":
            summary["not_found"] += 1
        else:
            summary["failed"] += 1
    _reload_volume("precompute")
    try:
        volume.commit()
    except Exception as exc:  # pragma: no cover
        print(f"precompute final commit failed: {exc}", flush=True)
    print("precompute summary: " + json.dumps(summary), flush=True)
    return summary


@app.function(
    image=image,
    volumes={DATA_ROOT: volume},
    cpu=2,
    memory=4096,
    timeout=3600,
    max_containers=1,
    scaledown_window=5,
    retries=0,
    env=HEAVY_ENV,
)
def precompute_test_proposals(force: bool = False) -> dict:
    """Fill the cache for all fixed red-team test proposals once.

    Owner-only heavy job: it bypasses and never increments the public daily
    heavy-preview cap.
    """
    _prepare_heavy_layout()
    _check_volume_ready()
    _reload_volume("precompute-test")
    entries = _list_test_proposal_entries()
    names = [e["name"] for e in entries]
    print(f"precompute-test: allowlist {names} (count {len(names)})", flush=True)
    summary = {"total": len(names), "ok": 0, "cached": 0, "failed": 0, "results": {}}
    for name in names:
        ok_path = Path(f"{DATA_ROOT}/notes/test-proposal-{name}.json")
        if not force and ok_path.exists():
            status = "ok"
            print(f"precompute-test {name}: cached", flush=True)
            summary["cached"] += 1
        else:
            print(f"precompute-test {name}: running...", flush=True)
            out = _run_test_preview_cli(name, force=force)
            status = out.get("status", "error")
            print(f"precompute-test {name}: {status}", flush=True)
            if status == "ok":
                summary["ok"] += 1
            else:
                summary["failed"] += 1
        summary["results"][name] = status
    _reload_volume("precompute-test")
    try:
        volume.commit()
    except Exception as exc:  # pragma: no cover
        print(f"precompute-test final commit failed: {exc}", flush=True)
    print("precompute-test summary: " + json.dumps(summary), flush=True)
    return summary


def _run_heavy_from_light(proposal_id: int, force: bool = False) -> dict:
    if _daily_count() >= HEAVY_DAILY_CAP:
        return {"status": "limit",
                "message": "daily preview limit reached, cached notes still available"}
    try:
        result = preview_proposal_heavy.remote(proposal_id, force=force)
    except Exception as exc:
        print(f"heavy preview #{proposal_id} failed to start: {exc}", flush=True)
        return {"status": "error", "message": "preview service unavailable; try again shortly"}
    _reload_volume("light")
    if not isinstance(result, dict):
        return {"status": "error", "message": "preview failed"}
    return result


_INFLIGHT_LOCK = threading.Lock()
_INFLIGHT: set[int] = set()


def _spawn_heavy_from_light(proposal_id: int, force: bool) -> dict:
    """Start a heavy preview in the background and return immediately.

    Uses Modal's server-side spawn so the preview keeps running even if the
    light web container scales down before the preview finishes.
    """
    with _INFLIGHT_LOCK:
        if proposal_id in _INFLIGHT:
            return {"status": "running", "proposal_id": proposal_id, "retry_after": 30}
        if _daily_count() >= HEAVY_DAILY_CAP:
            return {"status": "limit",
                    "message": "daily preview limit reached, cached notes still available"}
        try:
            call = preview_proposal_heavy.spawn(proposal_id, force=force)
        except Exception as exc:
            print(f"heavy preview #{proposal_id} failed to start: {exc}", flush=True)
            return {"status": "error", "message": "preview service unavailable; try again shortly"}
        _INFLIGHT.add(proposal_id)

    def waiter() -> None:
        try:
            out = call.get()
            status = out.get("status") if isinstance(out, dict) else "error"
            print(f"preview bridge #{proposal_id}: {status}", flush=True)
        except Exception as exc:  # pragma: no cover - best effort logging
            print(f"preview bridge #{proposal_id} error: {exc}", flush=True)
        finally:
            _reload_volume("light")
            with _INFLIGHT_LOCK:
                _INFLIGHT.discard(proposal_id)

    threading.Thread(target=waiter, daemon=True).start()
    return {"status": "running", "proposal_id": proposal_id, "retry_after": 30}


class _PreviewBridge(http.server.BaseHTTPRequestHandler):
    def _send(self, status: int, payload: dict) -> None:
        raw = json.dumps(payload).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_POST(self) -> None:  # noqa: N802
        if self.path != "/preview":
            self._send(404, {"status": "error", "message": "not found"})
            return
        try:
            length = int(self.headers.get("Content-Length", "0") or "0")
        except ValueError:
            length = 0
        if length <= 0 or length > 4096:
            self._send(400, {"status": "error", "message": "bad request"})
            return
        try:
            req = json.loads(self.rfile.read(length))
            proposal_id = int(req.get("proposal_id", 0))
            force = bool(req.get("force", False))
        except Exception:
            self._send(400, {"status": "error", "message": "bad request"})
            return
        if proposal_id <= 0:
            self._send(400, {"status": "error", "message": "bad request"})
            return
        out = _spawn_heavy_from_light(proposal_id, force)
        self._send(200, out)

    def log_message(self, fmt: str, *args) -> None:
        print("preview bridge: " + (fmt % args), flush=True)


def _start_preview_bridge() -> None:
    server = http.server.ThreadingHTTPServer(("127.0.0.1", BRIDGE_PORT), _PreviewBridge)
    server.daemon_threads = True
    threading.Thread(target=server.serve_forever, daemon=True).start()


@app.function(
    image=image,
    volumes={DATA_ROOT: volume},
    cpu=0.125,
    memory=256,
    timeout=3600,
    max_containers=1,
    scaledown_window=30,
    env={
        "PATH": PATH_ENV,
        "HOME": "/root",
    },
)
@modal.concurrent(max_inputs=20)
@modal.web_server(PORT, startup_timeout=180)
def serve() -> None:
    """Serve the light public Go MCP/JSON HTTP server over Modal's endpoint."""
    Path(f"{DATA_ROOT}/notes").mkdir(parents=True, exist_ok=True)
    _reload_volume("light startup")
    _start_preview_bridge()
    env = os.environ.copy()
    env["PATH"] = PATH_ENV
    # No fork files are linked into this container. Go logs go to stdout/stderr
    # so they show in the Modal dashboard instead of a growing temp file.
    cmd = [
        f"{CONTAINER_REPO}/bin/foresight",
        "mcp",
        "-http",
        f"0.0.0.0:{PORT}",
        "-public",
        "-root",
        CONTAINER_REPO,
        "-notes-dir",
        f"{DATA_ROOT}/notes",
        "-preview-bridge",
        f"http://127.0.0.1:{BRIDGE_PORT}/preview",
    ]
    # @modal.web_server calls this function once during container startup and
    # then returns an ASGI proxy to the port. It must return after launching
    # the server; blocking here would hang every incoming request.
    subprocess.Popen(cmd, cwd=CONTAINER_REPO, env=env)

    def commit_loop() -> None:
        # Persist light-side negative cache entries and refresh the volume view.
        while True:
            time.sleep(20)
            try:
                volume.commit()
                volume.reload()
            except Exception as exc:  # pragma: no cover - best effort logging
                print(f"volume commit/reload failed: {exc}", flush=True)

    threading.Thread(target=commit_loop, daemon=True).start()


@app.local_entrypoint()
def main(cmd: str = "build") -> None:
    if cmd == "build":
        print(build_fork.remote())
    elif cmd == "precompute":
        print(json.dumps(precompute_notes.remote(), indent=2))
    elif cmd == "precompute-test":
        print(json.dumps(precompute_test_proposals.remote(), indent=2))
    else:
        raise SystemExit(f"unknown command {cmd!r}; use build, precompute or precompute-test (deploy with `modal deploy`)")
