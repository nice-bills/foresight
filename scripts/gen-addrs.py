#!/usr/bin/env python3
"""Write the genesis balance allowlist for a trimmed fork.

`gentrim -addrs` keeps a genesis balance only for addresses named in this file.
The set is every g1 address that appears in a mainnet transaction body (senders,
recipients, addresses in call arguments) plus the local test keys. Keeping those
balances is what lets the replayed txs pay real fees and see real amounts;
everything else is dropped (3.26M -> a few thousand accounts, see
docs/backtest.md section 5.3).

    python3 -I scripts/gen-addrs.py -out .cache/work/addrs_all.txt
    python3 -I scripts/gen-addrs.py -out ... -keys-home data/local/keys
"""
import argparse
import glob
import os
import re
import subprocess
import sys

ap = argparse.ArgumentParser()
ap.add_argument("-exports", default="data/tx-exports/mainnet.gno.land")
ap.add_argument("-genesis", default=".cache/dl/genesis.json.gz",
                help="mainnet genesis, for auth.params.unrestricted_addrs")
ap.add_argument("-out", default=".cache/work/addrs_all.txt")
ap.add_argument("-keys-home", default="data/local/keys",
                help="gnokey home whose addresses are added (skipped if missing)")
a = ap.parse_args()

addr_re = re.compile(r"\bg1[0-9a-z]{38}\b")
seen = set()
files = sorted(glob.glob(os.path.join(a.exports, "backup_*.jsonl")))
if not files:
    sys.exit("no export files under %s" % a.exports)
for fn in files:
    with open(fn, "r", encoding="latin1") as f:
        for line in f:
            seen.update(addr_re.findall(line))

# auth.params.unrestricted_addrs lists transfer-lock-exempt accounts; the
# InitChainer panics unless each one exists as a genesis account, so they must
# survive the balance trim even if they never sent a transaction.
if a.genesis and os.path.exists(a.genesis):
    import gzip
    opener = gzip.open if a.genesis.endswith(".gz") else open
    inside = False
    with opener(a.genesis, "rt", encoding="latin1") as f:
        for line in f:
            if not inside:
                inside = '"unrestricted_addrs"' in line
                if not inside:
                    continue
                line = line.split('"unrestricted_addrs"', 1)[1]
            if "]" in line:
                seen.update(addr_re.findall(line.split("]", 1)[0]))
                break
            seen.update(addr_re.findall(line))
elif a.genesis:
    print("gen-addrs: no genesis at %s; unrestricted_addrs not added" % a.genesis,
          file=sys.stderr)

if a.keys_home and os.path.isdir(a.keys_home):
    try:
        out = subprocess.run(["gnokey", "list", "-home", a.keys_home],
                             check=True, capture_output=True, text=True).stdout
        seen.update(addr_re.findall(out))
    except (OSError, subprocess.CalledProcessError) as e:
        print("gen-addrs: gnokey list failed (%s); key addresses not added" % e,
              file=sys.stderr)

os.makedirs(os.path.dirname(a.out) or ".", exist_ok=True)
with open(a.out, "w") as f:
    for addr in sorted(seen):
        f.write(addr + "\n")
print("addresses %d from %d export files -> %s" % (len(seen), len(files), a.out),
      file=sys.stderr)
