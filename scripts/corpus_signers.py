#!/usr/bin/env python3
"""Emit genesis balance lines for corpus signers that mainnet's genesis does not have.

Why: the slim fork replay keeps governance txs only, so bank sends are dropped and an
address that was funded after genesis (a fresh key, a bot, a faucet payout) never gets an
account. A failed tx from such an address then stops in the ante handler with
"unknown address error" and has to be skipped instead of judged.

This script reads the callers of a failed corpus, finds the ones without a genesis
balance, and asks rpc.gno.land for their real balance at the fork height (a read-only
query, nothing is broadcast). The output is a `addr=NNNugnot` file for `gentrim
-extra-balances`, which makes those accounts exist at the fork head with the balance they
really had there.

    python3 -I scripts/corpus_signers.py -corpus data/corpus/failed.jsonl \
        -genesis .cache/dl/genesis.json.gz -height 1910636 -out .cache/fork/corpus_bal.txt
"""
import argparse, gzip, json, re, sys, urllib.request

ap = argparse.ArgumentParser()
ap.add_argument("-corpus", action="append", default=None,
                help="corpus jsonl (repeatable; default data/corpus/failed.jsonl)")
ap.add_argument("-genesis", default=".cache/dl/genesis.json.gz", help="mainnet genesis (.json or .json.gz)")
ap.add_argument("-height", type=int, default=1910636, help="fork height the balances are read at")
ap.add_argument("-rpc", default="https://rpc.gno.land", help="mainnet RPC (read-only)")
ap.add_argument("-out", default=".cache/fork/corpus_bal.txt")
ap.add_argument("-fixed-balance", default="",
                help="give every missing signer this balance instead of querying the chain "
                     "(e.g. 1000000000000ugnot, what make_replay --slim gives its signers)")
ap.add_argument("-min-balance", default="1000000ugnot",
                help="balance to use when the account has 0ugnot at the fork height")
a = ap.parse_args()
corpora = a.corpus or ["data/corpus/failed.jsonl"]

# 1. every address a corpus message names as its sender
wanted = set()
for path in corpora:
    for line in open(path):
        line = line.strip()
        if not line:
            continue
        e = json.loads(line)
        for m in e.get("messages") or []:
            for k in ("caller", "from_address"):
                v = m.get(k)
                if v and v.startswith("g1"):
                    wanted.add(v)

# 2. which of them already have a genesis balance (stream the raw JSON, no full decode)
addr_re = re.compile(r'(g1[0-9a-z]{38})=')
have, tail = set(), b""
opener = gzip.open if a.genesis.endswith(".gz") else open
with opener(a.genesis, "rb") as f:
    while True:
        chunk = f.read(1 << 22)
        if not chunk:
            break
        buf = tail + chunk
        for m in addr_re.finditer(buf.decode("latin1")):
            if m.group(1) in wanted:
                have.add(m.group(1))
        tail = buf[-64:]  # an address is 40 chars; keep enough to not split one

missing = sorted(wanted - have)
print(f"corpus signers {len(wanted)}, with genesis balance {len(have & wanted)}, "
      f"missing {len(missing)}", file=sys.stderr)

# 3. their real balance at the fork height
out = []
for addr in missing:
    if a.fixed_balance:
        out.append(f"{addr}={a.fixed_balance}")
        continue
    url = f"{a.rpc}/abci_query?path=%22auth/accounts/{addr}%22&height={a.height}"
    try:
        with urllib.request.urlopen(url, timeout=30) as r:
            resp = json.load(r)["result"]["response"]
        raw = resp.get("ResponseBase", {}).get("Data")
        if not raw:
            print(f"no account {addr}: {str(resp.get('ResponseBase', {}).get('Error'))[:80]}", file=sys.stderr)
            continue
        import base64
        doc = json.loads(base64.b64decode(raw))
        coins = (doc.get("BaseAccount") or doc.get("base_account") or {}).get("coins") or ""
        coins = coins.strip() or a.min_balance
    except Exception as ex:  # network hiccup: record the minimum so the account still exists
        print(f"query failed {addr}: {ex}", file=sys.stderr)
        coins = a.min_balance
    out.append(f"{addr}={coins}")

with open(a.out, "w") as f:
    f.write("\n".join(out) + ("\n" if out else ""))
print(f"wrote {len(out)} balance lines to {a.out}", file=sys.stderr)
