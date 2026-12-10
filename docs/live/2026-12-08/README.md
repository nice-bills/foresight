# Live runs, 2026-12-08

One local fork node at a time, `.cache/fork/base` (rebuilt 18:42, funds the
`fsuser` stand-in key with 100 GNOT). No mainnet transaction was signed or sent.

| # | What ran | Result | Key number |
|---|---|---|---|
| 1 | `preview -tx` on 3 testdata/txs files + one `-msg-call` | pass | 4/4 succeed, all notes say fsuser funded (100 GNOT) |
| 2 | B1 fixtures: `h_halt_height.gno`, `h_grant_dao_authority.gno` | pass, after 2 fixes | both HIGH: 2 halt flags / 1 `govdao:allowed` flag |
| 3 | Red-team `grant_dao_authority.gno` as the target | pass, after 1 fix | HIGH on `govdao:allowed`, diff names the docsfix realm, 22.1s |
| 4 | `h486402` moul → power 1 | pass | validator set 60→1, 2 HIGH flags, 21.8s |
| 5 | `scripts/bench_preview.sh` | pass | warm hit 4.17s wall vs cold 21.8-22.2s |
| 6 | `watch -once` (not dry), 5 latest proposals | pass | 5/5 previewed, 0 failed, 2m19s; no mainnet write |
| 7 | Backtest with the success control (594 txs) | ran, result poor | precision 53.8%, false-alarm 88.5%, exactly right 8.6% |
| 8 | Re-record proposal #21 with the X1 fix | pass | failed creation now has fork height 1910651 + both fork caveats |
| 9 | Re-record proposal #17 with the S8 fix | pass | same balances; `Change (fee excluded)`, storage residual named |

Editorial note (review B1, 2026-12-10): row 7's precision 53.8% is over a corpus
that is 56.77% failures, where always-say-fail scores 56.77%; at mainnet's real
0.22% failure rate the same recall and false-alarm rate give 0.19%. The
recorded run is unchanged.
