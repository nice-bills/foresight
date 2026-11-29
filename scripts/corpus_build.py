#!/usr/bin/env python3
"""Build the GovDAO corpus from the gno.land mainnet tx-exports backups.

Input (read-only, gitignored):
    data/tx-exports/mainnet.gno.land/backup_*.jsonl   (437 files, ~233 MB)

Output (gitignored):
    data/corpus/govdao.jsonl    one line per GovDAO transaction
    data/corpus/summary.md      counts, proposal table, failure stats

The backups carry tx bodies only -- no result, no per-tx block height (only the
block range in the file name). Optional enrichment queries the public Gno
tx-indexer for exact heights, tx hashes and deliver_tx results, and caches the
raw answer in data/corpus/indexer_govdao.json so later runs work offline.

Usage:
    python3 scripts/corpus_build.py                 # stream files + enrich
    python3 scripts/corpus_build.py --no-enrich     # offline only
    python3 scripts/corpus_build.py --source DIR --out-dir DIR

Standard library only. Never writes outside data/ (gitignored).
"""

import argparse
import glob
import hashlib
import json
import os
import re
import sys
import time
import urllib.error
import urllib.request

GOVDAO_PREFIX = "gno.land/r/gov/dao"
INDEXER_URL = "https://indexer.gno.land/graphql/query"
DEFAULT_SOURCE = os.path.join("data", "tx-exports", "mainnet.gno.land")
DEFAULT_OUT_DIR = os.path.join("data", "corpus")

FILE_RE = re.compile(r"backup_(\d+)-(\d+)\.jsonl$")

# Calls that matter, matched against comment-stripped Go source.
RE_CREATE = re.compile(r"\b(?:[A-Za-z_][\w.]*\.)?(?:MustCreateProposal|CreateProposal)\s*\(")
RE_VOTE = re.compile(r"\b(?:[A-Za-z_][\w.]*\.)?(?:MustVoteOnProposalSimple|MustVoteOnProposal|VoteOnProposal)\s*\(")
RE_EXECUTE = re.compile(r"\b(?:[A-Za-z_][\w.]*\.)?ExecuteProposal\s*\(")
RE_REQUEST = re.compile(r"\b([A-Za-z_]\w*)\.(New\w*|Propose\w*)\s*\(")

VOTE_FUNCS = {"MustVoteOnProposalSimple", "MustVoteOnProposal", "VoteOnProposal"}
CREATE_FUNCS = {"MustCreateProposal", "CreateProposal"}


# --------------------------------------------------------------------------
# export parsing
# --------------------------------------------------------------------------


def parse_block_range(path):
    m = FILE_RE.search(os.path.basename(path))
    if not m:
        return None
    return int(m.group(1)), int(m.group(2))


def source_files(source_dir):
    files = []
    for path in glob.glob(os.path.join(source_dir, "backup_*.jsonl")):
        rng = parse_block_range(path)
        if rng:
            files.append((rng[0], rng[1], path))
    files.sort(key=lambda x: (x[0], x[1]))
    return files


def strip_comments(src):
    """Remove // comments and keep string literals intact."""
    out = []
    i, n, quote = 0, len(src), None
    while i < n:
        c = src[i]
        if quote:
            out.append(c)
            if c == "\\" and i + 1 < n:
                out.append(src[i + 1])
                i += 2
                continue
            if c == quote:
                quote = None
            i += 1
            continue
        if c in "\"`'":
            quote = c
            out.append(c)
            i += 1
            continue
        if c == "/" and i + 1 < n and src[i + 1] == "/":
            while i < n and src[i] != "\n":
                i += 1
            continue
        out.append(c)
        i += 1
    return "".join(out)


def run_body(msg):
    pkg = msg.get("package") or {}
    return "\n".join((f.get("body") or "") for f in pkg.get("files") or [])


def run_code(msg):
    """Comment-stripped source of a MsgRun, for call detection."""
    return strip_comments(run_body(msg))


def first_code_line(body):
    for line in strip_comments(body).splitlines():
        s = line.strip()
        if s:
            return s[:160]
    return None


# Comment lines that describe the *transaction*, not the proposal. They are
# still the first comment line, but a poor title, so we look past them.
ADVISORY_PREFIXES = (
    "warning",
    "no execute",
    "does not execute",
    "vote uses",
    "execution waits",
    "note:",
    "todo",
)


def proposal_title(msg):
    body = run_body(msg)
    skipping = False
    for line in body.splitlines():
        s = line.strip()
        if not s:
            continue
        if not s.startswith("//"):
            break  # header comments only; code starts here
        text = s.lstrip("/").strip()
        if not text:
            skipping = False  # bare "//" separates comment blocks
            continue
        if skipping:
            continue
        if text.lower().startswith(ADVISORY_PREFIXES):
            skipping = True
            continue
        return text[:200], "first_comment_line"
    code = run_code(msg)
    for m in RE_REQUEST.finditer(code):
        if m.group(1) in ("dao", "cross", "realm", "cur"):
            continue
        return "%s.%s" % (m.group(1), m.group(2)), "request_constructor"
    line = first_code_line(body)
    if line:
        return line, "first_code_line"
    pkg = msg.get("package") or {}
    files = pkg.get("files") or []
    if files:
        return files[0].get("name") or "(unnamed)", "file_name"
    return "(unknown)", "none"


def classify(msg):
    """Return (kind, actions, func, args) for a message, or None if not GovDAO."""
    mtype = msg.get("@type")
    if mtype == "/vm.m_call":
        pkg_path = msg.get("pkg_path") or ""
        func = msg.get("func") or ""
        if not pkg_path.startswith(GOVDAO_PREFIX):
            return None
        if func in VOTE_FUNCS:
            return "vote", ["vote"], func, msg.get("args") or []
        if func == "ExecuteProposal":
            return "execute", ["execute"], func, msg.get("args") or []
        if func in CREATE_FUNCS:
            return "proposal_create", ["create"], func, msg.get("args") or []
        return "govdao_call", [], func, msg.get("args") or []
    if mtype == "/vm.m_run":
        body = run_body(msg)
        if GOVDAO_PREFIX not in body:
            return None
        code = strip_comments(body)
        actions = []
        if RE_CREATE.search(code):
            actions.append("create")
        if RE_VOTE.search(code):
            actions.append("vote")
        if RE_EXECUTE.search(code):
            actions.append("execute")
        if not actions:
            return "govdao_other", [], None, None
        kind = actions[0] if len(actions) == 1 else "proposal_create"
        return kind, actions, None, None
    if mtype == "/vm.m_addpkg":
        pkg = msg.get("package") or {}
        path = pkg.get("path") or ""
        if not path.startswith(GOVDAO_PREFIX):
            return None
        return "govdao_deploy", ["deploy"], None, None
    if mtype in ("/vm.m_enable_pkg", "/vm.m_reject_pkg"):
        path = msg.get("pkg_path") or ""
        if not path.startswith(GOVDAO_PREFIX):
            return None
        return "govdao_deploy", ["deploy"], None, None
    return None


def signer_of(msg):
    return msg.get("caller") or msg.get("creator") or msg.get("approver") or msg.get("sender")


# --------------------------------------------------------------------------
# indexer enrichment (exact height, hash, result)
# --------------------------------------------------------------------------


class RateLimiter:
    def __init__(self, max_rps=5.0):
        self.min_interval = 1.0 / max_rps if max_rps > 0 else 0.0
        self.last = 0.0

    def wait(self):
        if not self.min_interval:
            return
        delta = time.monotonic() - self.last
        if delta < self.min_interval:
            time.sleep(self.min_interval - delta)
        self.last = time.monotonic()


INDEXER_QUERY = """
{
  getTransactions(
    where: {
      _or: [
        { messages: { value: { MsgCall: { pkg_path: { eq: "%(prefix)s" } } } } },
        { messages: { value: { MsgRun: { package: { files: { body: { like: "%(prefix)s" } } } } } } },
        { messages: { value: { MsgAddPackage: { package: { path: { like: "%(prefix)s" } } } } } }
      ],
      block_height: { %(height_filter)s }
    },
    order: { heightAndIndex: ASC },
    limit: %(limit)d
  ) {
    block_height
    index
    hash
    success
    messages {
      typeUrl
      value {
        __typename
        ... on MsgCall { caller pkg_path func args }
        ... on MsgRun { caller package { name path files { name body } } }
        ... on MsgAddPackage { creator package { name path files { name body } } }
      }
    }
    response { error log }
  }
}
"""


def gql(url, query, limiter):
    limiter.wait()
    req = urllib.request.Request(
        url,
        data=json.dumps({"query": query}).encode(),
        headers={"Content-Type": "application/json", "User-Agent": "foresight-corpus/1.0"},
    )
    with urllib.request.urlopen(req, timeout=90) as resp:
        body = json.load(resp)
    if "errors" in body:
        raise RuntimeError("graphql error: %s" % json.dumps(body["errors"])[:500])
    return body["data"]


def fetch_indexer_govdao(limiter, url=INDEXER_URL, limit=100):
    """Every indexer tx with a GovDAO message, split into (genesis, rest).

    Genesis (height 0) holds the r/gov/dao realm deploys and the GovDAO
    bootstrap MsgRun -- none of which are in the tx-exports backup, which
    starts at block 1.
    """
    genesis = gql(url, INDEXER_QUERY % {
        "prefix": GOVDAO_PREFIX, "height_filter": "eq: 0", "limit": limit}, limiter)["getTransactions"] or []
    out = []
    height = 0
    while True:
        query = INDEXER_QUERY % {
            "prefix": GOVDAO_PREFIX, "height_filter": "gt: %d" % height, "limit": limit}
        txs = gql(url, query, limiter)["getTransactions"] or []
        if not txs:
            break
        out.extend(txs)
        top = max(t["block_height"] for t in txs)
        if top <= height:  # safety: never loop on a stuck cursor
            break
        height = top
        if len(txs) < limit:
            break

    # The indexer's `like` filter also matches txs whose messages it cannot
    # decode (they come back as UnexpectedMessage); drop anything without a
    # real GovDAO message.
    def keep(txs):
        return [tx for tx in txs
                if any(is_govdao_indexer_msg(m.get("value") or {}) for m in tx.get("messages") or [])]

    return keep(genesis), keep(out)


def is_govdao_indexer_msg(value):
    kind = value.get("__typename")
    if kind == "MsgCall":
        return (value.get("pkg_path") or "").startswith(GOVDAO_PREFIX)
    if kind == "MsgRun":
        pkg = value.get("package") or {}
        body = "\n".join((f.get("body") or "") for f in pkg.get("files") or [])
        return GOVDAO_PREFIX in body
    if kind == "MsgAddPackage":
        return ((value.get("package") or {}).get("path") or "").startswith(GOVDAO_PREFIX)
    return False


def match_key(record):
    """Stable identity of a GovDAO message, shared by export and indexer."""
    msg = record["msg"]
    if record["msg_type"] == "/vm.m_call":
        return (
            "call",
            msg.get("caller"),
            msg.get("pkg_path"),
            msg.get("func"),
            tuple(msg.get("args") or []),
        )
    if record["msg_type"] == "/vm.m_run":
        return ("run", msg.get("caller"), run_body_hash(msg))
    if record["msg_type"] == "/vm.m_addpkg":
        return ("addpkg", msg.get("creator"), (msg.get("package") or {}).get("path"))
    return ("other", signer_of(msg), json.dumps(msg, sort_keys=True))


def run_body_hash(msg):
    pkg = msg.get("package") or {}
    h = hashlib.sha256()
    for f in pkg.get("files") or []:
        h.update((f.get("name") or "").encode())
        h.update(b"\x00")
        h.update((f.get("body") or "").encode())
        h.update(b"\x00")
    return h.hexdigest()


def indexer_key(tx, value):
    kind = value.get("__typename")
    if kind == "MsgCall":
        return ("call", value.get("caller"), value.get("pkg_path"), value.get("func"), tuple(value.get("args") or []))
    if kind == "MsgRun":
        return ("run", value.get("caller"), run_body_hash(value))
    if kind == "MsgAddPackage":
        return ("addpkg", value.get("creator"), (value.get("package") or {}).get("path"))
    return None


def enrich(records, indexer_txs, warn=print):
    """Attach height/hash/result by matching each record to an indexer tx."""
    buckets = {}
    for tx in indexer_txs:
        for m in tx.get("messages") or []:
            key = indexer_key(tx, m.get("value") or {})
            if key is None:
                continue
            buckets.setdefault(key, []).append(tx)
    for bucket in buckets.values():
        bucket.sort(key=lambda t: (t.get("block_height") or 0, t.get("index") or 0))

    matched = 0
    for rec in records:
        bucket = buckets.get(match_key(rec))
        if not bucket:
            continue
        start, end = rec["block_range"]
        chosen = None
        for tx in bucket:
            h = tx.get("block_height")
            if h is not None and start <= h <= end:
                chosen = tx
                break
        if chosen is None:
            chosen = bucket[0]
        bucket.remove(chosen)
        resp = chosen.get("response") or {}
        rec["height"] = chosen.get("block_height")
        rec["height_source"] = "indexer"
        rec["tx_hash"] = chosen.get("hash")
        rec["index"] = chosen.get("index")
        rec["result"] = {
            "success": chosen.get("success"),
            "error": resp.get("error") or "",
            "log": resp.get("log") or "",
        }
        matched += 1
    if matched < len(records):
        warn("enrichment matched %d/%d govdao txs" % (matched, len(records)))
    return matched


# --------------------------------------------------------------------------
# summary
# --------------------------------------------------------------------------


def load_failed(path):
    if not os.path.exists(path):
        return None
    rows = []
    with open(path, "r", encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if line:
                try:
                    rows.append(json.loads(line))
                except json.JSONDecodeError:
                    pass
    return rows


def failed_stats(rows, total_txs):
    by_func = {}
    for row in rows:
        for msg in row.get("messages") or []:
            key = msg.get("pkg_path") or msg.get("type") or "?"
            if msg.get("func"):
                key = "%s.%s" % (key, msg["func"])
            by_func[key] = by_func.get(key, 0) + 1
    top = sorted(by_func.items(), key=lambda kv: -kv[1])[:10]
    return {"count": len(rows), "total": total_txs, "top": top}


def referenced_pids(records):
    """Proposal ids named literally in Vote*/ExecuteProposal call args."""
    refs = set()
    for rec in records:
        if rec["func"] in VOTE_FUNCS or rec["func"] == "ExecuteProposal":
            for arg in rec["args"] or []:
                if isinstance(arg, str) and arg.isdigit():
                    refs.add(int(arg))
                    break
    return refs


def write_summary(path, records, stats, failed, matched, args):
    proposals = [r for r in records if "create" in r["actions"]]
    votes = [r for r in records if "vote" in r["actions"]]
    executions = [r for r in records if "execute" in r["actions"]]

    # Proposal ids: GovDAO hands out sequential ids on mainnet (fresh DAO).
    pid = 0
    for rec in proposals:
        pid += 1
        rec["proposal_ids"] = [pid]

    def fmt_h(rec):
        if rec.get("height") is not None:
            return str(rec["height"])
        lo, hi = rec["block_range"]
        return "%d–%d*" % (lo, hi)

    def fmt_result(rec):
        res = rec.get("result")
        if not res:
            return "?"
        return "ok" if res.get("success") else "**failed**: " + (res.get("error") or "error")

    lines = []
    lines.append("# GovDAO corpus (gno.land mainnet)")
    lines.append("")
    lines.append("Generated by `scripts/corpus_build.py`. Do not edit by hand.")
    lines.append("")
    lines.append("## Source")
    lines.append("")
    lines.append("- tx-exports: `%s` — %d backup files covering blocks %d–%d, %d tx lines, %d malformed"
                 % (args.source, stats["files"], stats["first_height"], stats["last_height"],
                    stats["lines"], stats["malformed"]))
    if matched:
        lines.append("- enrichment: %d/%d GovDAO txs matched against the Gno tx-indexer (%s)"
                     % (matched, len(records), args.indexer_url))
    else:
        lines.append("- enrichment: none (`--no-enrich`), heights are block ranges from the file names")
    lines.append("")
    lines.append("## Counts")
    lines.append("")
    lines.append("| metric | count |")
    lines.append("| --- | ---: |")
    lines.append("| GovDAO transactions | %d |" % len(records))
    lines.append("| proposals created | %d |" % len(proposals))
    lines.append("| txs with a vote action | %d |" % len(votes))
    lines.append("| txs with an execute action | %d |" % len(executions))
    for mtype, n in sorted(stats["msg_types"].items()):
        lines.append("| `%s` messages | %d |" % (mtype, n))
    if failed:
        lines.append("| failed txs in whole history | %d |" % failed["count"])
        if failed["total"]:
            lines.append("| failure rate | %.3f%% |" % (100.0 * failed["count"] / failed["total"]))
    lines.append("")
    refs = referenced_pids(records)
    if refs:
        ok = max(refs) <= len(proposals)
        lines.append("Proposal ids are assigned in creation order (mainnet's GovDAO starts empty). "
                     "Votes/executions reference %d distinct ids (1–%d)%s."
                     % (len(refs), max(refs), "" if ok else " — **inconsistent with %d creations**" % len(proposals)))
        lines.append("")
    lines.append("## Proposals")
    lines.append("")
    lines.append("| # | height | creator | title | actions | result |")
    lines.append("| ---: | ---: | --- | --- | --- | --- |")
    for rec in proposals:
        title = (rec.get("title") or proposal_title(rec["msg"])[0]).replace("|", "\\|")
        lines.append(
            "| %d | %s | `%s` | %s | %s | %s |"
            % (
                rec["proposal_ids"][0],
                fmt_h(rec),
                rec["signer"] or "?",
                title,
                "+".join(rec["actions"]),
                fmt_result(rec),
            )
        )
    lines.append("")
    if any(r.get("height") is None for r in records):
        lines.append("`*` = exact height unknown; the number is the block range of the backup file "
                     "(the export has no per-tx height).")
        lines.append("")
    lines.append("## Votes and executions")
    lines.append("")
    lines.append("| height | signer | kind | func | args | result |")
    lines.append("| ---: | --- | --- | --- | --- | --- |")
    for rec in records:
        if "create" in rec["actions"] and len(rec["actions"]) == 1:
            continue
        lines.append(
            "| %s | `%s` | %s | %s | `%s` | %s |"
            % (
                fmt_h(rec),
                rec["signer"] or "?",
                rec["kind"],
                rec["func"] or "-",
                json.dumps(rec["args"]) if rec["args"] is not None else "-",
                fmt_result(rec),
            )
        )
    lines.append("")
    lines.append("## Failed transactions")
    lines.append("")
    if failed is None:
        lines.append("Not built. Run `python3 scripts/failed_txs.py` (needs the public indexer).")
        lines.append("")
        lines.append("The tx-exports backups contain failed txs as bodies but no results, so they "
                     "cannot answer this question on their own.")
    else:
        lines.append("%d failed txs out of %d (%.3f%%), from `data/corpus/failed.jsonl`."
                     % (failed["count"], failed["total"],
                        100.0 * failed["count"] / failed["total"] if failed["total"] else 0.0))
        lines.append("")
        lines.append("| pkg.func | failed txs |")
        lines.append("| --- | ---: |")
        for key, n in failed["top"]:
            lines.append("| `%s` | %d |" % (key, n))
    lines.append("")
    with open(path, "w", encoding="utf-8") as fh:
        fh.write("\n".join(lines))


# --------------------------------------------------------------------------
# main
# --------------------------------------------------------------------------


def main(argv=None):
    ap = argparse.ArgumentParser(description="Build the GovDAO corpus from tx-exports")
    ap.add_argument("--source", default=DEFAULT_SOURCE, help="mainnet.gno.land dir (default: %(default)s)")
    ap.add_argument("--out-dir", default=DEFAULT_OUT_DIR, help="output dir (default: %(default)s)")
    ap.add_argument("--indexer-url", default=INDEXER_URL)
    ap.add_argument("--enrich", dest="enrich", action="store_true", default=True,
                    help="fetch exact heights/results from the indexer (default)")
    ap.add_argument("--no-enrich", dest="enrich", action="store_false")
    ap.add_argument("--refresh-enrichment", action="store_true",
                    help="ignore data/corpus/indexer_govdao.json and refetch")
    ap.add_argument("--rps", type=float, default=5.0)
    args = ap.parse_args(argv)

    if not os.path.isdir(args.source):
        raise SystemExit("source dir not found: %s\nrun: git clone --filter=blob:none --sparse "
                         "https://github.com/gnolang/tx-exports data/tx-exports && "
                         "git -C data/tx-exports sparse-checkout set mainnet.gno.land extractor" % args.source)

    os.makedirs(args.out_dir, exist_ok=True)
    out_jsonl = os.path.join(args.out_dir, "govdao.jsonl")
    out_md = os.path.join(args.out_dir, "summary.md")
    cache = os.path.join(args.out_dir, "indexer_govdao.json")

    stats = {"files": 0, "lines": 0, "txs": 0, "malformed": 0,
             "first_height": None, "last_height": None, "msg_types": {}}
    records = []

    def collect():
        seq = 0
        for start, end, path in source_files(args.source):
            stats["files"] += 1
            if stats["first_height"] is None:
                stats["first_height"] = start
            stats["last_height"] = end
            with open(path, "r", encoding="utf-8", errors="replace") as fh:
                for lineno, line in enumerate(fh, 1):
                    line = line.strip()
                    if not line:
                        continue
                    stats["lines"] += 1
                    if GOVDAO_PREFIX not in line:
                        continue
                    try:
                        obj = json.loads(line)
                    except json.JSONDecodeError:
                        stats["malformed"] += 1
                        continue
                    tx = obj.get("tx") or {}
                    msgs = tx.get("msg") or []
                    hits = [(m, classify(m)) for m in msgs]
                    hits = [(m, h) for m, h in hits if h]
                    if not hits:
                        continue
                    stats["txs"] += 1
                    meta = obj.get("metadata") or {}
                    for msg, (kind, actions, func, cargs) in hits:
                        seq += 1
                        mtype = msg.get("@type")
                        stats["msg_types"][mtype] = stats["msg_types"].get(mtype, 0) + 1
                        records.append({
                            "seq": seq,
                            "kind": kind,
                            "actions": actions,
                            "proposal_ids": [],
                            "title": proposal_title(msg)[0] if "create" in actions else None,
                            "title_source": proposal_title(msg)[1] if "create" in actions else None,
                            "height": None,
                            "height_source": "unknown",
                            "block_range": [start, end],
                            "tx_hash": None,
                            "file": os.path.relpath(path, os.path.dirname(args.source.rstrip("/"))),
                            "line": lineno,
                            "timestamp": meta.get("timestamp"),
                            "memo": tx.get("memo") or "",
                            "fee": (tx.get("fee") or {}).get("gas_fee"),
                            "gas_wanted": (tx.get("fee") or {}).get("gas_wanted"),
                            "msg_type": mtype,
                            "signer": signer_of(msg),
                            "func": func,
                            "args": cargs,
                            "msg": msg,
                            "tx_msgs": msgs,
                            "result": None,
                        })

    t0 = time.time()
    collect()
    print("scanned %d files, %d tx lines in %.1fs -> %d GovDAO txs"
          % (stats["files"], stats["lines"], time.time() - t0, len(records)))

    matched = 0
    if args.enrich:
        indexer_txs = None
        if os.path.exists(cache) and not args.refresh_enrichment:
            try:
                with open(cache, "r", encoding="utf-8") as fh:
                    indexer_txs = json.load(fh)
                print("enrichment: using cache %s (%d txs)" % (cache, len(indexer_txs)))
            except (json.JSONDecodeError, OSError):
                indexer_txs = None
        if indexer_txs is None:
            try:
                indexer_txs = fetch_indexer_govdao(RateLimiter(args.rps), url=args.indexer_url)
                with open(cache, "w", encoding="utf-8") as fh:
                    json.dump(indexer_txs, fh)
                print("enrichment: fetched %d txs from indexer" % len(indexer_txs))
            except (urllib.error.URLError, RuntimeError, OSError) as exc:
                print("enrichment skipped (indexer unavailable: %s)" % exc, file=sys.stderr)
                indexer_txs = None
        if indexer_txs is not None:
            matched = enrich(records, indexer_txs)

    # Proposal ids in chain order (mainnet's GovDAO starts empty, ids are 1..N).
    pid = 0
    for rec in records:
        if "create" in rec["actions"]:
            pid += 1
            rec["proposal_ids"] = [pid]

    with open(out_jsonl, "w", encoding="utf-8") as fh:
        for rec in records:
            fh.write(json.dumps(rec, ensure_ascii=False) + "\n")
    print("wrote %s (%d lines)" % (out_jsonl, len(records)))

    failed = load_failed(os.path.join(args.out_dir, "failed.jsonl"))
    fstats = failed_stats(failed, stats["lines"]) if failed is not None else None
    write_summary(out_md, records, stats, fstats, matched, args)
    print("wrote %s" % out_md)
    return 0


if __name__ == "__main__":
    sys.exit(main())
