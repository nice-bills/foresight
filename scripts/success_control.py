#!/usr/bin/env python3
"""Build a success-control corpus of gno.land mainnet transactions.

Why this exists
---------------
`data/corpus/failed.jsonl` is every mainnet transaction that failed. A
predictor that always says "fail" scores 100% on it, so the old backtest could
not support a "Foresight knows when a transaction will fail" claim. This script
samples *successful* mainnet transactions from the same populations, so the
scorer can report a confusion matrix with a false-alarm rate.

Sampling
--------
Each failed transaction is put in a stratum of (message-type tuple, first
realm). For every stratum this script asks the public tx-indexer for successful
transactions of the same shape, in the same height range as the failed corpus
(so the time spread matches), split into equal height bands. The per-stratum
target is proportional to the failed stratum, with a floor of 2 and a cap of
200 (the largest failed stratum has 232 rows), and the total is topped up to
`--target` (default 700). The cap is high enough not to truncate the largest
stratum's share; sparse strata still cannot fill theirs.

Limits, stated so the corpus is read honestly:

  * one indexer page (at most 100 rows) per (stratum, band) is used, so when a
    stratum has more than 100 successes in a band the sample is uniform over
    the first 100 in height order, not over the whole band;
  * the indexer is the only source: it omits signatures, but the tx-exports
    carry the signed body and `foresight predict` locates it by
    (height, index), exactly as it does for failed.jsonl;
  * `MsgRun` / `MsgAddPackage` are code-bearing and `foresight predict` skips
    them. They are sampled anyway when the failed stratum contains them, so the
    skip shows up in the report instead of being hidden.

Usage
-----
    python3 scripts/success_control.py                 # all strata, ~700 txs
    python3 scripts/success_control.py --target 50     # smoke test
    python3 scripts/success_control.py --limit-strata 3 --target 20

Output (gitignored, like the rest of data/):
    data/corpus/succeeded.jsonl        same schema as failed.jsonl + `control`
    data/corpus/succeeded.summary.md   coverage per stratum

Standard library only. Read-only, at most ~5 requests/second.
"""

import argparse
import collections
import json
import os
import random
import socket
import sys
import time
import urllib.error
import urllib.request

INDEXER_URL = "https://indexer.gno.land/graphql/query"
DEFAULT_FAILED = os.path.join("data", "corpus", "failed.jsonl")
DEFAULT_OUT = os.path.join("data", "corpus", "succeeded.jsonl")

MESSAGE_FRAGMENTS = """
    typeUrl
    route
    value {
      __typename
      ... on MsgCall { caller send pkg_path func args }
      ... on MsgRun { caller send package { name path files { name body } } }
      ... on MsgAddPackage { creator deposit package { name path files { name body } } }
      ... on MsgEnablePackage { approver pkg_path pkg_hash pkg_height }
      ... on MsgRejectPackage { sender pkg_path }
      ... on BankMsgSend { from_address to_address amount }
    }
"""

# A GraphQL filter selecting one message shape. The indexer has no generic
# "messages.count" filter, so the type is the filter and the exact tuple is
# checked after the response.
REALM_CALL_FILTER = 'messages: { value: { MsgCall: { pkg_path: { eq: "%s" } } } }'
ANY_ADD_PKG_FILTER = "messages: { value: { MsgAddPackage: {} } }"
ANY_SEND_FILTER = "messages: { value: { BankMsgSend: {} } }"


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


def prefer_ipv4():
    """Resolve A records first.

    The public indexer is dual-stack and this machine's IPv6 route can
    black-hole: every urllib request then sits in SYN-SENT until the connect
    timeout, which turns a 5-minute build into an hour. IPv4 first is a
    transport preference, not a data change. If a host has no A record the
    original resolution order is kept.
    """
    original = socket.getaddrinfo

    def resolve(host, port, family=0, type=0, proto=0, flags=0):
        res = original(host, port, family, type, proto, flags)
        v4 = [r for r in res if r[0] == socket.AF_INET]
        return v4 or res

    socket.getaddrinfo = resolve


def http_json(url, payload, timeout=90):
    req = urllib.request.Request(
        url,
        data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json", "User-Agent": "foresight-corpus/1.0"},
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.load(resp)


def gql(url, query, limiter, attempts=5):
    """One GraphQL read, retried on transport errors.

    Public endpoints reset connections under load. A reset is not an answer:
    retry with backoff instead of losing the run (the first full build died
    this way on stratum 4).
    """
    last = None
    for attempt in range(attempts):
        limiter.wait()
        try:
            body = http_json(url, {"query": query})
            if "errors" in body:
                raise RuntimeError("graphql error: %s" % json.dumps(body["errors"])[:800])
            return body["data"]
        except RuntimeError:
            raise
        except urllib.error.HTTPError as exc:
            if exc.code < 500 and exc.code != 429:
                raise
            last = exc
        except (urllib.error.URLError, OSError) as exc:  # reset, timeout, DNS
            last = exc
        time.sleep(min(20.0, 1.5 * (2 ** attempt)))
    raise RuntimeError("indexer unreachable after %d attempts: %s" % (attempts, last))


def load_jsonl(path):
    rows = []
    with open(path, "r", encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if line:
                rows.append(json.loads(line))
    return rows


# --------------------------------------------------------------------------
# strata
# --------------------------------------------------------------------------


def msg_type(msg):
    return msg.get("type") or msg.get("type_url") or "?"


def type_tuple(rec):
    msgs = rec.get("messages") or []
    return tuple(msg_type(m) for m in msgs) or ("?",)


def realm_of(rec):
    for msg in rec.get("messages") or []:
        if msg.get("pkg_path"):
            return msg["pkg_path"]
        pkg = msg.get("package") or {}
        if pkg.get("path"):
            return pkg["path"]
    return None


def stratum_of(rec):
    return (type_tuple(rec), realm_of(rec))


def stratum_label(key):
    types, realm = key
    return "%s|%s" % ("+".join(types), realm or "-")


def allocate(counts, target, cap):
    """Per-stratum sample sizes: proportional, floor 2, cap, total ~target."""
    total = sum(counts.values())
    if total == 0:
        return {}
    alloc = {k: max(2, min(cap, int(round(n / total * target)))) for k, n in counts.items()}
    keys_by_size = [k for k, _ in sorted(counts.items(), key=lambda kv: (-kv[1], kv[0]))]
    while sum(alloc.values()) < target:
        progressed = False
        for k in keys_by_size:
            if sum(alloc.values()) >= target:
                break
            if alloc[k] < cap:
                alloc[k] += 1
                progressed = True
        if not progressed:
            break
    while sum(alloc.values()) > target:
        progressed = False
        for k in reversed(keys_by_size):
            if sum(alloc.values()) <= target:
                break
            if alloc[k] > 2:
                alloc[k] -= 1
                progressed = True
        if not progressed:
            break
    return alloc


def bands_for(lo, hi, count):
    count = max(1, count)
    span = hi - lo + 1
    edges = [lo + (span * i) // count for i in range(count + 1)]
    edges[-1] = hi + 1
    return [(edges[i], edges[i + 1]) for i in range(count)]


def spread(need, bands):
    """Give each of the `bands` height bands a share of `need`, spread evenly."""
    if need <= 0:
        return []
    if need <= bands:
        if need == 1:
            return [bands // 2]
        return sorted({int(round(i * (bands - 1) / (need - 1))) for i in range(need)})
    out = []
    for b in range(bands):
        out.extend([b] * (need // bands))
    for b in range(need % bands):
        out.append(b)
    return sorted(out)


# --------------------------------------------------------------------------
# indexer
# --------------------------------------------------------------------------


def select_filter(key):
    types, realm = key
    if "BankMsgSend" in types:
        return ANY_SEND_FILTER
    if "MsgCall" in types and realm:
        return REALM_CALL_FILTER % realm.replace('"', '\\"')
    if "MsgAddPackage" in types:
        return ANY_ADD_PKG_FILTER
    return None


def indexer_query(where, limiter, url, limit):
    query = """
    {
      getTransactions(
        where: { success: { eq: true }, %s },
        order: { heightAndIndex: ASC },
        limit: %d
      ) {
        index
        hash
        success
        block_height
        gas_wanted
        gas_used
        memo
        messages { %s }
        response { log error info data }
      }
    }
    """ % (where, limit, MESSAGE_FRAGMENTS)
    return gql(url, query, limiter)["getTransactions"] or []


def decode_messages(messages):
    """Flatten indexer messages (same shape as scripts/failed_txs.py)."""
    out = []
    for msg in messages or []:
        value = msg.get("value") or {}
        kind = value.get("__typename")
        entry = {"type": kind, "type_url": msg.get("typeUrl"), "route": msg.get("route")}
        if kind == "MsgCall":
            entry.update(caller=value.get("caller"), pkg_path=value.get("pkg_path"),
                         func=value.get("func"), args=value.get("args"), send=value.get("send"))
        elif kind == "MsgRun":
            entry.update(caller=value.get("caller"), send=value.get("send"), package=value.get("package"))
        elif kind == "MsgAddPackage":
            entry.update(creator=value.get("creator"), deposit=value.get("deposit"), package=value.get("package"))
        elif kind == "MsgEnablePackage":
            entry.update(approver=value.get("approver"), pkg_path=value.get("pkg_path"),
                         pkg_hash=value.get("pkg_hash"), pkg_height=value.get("pkg_height"))
        elif kind == "MsgRejectPackage":
            entry.update(sender=value.get("sender"), pkg_path=value.get("pkg_path"))
        elif kind == "BankMsgSend":
            entry.update(from_address=value.get("from_address"), to_address=value.get("to_address"),
                         amount=value.get("amount"))
        out.append(entry)
    return out


def record_from_indexer(tx):
    response = tx.get("response") or {}
    return {
        "source": "indexer",
        "height": tx.get("block_height"),
        "index": tx.get("index"),
        "hash": tx.get("hash"),
        "success": tx.get("success"),
        "gas_wanted": tx.get("gas_wanted"),
        "gas_used": tx.get("gas_used"),
        "memo": tx.get("memo"),
        "error": response.get("error") or "",
        "log": response.get("log") or "",
        "messages": decode_messages(tx.get("messages")),
    }


def matches(rec, key, lo, hi):
    if not rec.get("success"):
        return False
    h = rec.get("height")
    if h is None or not (lo <= h < hi):
        return False
    return stratum_of(rec) == key


# --------------------------------------------------------------------------
# main
# --------------------------------------------------------------------------


def main(argv=None):
    ap = argparse.ArgumentParser(description="Sample a success-control corpus from mainnet")
    ap.add_argument("--failed", default=DEFAULT_FAILED, help="failed corpus to mirror (default: %(default)s)")
    ap.add_argument("--out", default=DEFAULT_OUT, help="output JSONL (default: %(default)s)")
    ap.add_argument("--indexer-url", default=INDEXER_URL)
    ap.add_argument("--target", type=int, default=700, help="approx. total sample size")
    ap.add_argument("--bands", type=int, default=8, help="height bands used to spread the sample")
    ap.add_argument("--cap", type=int, default=200, help="max sample from one stratum")
    ap.add_argument("--limit-strata", type=int, default=0, help="only the N largest strata (smoke tests)")
    ap.add_argument("--page", type=int, default=100, help="indexer rows per (stratum, band)")
    ap.add_argument("--seed", type=int, default=1)
    ap.add_argument("--rps", type=float, default=5.0)
    args = ap.parse_args(argv)
    prefer_ipv4()

    if not os.path.exists(args.failed):
        raise SystemExit("failed corpus not found: %s (run scripts/failed_txs.py first)" % args.failed)
    failed = load_jsonl(args.failed)
    if not failed:
        raise SystemExit("failed corpus is empty: %s" % args.failed)
    heights = [r.get("height") for r in failed if r.get("height")]
    lo, hi = min(heights), max(heights)
    print("failed corpus: %d txs, heights %d-%d" % (len(failed), lo, hi), flush=True)

    counts = collections.Counter(stratum_of(r) for r in failed)
    order = [k for k, _ in sorted(counts.items(), key=lambda kv: (-kv[1], stratum_label(kv[0])))]
    if args.limit_strata:
        order = order[: args.limit_strata]
        counts = {k: counts[k] for k in order}
    alloc = allocate(counts, args.target, args.cap)
    bands = bands_for(lo, hi, args.bands)
    print("strata: %d, target %d, bands %d" % (len(order), sum(alloc.values()), len(bands)), flush=True)

    limiter = RateLimiter(args.rps)
    rng = random.Random(args.seed)
    seen = set()
    picked = []
    coverage = []
    for key in order:
        need = alloc.get(key, 0)
        types, _ = key
        filt = select_filter(key)
        got = []
        attempted = 0
        if filt is not None and need > 0:
            # spread() returns one band index per desired sample; group so each
            # band is queried once and takes its share.
            per_band = collections.Counter(spread(need, len(bands)))
            for b in sorted(per_band):
                take = per_band[b]
                blo, bhi = bands[b]
                where = "block_height: { gt: %d, lt: %d }, %s" % (blo - 1, bhi, filt)
                attempted += 1
                try:
                    txs = indexer_query(where, limiter, args.indexer_url, args.page)
                except (urllib.error.URLError, RuntimeError) as exc:
                    print("  %s band %d: indexer error: %s" % (stratum_label(key), b, exc), file=sys.stderr)
                    continue
                pool = []
                for tx in txs:
                    rec = record_from_indexer(tx)
                    if not matches(rec, key, blo, bhi):
                        continue
                    ident = (rec["height"], rec["index"], rec["hash"])
                    if ident in seen:
                        continue
                    pool.append(rec)
                if len(pool) > take:
                    pool = rng.sample(pool, take)
                else:
                    pool = pool[:take]
                for rec in pool:
                    ident = (rec["height"], rec["index"], rec["hash"])
                    if ident in seen:
                        continue
                    seen.add(ident)
                    rec["control"] = "success"
                    rec["stratum"] = stratum_label(key)
                    got.append(rec)
                if len(got) >= need:
                    break
        picked.extend(got)
        coverage.append((key, counts.get(key, 0), need, len(got), attempted))
        print("  %-70s failed %4d  target %2d  got %2d" % (stratum_label(key)[:70], counts.get(key, 0), need, len(got)), flush=True)

    picked.sort(key=lambda r: (r.get("height") or 0, r.get("index") or 0))
    os.makedirs(os.path.dirname(os.path.abspath(args.out)), exist_ok=True)
    with open(args.out, "w", encoding="utf-8") as fh:
        for rec in picked:
            fh.write(json.dumps(rec, ensure_ascii=False) + "\n")

    summary = os.path.splitext(args.out)[0] + ".summary.md"
    write_summary(summary, failed, picked, coverage, lo, hi, args)
    print("wrote %s (%d txs) and %s" % (args.out, len(picked), summary), flush=True)
    return 0


def write_summary(path, failed, picked, coverage, lo, hi, args):
    by_stratum = collections.Counter(r.get("stratum") for r in picked)
    types = collections.Counter(r.get("control") for r in picked)
    lines = []
    lines.append("# Success-control corpus")
    lines.append("")
    lines.append("Generated by `scripts/success_control.py`. Do not edit by hand.")
    lines.append("")
    lines.append("A stratified sample of **successful** gno.land mainnet transactions, mirroring")
    lines.append("`%s` (%d failed txs, heights %d-%d). Successful transactions are what give the"
                 % (args.failed, len(failed), lo, hi))
    lines.append("backtest a false-alarm rate; without them \"always say fail\" scores 100%.")
    lines.append("")
    lines.append("| | |")
    lines.append("|---|---|")
    lines.append("| sample | %d successful txs |" % len(picked))
    lines.append("| target | %d |" % args.target)
    lines.append("| height bands | %d |" % args.bands)
    lines.append("| selection | %s |" % ", ".join("%s=%d" % kv for kv in sorted(types.items())))
    lines.append("")
    lines.append("## Coverage per stratum")
    lines.append("")
    lines.append("A stratum is `message-type tuple | first realm`. `failed` is how many failed")
    lines.append("transactions mainnet has in the stratum; `target`/`got` are this sample.")
    lines.append("")
    lines.append("| stratum | failed | target | got |")
    lines.append("|---|---:|---:|---:|")
    for key, n, want, got, _ in coverage:
        lines.append("| `%s` | %d | %d | %d |" % (stratum_label(key), n, want, got))
    lines.append("")
    lines.append("## Sampling limits")
    lines.append("")
    lines.append("- One indexer page (at most %d rows) per (stratum, height band). When a band has" % args.page)
    lines.append("  more successes than that, the sample is uniform over the first page in height")
    lines.append("  order, not over the whole band.")
    lines.append("- Strata with no matching successful transaction (for example a realm that only")
    lines.append("  ever produced failures) keep `got 0`; they are visible above, never filled in")
    lines.append("  from a different stratum.")
    lines.append("- `MsgRun` / `MsgAddPackage` samples will be skipped by `foresight predict` as")
    lines.append("  `code-bearing`, exactly like the failed corpus.")
    lines.append("")
    with open(path, "w", encoding="utf-8") as fh:
        fh.write("\n".join(lines))


if __name__ == "__main__":
    sys.exit(main())
