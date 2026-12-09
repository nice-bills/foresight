#!/usr/bin/env python3
"""Fetch every mainnet tx from the public tx-indexer, with its result and events.

`data/heights.jsonl` (scripts/fetch_heights.py) carries only
[height, ok, gas_used, gas_wanted]. The judge (docs/mainnet-judge.md) also needs
each tx's position, hash, error text and events, so this script asks the same
read-only indexer for them once and stores a compact JSONL.

Output (gitignored, like the rest of .cache/): .cache/fork/truth.jsonl
one line per tx:
  {"h": <height>, "i": <index in block>, "hash": <base64 sha256>,
   "ok": <success>, "gu": <gas_used>, "gw": <gas_wanted>,
   "err": "<short error>", "ev": [<compact event>, ...]}

Event shapes (the four the indexer exposes):
  {"t":"GnoEvent","p":<pkg_path>,"a":{k:v,...}}
  {"t":"TransferEvent","from":..,"to":..,"c":<coins>}
  {"t":"StorageDepositEvent","b":<bytes_delta>,"f":<fee_delta>,"p":<pkg_path>}
  {"t":"StorageUnlockEvent","b":<bytes_delta>,"f":<fee_refund>,"p":<pkg_path>,
   "w":<refund_withheld>}

Resumable: rows already present are kept and the fetch continues after the last
height. Only the read-only indexer is contacted; nothing is ever broadcast.

usage: fetch_truth.py [out] [--upto HEIGHT] [--limit N]
"""
import argparse
import json
import os
import sys
import time
import urllib.request

URL = "https://indexer.gno.land/graphql/query"
PAGE = 2000

FIELDS = """
  block_height index hash success gas_used gas_wanted
  response {
    error
    events {
      __typename
      ... on GnoEvent { type pkg_path attrs { key value } }
      ... on TransferEvent { from to coins }
      ... on StorageDepositEvent { type bytes_delta fee_delta { amount denom } pkg_path }
      ... on StorageUnlockEvent { type bytes_delta fee_refund { amount denom } pkg_path refund_withheld }
    }
  }
"""


def query(after, limit):
    q = ("{ getTransactions(where:{block_height:{gt:%d}}, "
         "order:{heightAndIndex:ASC}, limit:%d){ %s } }" % (after, limit, FIELDS))
    req = urllib.request.Request(URL, json.dumps({"query": q}).encode(),
                                 {"content-type": "application/json"})
    for attempt in range(6):
        try:
            with urllib.request.urlopen(req, timeout=120) as r:
                body = json.load(r)
            if body.get("errors"):
                raise RuntimeError(body["errors"])
            return body["data"]["getTransactions"]
        except Exception as e:  # noqa: BLE001 - retries every transport error
            print("retry", attempt, e, file=sys.stderr)
            time.sleep(3 * (attempt + 1))
    raise SystemExit("indexer unavailable")


def coins(c):
    if not c:
        return ""
    return "%s%s" % (c.get("amount", ""), c.get("denom", ""))


def compact_events(events):
    out = []
    for e in events or []:
        kind = e.get("__typename")
        if kind == "GnoEvent":
            out.append({"t": "GnoEvent", "ty": e.get("type", ""), "p": e.get("pkg_path", ""),
                        "a": {a["key"]: a["value"] for a in e.get("attrs") or []}})
        elif kind == "TransferEvent":
            out.append({"t": "TransferEvent", "from": e.get("from", ""),
                        "to": e.get("to", ""), "c": e.get("coins", "")})
        elif kind == "StorageDepositEvent":
            out.append({"t": "StorageDepositEvent", "b": e.get("bytes_delta", 0),
                        "f": coins(e.get("fee_delta")), "p": e.get("pkg_path", "")})
        elif kind == "StorageUnlockEvent":
            out.append({"t": "StorageUnlockEvent", "b": e.get("bytes_delta", 0),
                        "f": coins(e.get("fee_refund")), "p": e.get("pkg_path", ""),
                        "w": bool(e.get("refund_withheld"))})
        else:
            out.append({"t": str(kind)})
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("out", nargs="?", default=".cache/fork/truth.jsonl")
    ap.add_argument("--upto", type=int, default=0, help="stop after this height (0 = all)")
    ap.add_argument("--limit", type=int, default=PAGE)
    a = ap.parse_args()

    rows = []
    if os.path.exists(a.out):
        with open(a.out) as f:
            for line in f:
                try:
                    rows.append(json.loads(line))
                except ValueError:
                    break  # a torn last line from a killed run
    seen = {(r["h"], r["i"]) for r in rows}
    after = max((r["h"] for r in rows), default=0)
    if rows:
        # Re-fetch the last height: a page can end mid-height.
        rows = [r for r in rows if r["h"] != after]
        seen = {(r["h"], r["i"]) for r in rows}
        after -= 1
        print("resume after height %d, %d rows kept" % (after, len(rows)), file=sys.stderr)

    f = open(a.out, "w")
    for r in sorted(rows, key=lambda x: (x["h"], x["i"])):
        f.write(json.dumps(r, separators=(",", ":")) + "\n")
    f.flush()
    n = len(rows)

    while True:
        page = query(after, a.limit)
        if not page:
            break
        lasth = page[-1]["block_height"]
        for t in page:
            key = (t["block_height"], t["index"])
            if key in seen:
                continue
            seen.add(key)
            resp = t.get("response") or {}
            f.write(json.dumps({
                "h": key[0], "i": key[1], "hash": t["hash"],
                "ok": bool(t["success"]), "gu": t["gas_used"], "gw": t["gas_wanted"],
                "err": (resp.get("error") or "").strip(),
                "ev": compact_events(resp.get("events")),
            }, separators=(",", ":")) + "\n")
            n += 1
        f.flush()
        print(n, "rows, height", lasth, file=sys.stderr)
        if a.upto and lasth >= a.upto:
            break
        if len(page) < a.limit:
            break
        # A page can end in the middle of a block. Re-fetch the last height so
        # no row of it is lost; `seen` drops the duplicates.
        after = lasth - 1
        time.sleep(0.4)
    f.close()
    print("done", n, file=sys.stderr)


if __name__ == "__main__":
    main()
