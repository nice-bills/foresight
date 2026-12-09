# Rebuilding `.cache` from public sources

`.cache` is gitignored and holds the gno source tree (`GNOROOT`), the mainnet
genesis, the address allowlist, and the fork bases. If it is lost, this page is
the whole recipe. Every step is public, read-only, and needs no credentials:
one `git clone`, one release download, and read-only RPC queries to
`rpc.gno.land`.

Measured on 2026-12-09 after `.cache` was deleted: ~12 min for the inputs and
both bases, plus the verification suite.

## 0. What has to exist

```
.cache/gno/                     gno source tree = GNOROOT
.cache/dl/genesis.json.gz       mainnet genesis (gnoland-1)
.cache/work/addrs_all.txt       balance allowlist for gentrim
.cache/fork/base/               default (slim) fork base
.cache/fork/genesis_full.json   genesis matching base/
.cache/fork/base-backtest-live/ corpus-signer base used by the backtest docs
.cache/fork/genesis_backtest_live.json
```

`bin/` and `data/` are committed or shipped separately and are not rebuilt
here. `bin/` must be gno **v1.8.0** (`GNOROOT=$PWD/bin ./bin/gnoland version`
prints `v1.8.0`); if the binaries are gone, build them with
`scripts/build-gno.sh` after step 1.

## 1. gno source at v1.8.0

The binaries, `docs/replay-findings.md`, `docs/CORE.md` and
`docs/upstream/PR.md` all use **gno v1.8.0**. The tag is an annotated tag:

- tag object: `23a4d6f1b2595e319077a11f8f82d2fb66e319a8`
- commit: `fc79041f4cd1a7b3ed4b316dc5ac14162eb78730`

```sh
mkdir -p .cache/dl .cache/work .cache/fork
git clone --depth 1 --branch v1.8.0 https://github.com/gnolang/gno.git .cache/gno
cd .cache/gno && git describe --tags --exact-match   # v1.8.0
```

`scripts/build-gno.sh` derives the binary version from
`git describe --tags --exact-match`, so keep the tag ref (a plain `--branch`
clone does).

Apply the local patches from the repo root with `git apply` (paths are
`i/`/`w/`, so the default `-p1` is right):

```sh
cd .cache/gno
git apply ../../scripts/gno-local.patch
```

`scripts/gno-local.patch` (main) adds the `FORESIGHT_PPROF` hook, the
InitChain replay progress line, and the streaming loader's `initial_height`
fix. The `t3/mainnet-judge` branch's copy of the same file is a **superset**
(it adds `bin/fsreplay`, failed-tx execution and the judge log). A checkout
that has to serve both the default base and the judge replay applies the judge
branch's patch instead; the on-disk tree used today has that superset applied.
Do not apply both, they overlap.

## 2. Mainnet genesis

The file is attached to the `chain/mainnet` GitHub release. The release's
`CHECKSUMS.txt` pins the raw JSON:

```sh
curl -L -o .cache/dl/genesis.json \
  https://github.com/gnolang/gno/releases/download/chain/mainnet/genesis.json
sha256sum .cache/dl/genesis.json
# ea22691003130eae3ba975b7d16460706b5d75ce6c04ae82c0c4faeab7de91f0  genesis.json
gzip -9 -c .cache/dl/genesis.json > .cache/dl/genesis.json.gz
rm .cache/dl/genesis.json
# gz sha256: 32a0fef8db3c71fa8360dee39a0149ee961be115ba81363a15f854e4aad446c9
```

Raw size 324,404,708 bytes; gz 57 MB. `gentrim` and `corpus_signers.py` both
read the `.gz` directly.

## 3. Address allowlist

`gentrim -addrs` keeps a genesis balance only for the listed addresses. The
list is every `g1` address in a transaction body plus every address in
`auth.params.unrestricted_addrs` (the InitChainer panics if a transfer-lock
exempt address has no genesis account) plus the local test keys:

```sh
source scripts/env.sh
python3 -I scripts/gen-addrs.py -out .cache/work/addrs_all.txt
# addresses 6334 from 437 export files -> .cache/work/addrs_all.txt
```

Inputs: `data/tx-exports/mainnet.gno.land/` (437 files, 285 MB) and
`.cache/dl/genesis.json.gz`. The result was 6,317 tx addresses before the
unrestricted list was added; 6,334 with it. `gentrim` then kept 5,179 of the
3,262,486 genesis balances for the default base.

Skip the unrestricted list and the build dies at InitChain with
`unrestricted address must be one of the genesis accounts`.

## 4. Default (slim) base

`fork.sh` takes the machine-wide cold-node lock, joins the tx exports to
`data/heights.jsonl` (already in `data/`), queries `rpc.gno.land` read-only for
the real GovDAO members and `run_submitters`, and replays the governance txs.
It also appends the `fsuser` stand-in key's funding line through
`scripts/standin_key.sh`, so `foresight preview -tx` has a funded signer.

```sh
source scripts/env.sh
export FSNODE_GOMEMLIMIT=8GiB FSNODE_MEMORY_HIGH=infinity \
       FSNODE_MEMORY_MAX=9800M FSNODE_MEMORY_SWAP_MAX=14G
bash scripts/fork.sh
```

Measured: 1,688 slim txs (+ 96 genesis + 83 member-swap = 1,867 replayed),
8 failed and skipped, replay 40-61 s, peak RSS 3.2 GB, base 153 MB. Expected
report:

```
Genesis replay report {"mode":"source","total":1867,"ok":179,
  "ok_gas_differs":1675,"failed":5,"skipped_failed":8}
```

The base is moved to `.cache/fork/base` only after the node commits a block
past the last replayed height.

`fork.sh` does not create `.cache/fork/heavy.lock`; the e2e suite and the exact
replay use that *separate* lock file. Create it once:

```sh
: > .cache/fork/heavy.lock
```

## 5. Backtest base

This is the slim replay plus a genesis balance for every corpus signer that
mainnet's genesis does not have. `-fixed-balance` needs no network:

```sh
python3 -I scripts/corpus_signers.py -fixed-balance 1000000000000ugnot \
  -corpus data/corpus/failed.jsonl -corpus data/corpus/succeeded.jsonl \
  -out .cache/fork/corpus_bal_live.txt       # 78 lines

bash scripts/fork.sh --base .cache/fork/base-backtest-live \
  --genesis .cache/fork/genesis_backtest_live.json \
  --unit foresight-fork-backtest-live \
  --extra-balances .cache/fork/corpus_bal_live.txt
```

Measured: 40 s replay, 5,246 balances kept, base 153 MB. This is the base the
commands in `docs/backtest-results.md` use. `base-full` is **not** rebuilt:
it needs 3.26M balances, > 5 GB RSS, and changes none of the published numbers
(`docs/backtest-full-balance.md`).

## 6. Verification

```sh
source scripts/env.sh
bash scripts/test-all.sh          # go vet + go test + gno test (GNOROOT)
go test -race -p 2 ./...
bash scripts/e2e.sh               # real binary, real node; 56/56
```

The e2e run on 2026-12-09 after this rebuild: **56 passed, 0 failed**, three
predictions and no skips, one node at a time, cold lock free at the end.
`scripts/e2e.sh` rewrites `docs/e2e-results.md`.

## Gotchas

- Never commit `.cache` or a symlink to it. `git status` must show nothing under
  `.cache` before every commit.
- One cold node at a time: `fork.sh` takes `/run/user/$UID/foresight-26657.lock`;
  the exact replay and e2e take `.cache/fork/heavy.lock`.
- Stop nodes with `systemctl --user stop <unit>` or by PID, never `pkill -f`.
- The full replay (`scripts/fork.sh --full`) is a different, multi-hour job and
  is not part of this rebuild.
