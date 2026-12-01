#!/usr/bin/env python3
"""Generate genesis-mode migration txs (amino-JSON jsonl) that swap GovDAO T1 membership
from the real mainnet members to local test keys. All txs are *forged* (caller = real member;
signatures are skipped at genesis by gnoland --skip-genesis-sig-verification), executed as normal
GovDAO proposals: create -> vote -> execute. No realm code is patched.

usage: gen_member_swap.py --keys K1,K2,K3 --real A,B,... --proposer A --next-id 20 --ts 1795101900 > swap.jsonl
"""
import argparse, json, sys

ap = argparse.ArgumentParser()
ap.add_argument("--keys", required=True, help="comma separated local addresses; first is the seed")
ap.add_argument("--real", required=True, help="comma separated real T1 members (voters)")
ap.add_argument("--proposer", required=True, help="a real member holding invitation points")
ap.add_argument("--next-id", type=int, required=True, help="next free GovDAO proposal id")
ap.add_argument("--ts", type=int, required=True, help="first timestamp (unix seconds)")
ap.add_argument("--height", type=int, default=0, help="block_height to stamp on each tx (>0: runs like a historical tx, no gas metering in source mode)")
ap.add_argument("--run-submitters", default="", help="current run_submitters addresses to preserve")
a = ap.parse_args()

keys = a.keys.split(",")
real = a.real.split(",")
ts = a.ts
pid = a.next_id

def tx(msg):
    global ts
    ts += 5
    return json.dumps({
        "tx": {"msg": [msg],
               "fee": {"gas_wanted": "100000000", "gas_fee": "1ugnot"},
               "signatures": [{"pub_key": None, "signature": ""}],
               "memo": "foresight member swap"},
        "metadata": dict({"timestamp": str(ts)}, **({"block_height": str(a.height)} if a.height else {}))}, separators=(",", ":"))

def run(caller, body):
    return tx({"@type": "/vm.m_run", "caller": caller, "send": "", "max_deposit": "",
               "package": {"name": "main", "path": "", "files": [{"name": "proposal.gno", "body": body}]}})

def call(caller, fn, *args):
    return tx({"@type": "/vm.m_call", "caller": caller, "send": "", "max_deposit": "",
               "pkg_path": "gno.land/r/gov/dao", "func": fn, "args": list(args)})

def prop(body_expr, imports):
    return ("package main\n\nimport (\n\t\"gno.land/r/gov/dao\"\n\timpl \"gno.land/r/gov/dao/impl/v0\"\n)\n\n"
            "func main(cur realm) {\n\treq := %s\n\tprintln(\"proposal id:\", dao.MustCreateProposal(cross(cur), req))\n}\n" % body_expr)

def add_member(addr):
    return prop('impl.NewAddMemberRequest(cross(cur), "%s", "T1", "foresight local test key")' % addr, None)

def withdraw(addr):
    return prop('impl.NewWithdrawMemberRequest(cross(cur), "%s", "foresight local copy: replace mainnet members with local keys")' % addr, None)

def set_run_submitters(addrs):
    quoted = ", ".join('"%s"' % x for x in addrs)
    body = ("package main\n\nimport (\n\t\"gno.land/r/gov/dao\"\n\t\"gno.land/r/sys/params\"\n)\n\n"
            "func main(cur realm) {\n\treq := params.ProposeSetRunSubmitters(cross(cur), []string{%s})\n"
            "\tprintln(\"proposal id:\", dao.MustCreateProposal(cross(cur), req))\n}\n" % quoted)
    return body

def full_proposal(proposer, body, voters):
    global pid
    out = [run(proposer, body)]
    for v in voters:
        out.append(call(v, "MustVoteOnProposalSimple", str(pid), "YES"))
    out.append(call(voters[0], "ExecuteProposal", str(pid)))
    pid += 1
    return out

lines = []
members = list(real)
# 1. a real member invites key0
lines += full_proposal(a.proposer, add_member(keys[0]), members)
members.append(keys[0])
# 2. key0 invites the other keys
for k in keys[1:]:
    lines += full_proposal(keys[0], add_member(k), members)
    members.append(k)
# 3. key0 withdraws every real member
for r in real:
    lines += full_proposal(keys[0], withdraw(r), list(members))
    members.remove(r)
# This runs after the replayed mainnet proposal history and the membership swap.
# Keep the proposing member on the list: ProposeSetRunSubmitters enforces this.
if a.run_submitters:
    submitters = list(dict.fromkeys(a.run_submitters.split(",") + keys))
    lines += full_proposal(keys[0], set_run_submitters(submitters), list(members))
print("\n".join(lines))
print("final members: %s; next proposal id: %d" % (members, pid), file=sys.stderr)
