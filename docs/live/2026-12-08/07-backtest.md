# Run 7: backtest rerun with the success control

Exact commands in `docs/backtest-results.md` § Reproduce. 2026-12-08, one node
at a time, `.cache/fork/base-backtest-live` (new variant: 78 corpus signers,
`base-backtest` and `base-full` untouched; the control corpus adds 20 signers
the old base does not fund). No mainnet write: `.app/simulate` is read-only.

| Step | Time |
|---|---|
| success_control.py (read-only indexer) | 4m25s, 594 txs |
| corpus_signers.py (failed + succeeded) | 3.7s, 78 lines (58 + 20) |
| fork.sh base build | 1m12s, head 1,910,654 |
| predict failed corpus | 29.3s, 775/778, 3 skips |
| predict control corpus | 22.6s, 590/594, 4 pre-execution skips |
| score | 1365 judged |

**Pass (the run completed), but the result is poor and is published as such:**

```
Transactions: 1372 (7 not predicted), judged: 1365
Exactly right: 117 / 1365 (8.6%)
Right about pass/fail: 676 / 1365 (49.5%)

                          mainnet failed   mainnet passed
Foresight said fail              608              522
Foresight said pass              167               68

Precision:        608 / 1130 (53.8%)
Recall:           608 / 775  (78.5%)
False-alarm rate: 522 / 590  (88.5%)
Of the 522 false alarms, 313 are fork artifacts.
Skill-only precision (artifact false alarms in the denominator) 155/677
(22.9%); skill-only recall (all mainnet failures in the denominator) 155/775
(20.0%).
```

**Editorial note (review B1, 2026-12-10).** The block above is the recorded run
and is left unchanged. Read its precision with two numbers beside it: the
combined corpus is 56.77% failures, so a constant "fail" scores 56.77%
(775/1365 judged), and at mainnet's real 0.22% failure rate this run's recall
and false-alarm rate give 0.19% precision. None of these is rounded up.

False-alarm split (not in the scorer): 208 state-not-replayed, 103 deadline,
2 member-swap, and 209 non-artifact: 152 near-limit `out of gas error`, 20
`vesting locked coins error`, 16 `insufficient balance`, 9 `nothing to
withdraw`, plus a tail of name/pool/position differences.

Raw scorer output: `07-backtest.txt`. Its tied per-class rows and the
skill-only label were regenerated with the deterministic scorer after N13; the
numbers are unchanged. The node was stopped and its working copy deleted; no
fsnode left running.
