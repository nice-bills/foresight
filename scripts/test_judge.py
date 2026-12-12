#!/usr/bin/env python3
"""Tests for scripts/judge.py. Run: python3 -I scripts/test_judge.py

Standard library only, no network, no node. They pin the parts that decide a
published number: the error-class mapping (it must agree with
internal/backtest.Class so the judge is comparable with the backtest), the
event normalisation both sides have to share, and the judge-log dedupe that
makes a resumed chunk harmless.
"""
import json
import os
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import judge  # noqa: E402


def test_err_class_matches_backtest():
    cases = {
        "": "",
        "out of gas error": "out-of-gas",
        "out of gas in location: X": "out-of-gas",
        "vesting locked coins error": "vesting-locked",
        "storage deposit processing encountered one or more errors": "storage-deposit",
        "insufficient coins error": "insufficient-coins",
        "insufficient funds error": "insufficient-coins",
        "unauthorized": "unauthorized",
        "signature verification failed": "unauthorized",
        "invalid sequence: 4 != 5": "bad-sequence",
        "access restricted: not moderator": "panic:access restricted: not moderator",
        "VM panic: send at least 661438ugnot, got 12ugnot": "panic:send at least #ugnot, got #ugnot",
        "panic: [GNOSWAP-POOL-002] zero liquidity": "panic:[gnoswap-pool-#] zero liquidity",
    }
    for err, want in cases.items():
        got = judge.err_class(err)
        assert got == want, (err, got, want)


def test_normalize():
    assert judge.normalize("g1" + "a" * 38 + " sent 10 coins") == "# sent # coins"
    assert len(judge.normalize("x" * 500)) == 80


def test_events_same_shape_both_sides():
    mainnet = [
        {"t": "TransferEvent", "from": "g1a", "to": "g1b", "c": "10ugnot"},
        {"t": "GnoEvent", "ty": "Transfer", "p": "gno.land/r/x", "a": {"k": "v"}},
        {"t": "StorageDepositEvent", "b": 12, "f": "1200ugnot", "p": "gno.land/r/x"},
        {"t": "StorageUnlockEvent", "b": -3, "f": "300ugnot", "p": "gno.land/r/x", "w": False},
    ]
    ours = [
        {"from": "g1a", "to": "g1b", "coins": [{"denom": "ugnot", "amount": 10}]},
        {"type": "Transfer", "attrs": [{"key": "k", "value": "v"}], "pkg_path": "gno.land/r/x"},
        {"bytes_delta": 12, "fee_delta": {"denom": "ugnot", "amount": 1200},
         "pkg_path": "gno.land/r/x"},
        {"bytes_delta": -3, "fee_refund": {"denom": "ugnot", "amount": 300},
         "pkg_path": "gno.land/r/x", "refund_withheld": False},
    ]
    assert judge.truth_events(mainnet) == judge.our_events(ours)


def test_judge_log_last_line_wins_and_genesis_skipped():
    lines = [
        {"ix": 0, "h": 0, "hash": "genesis", "ok": True, "gas": 1, "events": []},
        {"ix": 0, "off": 100, "h": 100, "hash": "aa", "ok": True, "gas": 10, "events": []},
        {"ix": 0, "off": 100, "h": 100, "hash": "aa", "ok": False, "gas": 11, "events": []},
        {"ix": 1, "off": 100, "h": 101, "hash": "bb", "ok": True, "gas": 12, "events": []},
    ]
    with tempfile.NamedTemporaryFile("w", suffix=".jsonl", delete=False) as f:
        for l in lines:
            f.write(json.dumps(l) + "\n")
        f.write('{"h": 102, "hash": "torn"')  # a kill mid-write
        path = f.name
    try:
        by_hash, bad = judge.load_judge(path)
    finally:
        os.unlink(path)
    assert bad == 1, bad
    assert set(by_hash) == {100, 101}
    assert by_hash[100]["ok"] is False and by_hash[100]["gas"] == 11


def test_judge_log_genesis_prefix_does_not_shift_positions():
    # Chunk 0 carries 2 non-history lines first; history ix 2..3 must map to
    # positions 0..1, not 2..3 (the 96-genesis-tx bug).
    lines = [
        {"ix": 0, "h": 0, "hash": "g0", "ok": True, "gas": 1},
        {"ix": 1, "h": 0, "hash": "g1", "ok": True, "gas": 1},
        {"ix": 2, "off": 0, "h": 100, "hash": "aa", "ok": True, "gas": 10},
        {"ix": 3, "off": 0, "h": 101, "hash": "bb", "ok": True, "gas": 12},
    ]
    with tempfile.NamedTemporaryFile("w", suffix=".jsonl", delete=False) as f:
        for l in lines:
            f.write(json.dumps(l) + "\n")
        path = f.name
    try:
        by_pos, bad = judge.load_judge(path)
    finally:
        os.unlink(path)
    assert bad == 0
    assert set(by_pos) == {0, 1}, by_pos
    assert by_pos[0]["h"] == 100 and by_pos[1]["h"] == 101


def test_pct():
    assert judge.pct(1, 3) == 33.33
    assert judge.pct(0, 0) == 0.0


if __name__ == "__main__":
    for name, fn in sorted(globals().items()):
        if name.startswith("test_") and callable(fn):
            fn()
            print("ok", name)
