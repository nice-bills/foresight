#!/usr/bin/env python3
"""Score the replayed fork against mainnet, transaction by transaction.

Inputs
  --judge   .cache/fork/exact/judge.jsonl   one line per replayed tx, written by
            the patched genesis replay (scripts/gno-local.patch): our outcome,
            gas, error and events, next to the source metadata.
  --truth   .cache/fork/truth.jsonl         mainnet's own result and events, from
            the public tx-indexer (scripts/fetch_truth.py).
  The join is by tx hash: the hash is sha256 of the amino-encoded tx body, which
  is what the indexer calls a transaction hash.

Outputs
  data/judge/results.jsonl     one compact line per joined tx (gitignored)
  data/judge/summary.json      aggregates (committed)
  data/judge/mismatches.jsonl  capped samples of every mismatch cause (committed)

The score is honest by construction: every joined tx counts, a tx whose outcome
or gas differs is a miss, and "our error" is never used to excuse a miss. The
classes are the ones docs/backtest-results.md already uses (internal/backtest
Class), so this run is comparable with the backtest.

usage: judge.py [--judge PATH] [--truth PATH] [--outdir data/judge]
"""
import argparse
import collections
import json
import os
import re
import sys

NOISE = re.compile(r"g1[0-9a-z]{38}|[0-9]+")
PREFIXES = ("vm panic: ", "panic: ", "vm panic at ", "error: ")


def normalize(s):
    s = NOISE.sub("#", (s or "").strip())
    return s[:80]


def first_line(s):
    return (s or "").split("\n", 1)[0].strip()


def err_class(err):
    e = (err or "").lower()
    for p in PREFIXES:
        if e.startswith(p):
            e = e[len(p):]
            break
    if not e:
        return ""
    if "out of gas" in e:
        return "out-of-gas"
    if "vesting locked" in e:
        return "vesting-locked"
    if "storage deposit" in e:
        return "storage-deposit"
    if "insufficient coins" in e or "insufficient funds" in e:
        return "insufficient-coins"
    if "unauthorized" in e or "signature verification" in e:
        return "unauthorized"
    if "invalid sequence" in e:
        return "bad-sequence"
    return "panic:" + normalize(first_line(e))


def coins_str(coins):
    """std.Coins.String(): sorted by denom, amount glued to denom."""
    if not coins:
        return ""
    if isinstance(coins, str):
        return coins
    parts = ["%s%s" % (c.get("amount", ""), c.get("denom", "")) for c in coins]
    return ",".join(sorted(parts, key=lambda p: p.lstrip("0123456789")))


def truth_events(evs):
    """Normalize mainnet events (fetch_truth.py shape) for comparison."""
    out = []
    for e in evs or []:
        t = e.get("t")
        if t == "TransferEvent":
            out.append(("transfer", e.get("from", ""), e.get("to", ""), e.get("c", "")))
        elif t == "GnoEvent":
            out.append(("gno", e.get("p", ""), e.get("ty", ""),
                        repr(sorted((e.get("a") or {}).items()))))
        elif t == "StorageDepositEvent":
            out.append(("deposit", e.get("p", ""), e.get("b", 0)))
        elif t == "StorageUnlockEvent":
            out.append(("unlock", e.get("p", ""), e.get("b", 0)))
        else:
            out.append(("other", t or ""))
    return sorted(out, key=repr)


def our_events(evs):
    """Normalize our events (Go structs JSON-encoded by the patch)."""
    out = []
    for e in evs or []:
        if not isinstance(e, dict):
            out.append(("other", repr(e)[:60]))
            continue
        if "coins" in e and "from" in e and "to" in e:
            out.append(("transfer", e.get("from", ""), e.get("to", ""), coins_str(e.get("coins"))))
        elif "attrs" in e and "pkg_path" in e:
            attrs = {a.get("key", ""): a.get("value", "") for a in e.get("attrs") or []}
            out.append(("gno", e.get("pkg_path", ""), e.get("type", ""),
                        repr(sorted(attrs.items()))))
        elif "fee_refund" in e:
            out.append(("unlock", e.get("pkg_path", ""), e.get("bytes_delta", 0)))
        elif "fee_delta" in e:
            out.append(("deposit", e.get("pkg_path", ""), e.get("bytes_delta", 0)))
        else:
            out.append(("other", repr(sorted(e.keys()))))
    return sorted(out, key=repr)


def load_judge(path):
    """Index by global replay position; last line wins.

    The join is positional, not by hash: a re-serialized MsgAddPackage body does
    not always reproduce mainnet's tx hash, but the export order is the chain
    order. `off` is the number of history txs before this chunk, so off+ix is the
    global position once the chunk's own non-history lines are removed: chunk 0
    also carries the chain's 96 genesis transactions, which are written first
    (h == 0) and must not shift the history by 96. A resumed chunk re-executes
    its txs and appends again, and the last line for a position is the
    completed run's.
    """
    # First pass: count the chunk's non-history lines, per offset. They are a
    # prefix of the chunk, so subtracting the count from ix maps its first
    # history tx to off.
    zeros = collections.Counter()
    bad = 0
    with open(path) as f:
        for line in f:
            try:
                d = json.loads(line)
            except ValueError:
                bad += 1
                continue
            if not d.get("h"):
                zeros[int(d.get("off", 0))] += 1
    by_pos = {}
    with open(path) as f:
        for line in f:
            try:
                d = json.loads(line)
            except ValueError:
                continue
            if not d.get("h"):
                continue  # the chain's own genesis txs, not history
            off = int(d.get("off", 0))
            by_pos[off + int(d["ix"]) - zeros[off]] = d
    return by_pos, bad


def load_truth(path):
    """Mainnet's txs in chain order; position k is export line k for the range
    the export covers, which make_replay.py checks against data/heights.jsonl."""
    rows = []
    with open(path) as f:
        for line in f:
            try:
                rows.append(json.loads(line))
            except ValueError:
                continue
    rows.sort(key=lambda d: (d["h"], d["i"]))
    return rows


def pct(a, b):
    return round(100.0 * a / b, 2) if b else 0.0


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--judge", default=".cache/fork/exact/judge.jsonl")
    ap.add_argument("--truth", default=".cache/fork/truth.jsonl")
    ap.add_argument("--outdir", default="data/judge")
    ap.add_argument("--sample", type=int, default=40, help="examples per cause in summary.json")
    ap.add_argument("--cap", type=int, default=200,
                    help="mismatch lines written per cause (so every cause is represented)")
    a = ap.parse_args()

    judge, bad_lines = load_judge(a.judge)
    truth = load_truth(a.truth)
    # Positional join, with the height cross-checked. A height mismatch would
    # mean the export and the indexer disagree about order, which
    # make_replay.py already rejects; count it rather than hide it.
    joined = []
    missing = 0
    height_mismatch = 0
    for pos in sorted(judge):
        if pos >= len(truth) or pos < 0:
            missing += 1
            continue
        t = truth[pos]
        j = judge[pos]
        if t["h"] != j["h"]:
            height_mismatch += 1
            continue
        joined.append((pos, j, t))

    os.makedirs(a.outdir, exist_ok=True)
    results = open(os.path.join(a.outdir, "results.jsonl"), "w")
    mismatch_f = open(os.path.join(a.outdir, "mismatches.jsonl"), "w")

    n = same_outcome = exact_gas = gas_1pct = same_class = same_events = 0
    tp = fp = fn = tn = 0
    outcome_mismatch = collections.Counter()
    class_mismatch = collections.Counter()
    gas_mismatch = collections.Counter()
    event_mismatch = collections.Counter()
    examples = collections.defaultdict(list)
    mismatch_written = collections.Counter()
    per_type = collections.defaultdict(lambda: [0, 0, 0, 0])  # total, outcome, gas, class
    gas_ratio = collections.Counter()

    for pos, j, t in joined:
        # Our re-encoding, not mainnet's hash: the join is positional. The
        # field is `our_hash` in the pinned replay (c0183df) and `hash` in the
        # logs that predate it; both hold the same re-derived value.
        tx_hash = j.get("our_hash") or j.get("hash") or ""
        n += 1
        ok_our, ok_src = bool(j["ok"]), bool(t["ok"])
        gas_our, gas_src = int(j.get("gas") or 0), int(t.get("gu") or 0)
        eq_out = ok_our == ok_src
        eq_gas = gas_our == gas_src
        c_our, c_src = err_class(j.get("err")), err_class(t.get("err"))
        eq_class = (c_our == c_src) if not ok_src else (ok_our == ok_src)
        ev_our, ev_src = our_events(j.get("events")), truth_events(t.get("ev"))
        eq_ev = ev_our == ev_src
        mtype = (j.get("msgs") or ["?"])[0]

        pt = per_type[mtype]
        pt[0] += 1
        pt[1] += 1 if eq_out else 0
        pt[2] += 1 if eq_gas else 0
        pt[3] += 1 if eq_class else 0

        same_outcome += 1 if eq_out else 0
        exact_gas += 1 if eq_gas else 0
        same_class += 1 if eq_class else 0
        same_events += 1 if eq_ev else 0
        # The fork's prediction of mainnet's outcome, as a failure detector.
        # This is the whole-mainnet backtest: every tx at its own height.
        if ok_src:
            if ok_our:
                tn += 1
            else:
                fp += 1
        else:
            if ok_our:
                fn += 1
            else:
                tp += 1
        if gas_src:
            r = round(gas_our / gas_src, 2) if gas_src else 0
            gas_ratio[r] += 1
            if abs(gas_our - gas_src) <= max(1, 0.01 * gas_src):
                gas_1pct += 1

        cause = None
        cause_key = None
        if not eq_out:
            cause = "outcome:%s->%s" % ("fail" if not ok_src else "pass",
                                        "fail" if not ok_our else "pass")
            scenario = (cause, c_src, c_our)
            outcome_mismatch[scenario] += 1
            cause_key = "%s|%s->%s" % (cause, c_src, c_our)
        elif not eq_gas:
            cause = "gas"
            gas_mismatch[mtype] += 1
            cause_key = "gas|" + mtype
        elif not eq_class:
            cause = "class"
            class_mismatch[(c_src, c_our)] += 1
            cause_key = "class|%s->%s" % (c_src, c_our)
        elif not eq_ev:
            cause = "events"
            event_mismatch[(len(ev_src), len(ev_our))] += 1
            cause_key = "events|%d/%d" % (len(ev_src), len(ev_our))

        results.write(json.dumps({
            "h": t["h"], "i": t["i"], "hash": tx_hash,
            "ok": ok_our, "src_ok": ok_src,
            "gas": gas_our, "src_gas": gas_src,
            "class": c_our, "src_class": c_src,
            "events": eq_ev,
        }, separators=(",", ":")) + "\n")

        if cause is not None and mismatch_written[cause_key] < a.cap:
            mismatch_written[cause_key] += 1
            mismatch_f.write(json.dumps({
                "h": t["h"], "i": t["i"], "hash": tx_hash, "cause": cause,
                "msgs": j.get("msgs"), "sender": j.get("sender"),
                "ok": ok_our, "src_ok": ok_src,
                "gas": gas_our, "src_gas": gas_src,
                "class": c_our, "src_class": c_src,
                "err": (j.get("err") or "")[:300],
                "src_err": (t.get("err") or "")[:300],
                "events": eq_ev,
            }, separators=(",", ":")) + "\n")
        if cause is not None and len(examples[cause]) < a.sample:
            examples[cause].append({
                "h": t["h"], "hash": tx_hash, "msgs": j.get("msgs"),
                "ok": ok_our, "src_ok": ok_src, "gas": gas_our, "src_gas": gas_src,
                "class": c_our, "src_class": c_src,
                "err": (j.get("err") or "")[:180],
                "src_err": (t.get("err") or "")[:180],
            })

    results.close()
    mismatch_f.close()

    top = sorted(joined, key=lambda x: (x[2]["h"], x[2]["i"]))
    summary = {
        "replayed_txs_in_judge_log": len(judge),
        "joined_with_mainnet": n,
        "not_found_in_truth": missing,
        "height_mismatch_at_position": height_mismatch,
        "torn_judge_lines": bad_lines,
        "same_outcome": same_outcome,
        "same_outcome_pct": pct(same_outcome, n),
        "exact_gas": exact_gas,
        "exact_gas_pct": pct(exact_gas, n),
        "gas_within_1pct": gas_1pct,
        "gas_within_1pct_pct": pct(gas_1pct, n),
        "same_error_class": same_class,
        "same_error_class_pct": pct(same_class, n),
        "same_events": same_events,
        "same_events_pct": pct(same_events, n),
        # Whole-mainnet backtest at mainnet's real base rate: the fork's
        # pass/fail prediction graded against what mainnet did, every tx at
        # its own height. precision/recall/FAR are the failure detector's.
        "confusion": {"tp": tp, "fp": fp, "fn": fn, "tn": tn},
        "precision_pct": pct(tp, tp + fp),
        "recall_pct": pct(tp, tp + fn),
        "false_alarm_rate_pct": pct(fp, fp + tn),
        "mainnet_failure_rate_pct": pct(tp + fn, n),
        # Constant predictor: call every tx a failure. It is the baseline every
        # precision number here has to be read beside (review round 3, B1).
        "always_fail_baseline": {
            "precision_pct": pct(tp + fn, n),
            "recall_pct": 100.0 if tp + fn else 0.0,
            "false_alarm_rate_pct": 100.0 if fp + tn else 0.0,
        },
        "height_min": top[0][2]["h"] if top else 0,
        "height_max": top[-1][2]["h"] if top else 0,
        "outcome_mismatch_causes": [
            {"cause": c, "src_class": sc, "our_class": oc, "txs": cnt}
            for (c, sc, oc), cnt in outcome_mismatch.most_common()],
        "class_mismatch_causes": [
            {"src_class": sc, "our_class": oc, "txs": cnt}
            for (sc, oc), cnt in class_mismatch.most_common()],
        "gas_mismatch_by_msg": [
            {"msg": m, "txs": cnt} for m, cnt in gas_mismatch.most_common()],
        "event_mismatch_shapes": [
            {"src_events": s, "our_events": o, "txs": cnt}
            for (s, o), cnt in event_mismatch.most_common()],
        "gas_ratio_histogram": [
            {"ratio": r, "txs": cnt} for r, cnt in sorted(gas_ratio.items())[:60]],
        "per_msg_type": [
            {"msg": m, "txs": v[0], "same_outcome": v[1], "exact_gas": v[2], "same_class": v[3]}
            for m, v in sorted(per_type.items(), key=lambda kv: -kv[1][0])],
        "examples": examples,
    }
    with open(os.path.join(a.outdir, "summary.json"), "w") as f:
        json.dump(summary, f, indent=1, sort_keys=False)

    print("joined %d (%d judge txs outside truth, %d height mismatches, %d torn lines)" % (
        n, missing, height_mismatch, bad_lines))
    print("same outcome %d/%d (%.2f%%)" % (same_outcome, n, pct(same_outcome, n)))
    print("exact gas   %d/%d (%.2f%%), within 1%% %d (%.2f%%)" % (
        exact_gas, n, pct(exact_gas, n), gas_1pct, pct(gas_1pct, n)))
    print("same class  %d/%d (%.2f%%)" % (same_class, n, pct(same_class, n)))
    print("same events %d/%d (%.2f%%)" % (same_events, n, pct(same_events, n)))
    print("failure detector: precision %.2f%%, recall %.2f%%, false alarms %.2f%% "
          "(mainnet failure rate %.2f%%; always-fail precision %.2f%%)" % (
              pct(tp, tp + fp), pct(tp, tp + fn), pct(fp, fp + tn),
              pct(tp + fn, n), pct(tp + fn, n)))
    for row in summary["outcome_mismatch_causes"][:10]:
        print("  %-24s %-28s -> %-28s %d" % (
            row["cause"], row["src_class"][:28], row["our_class"][:28], row["txs"]))


if __name__ == "__main__":
    main()
