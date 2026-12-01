#!/usr/bin/env python3
"""Join tx-exports (bodies) with data/heights.jsonl (heights/results) into replay txs:
amino-JSON TxWithMetadata lines with block_height, failed, gas_used, gas_wanted.
Checks every tx's height lies in its file's block range and that counts match.

usage: make_replay.py [--upto HEIGHT] [--from-file N] out.jsonl
"""
import argparse, glob, json, os, re, sys

ap = argparse.ArgumentParser()
ap.add_argument("out")
ap.add_argument("--exports", default="data/tx-exports/mainnet.gno.land")
ap.add_argument("--heights", default="data/heights.jsonl")
ap.add_argument("--upto", type=int, default=0, help="stop after this block height (0 = all)")
ap.add_argument("--slim", action="store_true",
                help="keep only governance-relevant txs: deploys/enables/runs/sessions + calls into "
                     "r/gov, r/sys, r/gnops; drop bank sends and other realms' calls. Writes out.topup "
                     "(balances for every signer, used by gentrim -topup).")
a = ap.parse_args()
KEEP_CALL = ("gno.land/r/gov/", "gno.land/r/sys/", "gno.land/r/gnops/")
callers = set()

hs = open(a.heights)
files = sorted(glob.glob(os.path.join(a.exports, "backup_*.jsonl")))
n = bad = failed = n_skipped = 0
last_h = 0
with open(a.out, "w") as out:
    for fn in files:
        lo, hi = map(int, re.search(r"backup_(\d+)-(\d+)", fn).groups())
        if a.upto and lo > a.upto:
            break
        for line in open(fn):
            h = hs.readline()
            if not h:
                sys.exit("heights.jsonl shorter than exports at tx %d (%s)" % (n, fn))
            height, ok, gu, gw = json.loads(h)
            if a.upto and height > a.upto:
                break
            if not lo <= height <= hi:
                bad += 1
                if bad < 5:
                    print("range mismatch", fn, height, file=sys.stderr)
            d = json.loads(line)
            if a.slim:
                m0 = d["tx"]["msg"][0]
                ty = m0["@type"]
                if ty == "/bank.MsgSend" or (ty == "/vm.m_call" and not m0["pkg_path"].startswith(KEEP_CALL)):
                    n_skipped += 1
                    last_h = height
                    continue
                callers.add(m0.get("caller") or m0.get("creator") or m0.get("approver") or "")
            md = {"timestamp": d["metadata"]["timestamp"], "block_height": str(height),
                  "gas_used": str(gu), "gas_wanted": str(gw)}
            if not ok:
                md["failed"] = True
                failed += 1
            d["metadata"] = md
            out.write(json.dumps(d, separators=(",", ":")) + "\n")
            n += 1
            last_h = height
        else:
            continue
        break
if a.slim:
    with open(a.out + ".topup", "w") as tf:
        for c in sorted(x for x in callers if x.startswith("g1")):
            tf.write("%s=1000000000000ugnot\n" % c)
print("slim-skipped", n_skipped, "callers", len(callers), file=sys.stderr)
print("txs", n, "failed", failed, "range-mismatch", bad, "last height", last_h, file=sys.stderr)
if bad:
    sys.exit("heights do not align with exports")
