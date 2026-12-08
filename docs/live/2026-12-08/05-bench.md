# Run 5: cold vs warm timing

`scripts/bench_preview.sh` (default: cold x2, warm hits x2, burst x2), proposal
`h486402` (moul -> power 1), local fork `.cache/fork/base`, 2026-12-08.

```
mode       run  wall    total   node    setup   run     peak
cold       1    21.83   21.7    13.9    16.9    21.6    2G
cold       2    22.22   22.1    14.2    17.2    22.0    2G
warm       3    4.17    4.1     warm    0.7     3.9     1.9G
warm       4    17.81   4.2     warm    0.7     4.1     1.9G
warm-burst 5    18.16   4.0     warm    0.7     3.9     1.9G
warm-burst 6    20.12   4.7     warm    0.8     4.5     2G
```

Raw output: `05-bench.txt`. Its trailing "Reading the numbers" text was
replaced with the current `bench_preview.sh` wording after the N7 fix; the
measured rows are unchanged.

- **Cold:** 21.8-22.2s wall, node up 13.9-14.2s, 2G peak. The node-up figure is
  lower than the 21-24s recorded on 2026-12-07; the same base on a warm page
  cache starts in ~14s. Cold total is what a preview costs today.
- **Warm hit:** **4.17s wall, 4.1s total**, node already up (1.9G peak). This is
  the number the warm pool exists for, and it is under the 5s target.
- **Warm with a refill still running:** 17.8-20.1s wall but only 4.0-4.7s of
  tool time; the rest is `Acquire` waiting for the background start. Two
  previews inside one refill window pay part of one start, not a full cold run.
- Fixed remainder inside a hit: `setup` 0.7s + `run` 3.9s. `run` is dominated by
  the deliberate 2.5s settle before the after-snapshot; docs/fast-preview.md's
  "replace the sleep with a two-block wait" is still the next step if this must
  go below ~4s.

The pool was stopped afterwards (`foresight warm down`, refill unit stopped);
no fsnode was left running.
