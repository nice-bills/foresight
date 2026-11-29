#!/usr/bin/env python3
"""Fetch (block_height, success, gas_used, gas_wanted) for every mainnet tx from the public
tx-indexer, in export order. tx-exports carry no heights or results; replaying without
them diverges from mainnet (inert package submission needs height > 0, failed txs must be
skipped, ...). ~71 requests of 5000 rows, 1 request/s. Output: data/heights.jsonl
(one line per tx: [height, ok(1/0), gas_used, gas_wanted]).

usage: fetch_heights.py [out]   (resumes if out exists)
"""
import json, os, sys, time, urllib.request

URL = "https://indexer.gno.land/graphql/query"
out = sys.argv[1] if len(sys.argv) > 1 else "data/heights.jsonl"
PAGE = 5000

def query(after):
    q = ("{ getTransactions(where:{block_height:{gt:%d}}, order:{heightAndIndex:ASC}, limit:%d)"
         "{ index block_height success gas_used gas_wanted } }" % (after, PAGE))
    req = urllib.request.Request(URL, json.dumps({"query": q}).encode(),
                                 {"content-type": "application/json"})
    for attempt in range(5):
        try:
            with urllib.request.urlopen(req, timeout=60) as r:
                return json.load(r)["data"]["getTransactions"]
        except Exception as e:
            print("retry", attempt, e, file=sys.stderr)
            time.sleep(3 * (attempt + 1))
    raise SystemExit("indexer unavailable")

# resume: drop the last (possibly partial) height, restart after height-1
rows = []
if os.path.exists(out):
    rows = [json.loads(l) for l in open(out)]
    if rows:
        last = rows[-1][0]
        while rows and rows[-1][0] == last:
            rows.pop()
after = rows[-1][0] if rows else 0
f = open(out, "w")
for r in rows:
    f.write(json.dumps(r, separators=(",", ":")) + "\n")
n = len(rows)
while True:
    page = query(after)
    if not page:
        break
    lasth = page[-1]["block_height"]
    full = len(page) == PAGE
    for t in page:
        if full and t["block_height"] == lasth:
            continue  # block may continue on the next page; refetch it
        f.write(json.dumps([t["block_height"], 1 if t["success"] else 0, t["gas_used"], t["gas_wanted"]],
                           separators=(",", ":")) + "\n")
        n += 1
    f.flush()
    print(n, "rows, height", lasth, file=sys.stderr)
    if not full:
        break
    after = lasth - 1
    time.sleep(1)
f.close()
print("done", n, file=sys.stderr)
