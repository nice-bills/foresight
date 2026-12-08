# Run 1: `preview -tx` for every file in testdata/txs, plus one `-msg-call`

2026-12-08, local fork `.cache/fork/base` (rebuilt 18:42, funds the `fsuser`
stand-in key with 100 GNOT), one cold node at a time. No mainnet transaction.

| File | Command | Result | Time |
|---|---|---|---|
| tx-reaper-post | `preview -tx testdata/txs/reaper-post.json` | succeeds, gas 3,365,821, reaper page +1/−1, fsuser −1.1861 GNOT | 21.1s |
| tx-wugnot-deposit | `preview -tx testdata/txs/wugnot-deposit.json` | succeeds, gas 7,049,083, wugnot page +2/−2, fsuser −1.112509 GNOT, recipient +1 GNOT | 19.8s |
| tx-send | `preview -tx testdata/txs/send.json` | succeeds, gas 1,236,984, 0 pages, 2 balance rows (fsuser −1.001361, recipient +1 GNOT) | 18.6s |
| msg-call-reaper-post | `preview -msg-call gno.land/r/moul/x/reaper/v0,Post,hello,0` | succeeds, gas 3,365,592, reaper page +7/−2 | 24.5s |

Every note says "it is funded with 100 GNOT on this fork" under the stand-in
paragraph, and labels the row `stand-in key fsuser`. The send has no realm page
and two balance rows, as `testdata/txs/README.md` expects. All four notes start
"Result: succeeds".
