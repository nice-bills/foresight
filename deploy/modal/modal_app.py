"""Hosted Foresight on Modal.

Two functions share one Modal Volume at /data:
  * build_fork - run ONCE: builds the Gno toolchain, inputs and slim mainnet
    fork base on the volume. Takes tens of minutes; run with
    `modal run deploy/modal/modal_app.py --cmd build`.
  * serve - the public web server: Go `foresight mcp -http :8080 -public`
    plus GET /api/proposals and GET /api/note/{id}. Notes are cached on the
    volume under /data/notes.

The container-safe code paths are selected with FORESIGHT_NO_SYSTEMD=1:
fork.sh/Go fork.Node launch fsnode as a child process instead of a systemd
unit, and the fork base copy uses --reflink=auto (falling back to a plain copy
on filesystems without reflinks).
"""

from __future__ import annotations

import os
import shutil
import subprocess
import threading
import time
from pathlib import Path

import modal

APP_NAME = "foresight-hosted"
VOLUME_NAME = "foresight-modal-data"
PORT = 8080
CONTAINER_REPO = "/app/foresight"
_HERE = Path(__file__).resolve()
# Locally this file is deploy/modal/modal_app.py inside the repo; in a Modal
# container it is mounted at /root/modal_app.py and the repo is /app/foresight.
REPO_ROOT = _HERE.parents[2] if len(_HERE.parents) > 2 else Path(CONTAINER_REPO)
DATA_ROOT = "/data"
PATH_ENV = "/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

app = modal.App(APP_NAME)
volume = modal.Volume.from_name(VOLUME_NAME, create_if_missing=True)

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


def _prepare_serve_layout() -> None:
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


@app.function(
    image=image,
    volumes={DATA_ROOT: volume},
    cpu=4,
    memory=8192,
    timeout=7200,
    max_containers=1,
    scaledown_window=5,
    retries=0,
    env={
        "PATH": PATH_ENV,
        "HOME": "/root",
        "GOPATH": "/root/go",
        "GOCACHE": "/root/.cache/go-build",
        "FORESIGHT_NO_SYSTEMD": "1",
        "FORESIGHT_NODE_LOG": "warn",
    },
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
    # serve container builds its own bin/foresight from the image and links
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
    timeout=3600,
    max_containers=1,
    scaledown_window=60,
    env={
        "PATH": PATH_ENV,
        "HOME": "/root",
        "FORESIGHT_NO_SYSTEMD": "1",
        "FORESIGHT_NODE_LOG": "warn",
    },
)
@modal.web_server(PORT, startup_timeout=180)
def serve() -> None:
    """Serve the public Go MCP/JSON HTTP server over Modal's web endpoint."""
    _prepare_serve_layout()
    _check_volume_ready()
    log_path = Path("/tmp/foresight-server.log")
    log_file = log_path.open("ab", buffering=0)
    env = os.environ.copy()
    env["FORESIGHT_NO_SYSTEMD"] = "1"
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
    ]
    # @modal.web_server calls this function once during container startup and
    # then returns an ASGI proxy to the port. It must return after launching
    # the server; blocking here would hang every incoming request.
    subprocess.Popen(cmd, cwd=CONTAINER_REPO, env=env, stdout=log_file, stderr=log_file)

    def commit_loop() -> None:
        # Keep newly cached proposal notes durable if the container is replaced.
        while True:
            time.sleep(60)
            try:
                volume.commit()
            except Exception as exc:  # pragma: no cover - best effort logging
                print(f"volume commit failed: {exc}", flush=True)

    threading.Thread(target=commit_loop, daemon=True).start()


@app.local_entrypoint()
def main(cmd: str = "build") -> None:
    if cmd == "build":
        print(build_fork.remote())
    else:
        raise SystemExit(f"unknown command {cmd!r}; use build (deploy with `modal deploy`)")
