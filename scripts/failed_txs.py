#!/usr/bin/env python3
"""Collect failed gno.land mainnet transactions into data/corpus/failed.jsonl.

Why this exists
---------------
The tx-exports backups (github.com/gnolang/tx-exports, mainnet.gno.land/)
contain every transaction *body* -- failed transactions included -- but no
execution result: tx-archive fetches txs, not deliver_tx results. So the
backups cannot tell you which transactions failed, and certainly not why.

The Gno tx-indexer keeps the deliver_tx result (success flag, error, log) and
serves it over GraphQL, which is what this script uses:

    https://indexer.gno.land/graphql/query      (mainnet, gnoland-1)

Fallback: the chain RPC has no tx_search (404 on rpc.gno.land), so the only
RPC route is /block_results per block. That is ~1.9M requests for the whole
chain, so it requires an explicit --from-block/--to-block window and only
records height, tx index, hash, error, log and gas (the RPC returns the raw
amino-encoded tx, which we do not decode here).

Usage
-----
    python3 scripts/failed_txs.py                    # indexer, all history
    python3 scripts/failed_txs.py --limit 20         # first 20, for a smoke test
    python3 scripts/failed_txs.py --source rpc --from-block 1900000 --to-block 1900100

Standard library only. Polite to public endpoints: at most ~5 requests/second.
"""

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.request

INDEXER_URL = "https://indexer.gno.land/graphql/query"
RPC_URL = "https://rpc.gno.land"
DEFAULT_OUT = os.path.join("data", "corpus", "failed.jsonl")

# Message fragments: only fields the indexer schema actually exposes.
# `UnexpectedMessage` covers message types the indexer build does not decode
# (e.g. /auth.m_create_session); it carries no fields.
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


class RateLimiter:
    """Keep us under `max_rps` requests per second."""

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


def http_json(url, payload=None, timeout=60):
    data = None
    headers = {"Accept": "application/json", "User-Agent": "foresight-corpus/1.0"}
    if payload is not None:
        data = json.dumps(payload).encode()
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(url, data=data, headers=headers)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.load(resp)


def gql(url, query, limiter):
    limiter.wait()
    body = http_json(url, {"query": query})
    if "errors" in body:
        raise RuntimeError("graphql error: %s" % json.dumps(body["errors"])[:800])
    return body["data"]


def indexer_query(where, limiter, url=INDEXER_URL, limit=100, after_height=0):
    """One page of transactions, oldest first, strictly after `after_height`."""
    query = """
    {
      getTransactions(
        where: { %s, block_height: { gt: %d } },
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
    """ % (
        where,
        after_height,
        limit,
        MESSAGE_FRAGMENTS,
    )
    return gql(url, query, limiter)["getTransactions"] or []


def decode_messages(messages):
    """Flatten indexer messages into a stable, source-agnostic shape."""
    out = []
    for msg in messages or []:
        value = msg.get("value") or {}
        kind = value.get("__typename")
        entry = {"type": kind, "type_url": msg.get("typeUrl"), "route": msg.get("route")}
        if kind == "MsgCall":
            entry.update(
                caller=value.get("caller"),
                pkg_path=value.get("pkg_path"),
                func=value.get("func"),
                args=value.get("args"),
                send=value.get("send"),
            )
        elif kind == "MsgRun":
            entry.update(caller=value.get("caller"), send=value.get("send"), package=value.get("package"))
        elif kind == "MsgAddPackage":
            entry.update(creator=value.get("creator"), deposit=value.get("deposit"), package=value.get("package"))
        elif kind == "MsgEnablePackage":
            entry.update(
                approver=value.get("approver"),
                pkg_path=value.get("pkg_path"),
                pkg_hash=value.get("pkg_hash"),
                pkg_height=value.get("pkg_height"),
            )
        elif kind == "MsgRejectPackage":
            entry.update(sender=value.get("sender"), pkg_path=value.get("pkg_path"))
        elif kind == "BankMsgSend":
            entry.update(
                from_address=value.get("from_address"),
                to_address=value.get("to_address"),
                amount=value.get("amount"),
            )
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


def fetch_indexer(out_path, limiter, url=INDEXER_URL, limit=100, max_records=0):
    """Page through every failed tx the indexer knows about, oldest first."""
    total = 0
    height = 0
    page = 0
    with open(out_path, "w", encoding="utf-8") as out:
        while True:
            txs = indexer_query("success: { eq: false }", limiter, url=url, limit=limit, after_height=height)
            page += 1
            if not txs:
                break
            for tx in txs:
                out.write(json.dumps(record_from_indexer(tx), ensure_ascii=False) + "\n")
                total += 1
                if max_records and total >= max_records:
                    print("reached --limit %d" % max_records)
                    return total
            height = max(tx.get("block_height") or 0 for tx in txs)
            print("page %d: %d failed txs so far (height %d)" % (page, total, height), flush=True)
            if len(txs) < limit:
                break
    return total


def fetch_rpc(out_path, limiter, rpc=RPC_URL, from_block=0, to_block=0):
    """Scan /block_results over an explicit block window (slow, no msg decode)."""
    if not from_block or not to_block or to_block < from_block:
        raise SystemExit("--source rpc needs --from-block and --to-block (to-block >= from-block)")
    total = 0
    blocks = to_block - from_block + 1
    print("scanning %d blocks via %s/block_results (~%.1f min at 5 req/s)" % (blocks, rpc, blocks / 5.0 / 60.0))
    with open(out_path, "w", encoding="utf-8") as out:
        for height in range(from_block, to_block + 1):
            limiter.wait()
            try:
                body = http_json("%s/block_results?height=%d" % (rpc, height))
            except (urllib.error.URLError, urllib.error.HTTPError) as exc:
                print("height %d: rpc error %s (skipped)" % (height, exc), file=sys.stderr)
                continue
            results = (body.get("result") or {}).get("results") or {}
            for idx, deliver in enumerate(results.get("deliver_tx") or []):
                base = deliver.get("ResponseBase") or {}
                err = base.get("Error")
                if not err:
                    continue
                if isinstance(err, dict):
                    err = err.get("value")
                out.write(
                    json.dumps(
                        {
                            "source": "rpc",
                            "height": height,
                            "index": idx,
                            "hash": None,
                            "success": False,
                            "gas_wanted": deliver.get("GasWanted"),
                            "gas_used": deliver.get("GasUsed"),
                            "memo": None,
                            "error": err,
                            "log": base.get("Log") or "",
                            "messages": [],
                            "note": "msg bodies not decoded from RPC amino txs; join with tx-exports by height",
                        },
                        ensure_ascii=False,
                    )
                    + "\n"
                )
                total += 1
            if (height - from_block) % 1000 == 0:
                print("height %d: %d failed txs" % (height, total), flush=True)
    return total


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--out", default=DEFAULT_OUT, help="output jsonl (default: %(default)s)")
    ap.add_argument("--source", choices=("indexer", "rpc"), default="indexer")
    ap.add_argument("--indexer-url", default=INDEXER_URL)
    ap.add_argument("--rpc-url", default=RPC_URL)
    ap.add_argument("--limit", type=int, default=100, help="page size / max records with --max")
    ap.add_argument("--max", type=int, default=0, help="stop after N failed txs (smoke tests)")
    ap.add_argument("--rps", type=float, default=5.0, help="max requests per second (default 5)")
    ap.add_argument("--from-block", type=int, default=0, help="rpc mode: first block to scan")
    ap.add_argument("--to-block", type=int, default=0, help="rpc mode: last block to scan")
    args = ap.parse_args(argv)

    os.makedirs(os.path.dirname(os.path.abspath(args.out)), exist_ok=True)
    limiter = RateLimiter(args.rps)

    if args.source == "indexer":
        total = fetch_indexer(
            args.out, limiter, url=args.indexer_url, limit=args.limit, max_records=args.max
        )
    else:
        total = fetch_rpc(
            args.out,
            limiter,
            rpc=args.rpc_url,
            from_block=args.from_block,
            to_block=args.to_block,
        )
    print("wrote %d failed txs to %s" % (total, args.out))
    return 0


if __name__ == "__main__":
    sys.exit(main())
