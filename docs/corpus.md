# Corpus: mainnet GovDAO history and failed transactions

Data plumbing for the foresight backtest (see `docs/CORE.md`). Two corpora,
both built from public sources and both written under `data/` (gitignored,
never committed):

| file | what |
| --- | --- |
| `data/corpus/govdao.jsonl` | 69 GovDAO transactions, with full MsgRun bodies, exact heights, hashes and results |
| `data/corpus/summary.md` | counts, the 21-proposal table, failure stats |
| `data/corpus/failed.jsonl` | 778 failed mainnet txs with error, log, gas and messages |
| `data/corpus/succeeded.jsonl` | success-control sample: successful mainnet txs with the same message-type tuples, realms and height bands as `failed.jsonl` |
| `data/corpus/indexer_govdao.json` | raw indexer answer, cached so `corpus_build.py` reruns offline |
| `data/tx-exports/` | sparse clone of gnolang/tx-exports (233 MB, mainnet only) |

Regenerate:

```sh
git clone --filter=blob:none --sparse https://github.com/gnolang/tx-exports data/tx-exports
git -C data/tx-exports sparse-checkout set mainnet.gno.land extractor

python3 scripts/failed_txs.py        # ~10 s, 8 GraphQL pages, writes failed.jsonl
python3 scripts/corpus_build.py      # ~2 s offline + ~17 s enrichment
python3 scripts/success_control.py   # control corpus, ~5 requests/s
```

All three scripts are Python 3 standard library only and cap themselves at 5
requests/second against public endpoints.

## 1. tx-exports (the tx bodies)

`github.com/gnolang/tx-exports`, folder `mainnet.gno.land/` — the chain
`gnoland-1` (mainnet, launched 2026-09-12). Note `gnoland1` without the dash is
the retired betanet, archived in `betanet.gno.land/`; different chain.

Measured on 2026-11-29:

- 437 files `backup_<from>-<to>.jsonl`, contiguous, blocks 1–1910636
- 351,124 tx lines, 0 malformed
- one JSON object per line, one line per tx, in block order:

```json
{"tx": {"msg": [...], "fee": {"gas_wanted": "983235", "gas_fee": "1027ugnot"},
        "signatures": [{"pub_key": {...}, "signature": "..."}], "memo": ""},
 "metadata": {"timestamp": "1795940042"}}
```

- `tx` is an Amino-JSON `std.Tx` (Tendermint2 wire format). `metadata.timestamp`
  is unix seconds. The tx-exports `AGENTS.md` documents the format; the
  `extractor/` Go program in the same repo parses the same lines.
- Message types seen on mainnet: `/vm.m_call`, `/vm.m_run`, `/vm.m_addpkg`,
  `/bank.MsgSend`, `/vm.m_enable_pkg`, `/vm.m_reject_pkg`,
  `/auth.m_create_session`.
- Msg shapes used by the corpus:
  - `/vm.m_call`: `caller`, `send`, `pkg_path`, `func`, `args` (all args are strings)
  - `/vm.m_run`: `caller`, `send`, `package: {name, path, files: [{name, body}]}` —
    the full Go source of the ephemeral realm
  - `/vm.m_addpkg`: `creator`, `deposit`, `package: {name, path, files: [...]}`

### What the export does NOT have

1. **No per-tx block height.** Only the file name carries a block range, so a
   tx is known to be somewhere in `[from, to]`. The corpus fills in exact
   heights from the indexer (see §2); without enrichment it reports the range.
2. **No tx hash.** Hashes are sha256 of the raw tx bytes; the export has only
   the decoded JSON, and re-encoding it byte-identically is not trivial.
3. **No result.** No success flag, no error, no log, no events, no gas used.
4. **No genesis.** The export starts at block 1. Mainnet's GovDAO realm, its
   initial members and the `r/gov/dao` source itself were installed in genesis,
   so they are not in this corpus; only post-genesis proposal activity is.

### Are failed txs in the export?

**Yes — as bodies, indistinguishable from successful ones.** `tx-archive`
fetches txs, not deliver results, which is why the extractor README warns that
"the source files carry no tx results, so any deploy of a path, the first
included, may be one the chain rejected".

Verified, not assumed: for all 778 failed txs from `failed.jsonl` we rebuilt a
message key `(type, caller, pkg_path, func, args)` and looked for it in the
backup file whose block range contains the failed height.

- 1,297 distinct failed `MsgCall` keys, **1,297 found** in the export in the
  matching block range (100%).
- 544 of 778 failed txs matched message-for-message; the other 234 contain no
  `MsgCall` (bank sends, `MsgRun`, `MsgAddPackage`) or a message type the
  indexer cannot decode, so this check does not cover them.

Conclusion: the export is complete for tx bodies, and useless for identifying
failures. That is exactly why §2 exists.

## 2. Gno tx-indexer (results, heights, hashes)

- Endpoint: `https://indexer.gno.land/graphql/query` (GraphQL over POST;
  `https://indexer.gno.land/graphql` is the GraphiQL playground).
- Repo: `github.com/gnolang/tx-indexer`. One indexer per chain; testnets use
  `indexer.<network>.testnets.gno.land`.
- Only the **mainnet** indexer is public right now. It indexes from block 0
  (genesis txs come back with `block_height: 0`).

Useful query surface (introspected, not guessed):

```graphql
{
  getTransactions(
    where: { success: { eq: false }, block_height: { gt: 1908255 } }
    order: { heightAndIndex: ASC }
    limit: 100
  ) {
    index hash success block_height gas_wanted gas_used memo
    messages { typeUrl value { __typename
      ... on MsgCall { caller pkg_path func args }
      ... on MsgRun { caller package { name path files { name body } } }
      ... on MsgAddPackage { creator package { name path } } } }
    response { log error info data }
  }
}
```

Quirks that cost time, recorded so nobody rediscovers them:

- `index` is the **per-block** message index, not a global counter. It cannot
  be used for paging. Page by `block_height: { gt: <last height> }` plus
  `order: { heightAndIndex: ASC }` instead. `limit` caps at 100.
- There is no total count field; count by paging until empty.
- String filters (`like`) match on substrings and are loose. A filter on
  `messages.value` also returns txs whose messages the indexer cannot decode
  (they come back as `UnexpectedMessage`), so always re-check results
  client-side. On mainnet this produced 31 phantom matches for the GovDAO
  filter (all `/auth.m_create_session` txs).
- `MsgRun` bodies are fully indexed, including files and comments. They are
  permanent public data.
- Message types newer than the indexer build are not decoded. Today only
  `/auth.m_create_session` is affected.
- The indexer lags the chain head slightly (1912027 at the RPC vs 1910636 at
  the end of the export vs 1908255 for the newest failed tx on 2026-11-29).

### 2.1 Success control (`succeeded.jsonl`)

`scripts/success_control.py` samples **successful** transactions so the
backtest has a "mainnet passed" column. Without it, "always say fail" scores
100% and precision says nothing.

- A stratum is `(message-type tuple, first realm)`; each failed transaction
  falls in one. All 55 strata are sampled, so the control has the same message
  shapes as the target corpus.
- Each stratum is queried in 8 equal height bands across the failed corpus's
  range (26,202–1,908,255), so the time spread matches.
- Per-stratum targets are proportional with a floor of 2 and a cap of 200 (the
  largest failed stratum has 232 rows); the total is topped up to `--target`
  (default 700). The cap does not truncate the largest stratum's share. The
  top-up gives small strata more rows than their share, so the sample is
  stratified for **coverage**, not a proportional reweighting of mainnet. The
  per-stratum `failed` and `got` columns in `succeeded.summary.md` are what a
  weighted score would need.
- One indexer page (100 rows) per (stratum, band) is used, so a band with more
  successes is sampled uniformly over its first page in height order. A stratum
  with no successful transaction records `got 0`; it is never filled from a
  different stratum.
- Rows use the same schema as `failed.jsonl` plus `control` and `stratum`, so
  `foresight predict -corpus data/corpus/succeeded.jsonl` works unchanged.

The 2026-12-08 build has **594 rows covering 46 of 55 strata** (9 strata
have no matching successful transaction), heights 30,841–1,896,463. The
coverage table and the limits above are written to
`data/corpus/succeeded.summary.md` next to the corpus. As with every `data/`
file, neither is committed; rerun the script to rebuild them.

## 3. Chain RPC (fallback, no tx_search)

`https://rpc.gno.land` (mainnet, `gnoland-1`) serves `/status`, `/block`,
`/block_results`, `/tx`, `/validators`, `/num_unconfirmed_txs`, but **no
`/tx_search`** — it returns 404, so there is no way to query "failed txs"
server-side. TM2's RPC is not Tendermint v0.34's; the indexer exists precisely
because of this.

The only RPC route is `/block_results?height=N`, whose
`results.deliver_tx[i].ResponseBase` carries `Error` and `Log`:

```
"Error": {"@type": "/abci.StringError", "value": "access restricted: not moderator"}
"Log": "msg:0,success:false,log:--= Error =-- ... Stacktrace: panic: access restricted..."
```

That is one request per block: ~1.9M requests for the whole chain, i.e. ~4.4
days at 5 req/s. `scripts/failed_txs.py --source rpc --from-block A --to-block B`
therefore requires an explicit window and records only height, tx index,
error, log and gas. Tx bodies are base64 Amino binary in `/block`, and this
script does not decode them; join back to the export by height if needed.

## 4. `data/corpus/govdao.jsonl`

One line per GovDAO transaction (a tx with several GovDAO messages yields
several lines, one per message; none on mainnet so far). 69 lines, ~100 KB.

| field | meaning |
| --- | --- |
| `seq` | 1-based order in the corpus (chain order) |
| `kind` | `proposal_create`, `vote`, `execute`, `govdao_call`, `govdao_other`, `govdao_deploy` |
| `actions` | any of `create`, `vote`, `execute`, `deploy` — a MsgRun can do several in one tx |
| `proposal_ids` | sequential GovDAO id for creations (see caveat below) |
| `title`, `title_source` | proposal title (first header comment line, else request constructor), only for creations |
| `height` | exact block height (`null` without enrichment) |
| `height_source` | `indexer` or `unknown` |
| `block_range` | `[from, to]` from the backup file name — always present |
| `tx_hash` | base64 sha256 of the raw tx, from the indexer |
| `file`, `line` | where the tx body sits in the export |
| `timestamp` | unix seconds from `metadata.timestamp` |
| `memo`, `fee`, `gas_wanted` | from the tx body |
| `msg_type`, `signer`, `func`, `args` | the GovDAO message; `func`/`args` are `null` for MsgRun |
| `msg` | the full raw GovDAO message, including every MsgRun/AddPkg file body |
| `tx_msgs` | every message of the tx, raw |
| `result` | `{success, error, log}` from the indexer, or `null` |

Enrichment matches an export record to an indexer tx by
`(caller, pkg_path, func, args)` for calls and by `(caller, sha256(files))` for
MsgRun bodies, preferring a match inside the record's block range. All 69
records matched.

## 5. Counts (2026-11-29)

GovDAO, mainnet, blocks 1–1910636:

| metric | count |
| --- | ---: |
| GovDAO transactions | 69 |
| proposals created (MsgRun → `dao.MustCreateProposal`) | 21 |
| txs with a vote action (`MustVoteOnProposalSimple`, 30 of them `MsgCall`) | 46 |
| txs with an execute action (`ExecuteProposal`, 18 of them `MsgCall`) | 20 |
| proposals executed | 19 of 21 (ids 10 and 21 never executed; id 1 executed inside its own create tx) |
| `MsgAddPackage` of `r/gov/dao*` after genesis | 0 (the realm came from genesis) |
| votes on the same proposal from several members | yes — e.g. proposal 20 got 4 votes from 4 members before execution |

Whole history: **778 failed txs out of 351,124 (0.222%)**, newest at height
1908255. Failure reasons cluster as: `vesting locked coins error` 312,
`out of gas error` 290, storage-deposit errors 80, `insufficient coins error`
15, `nothing revealed` 13, gnoswap pool errors, `access restricted: not
moderator` 2. Top failing calls: `r/gnoland/wugnot.Approve` (278),
`r/gnoswap/router.ExactInSwapRoute` (183), `r/gnoswap/gns.Approve` (142),
`r/gnoland/blog.ModAddPost` (65).

## 6. Caveats

- **Proposal ids are inferred, then checked.** The export has no DAO state, so
  ids are assigned 1..N in creation order (mainnet's DAO starts empty). The
  check: every id named literally in a vote/execute arg is ≤ 21, and the 21
  ids line up with the 21 creations (18 distinct ids are named by calls; the
  rest are created and voted in one MsgRun). If GovDAO ever seeds proposals
  outside the export, this breaks — the script prints an inconsistency warning.
- **Some proposal ids are never named** in any tx (they were created, voted and
  executed inside a single MsgRun), so their on-chain id can only be inferred.
- **Titles are heuristics.** `title_source` says where the string came from:
  `first_comment_line`, `request_constructor`, `first_code_line`, `file_name`.
  Advisory headers ("WARNING: a MsgRun body is broadcast verbatim…", "No
  ExecuteProposal: …") are skipped, and only comments before the first code
  line are considered.
- **`failed.jsonl` is a snapshot.** It is the indexer's view at fetch time;
  rerun `scripts/failed_txs.py` to top it up. The corpus is complete only to
  the export's last block (1910636) plus whatever the indexer has beyond it.
- **Rate limits.** Both scripts default to 5 req/s. `corpus_build.py` caches the
  indexer answer in `data/corpus/indexer_govdao.json`, so reruns are offline
  unless `--refresh-enrichment` is passed.
- **Nothing here is committed.** `data/` is gitignored; only the two scripts
  and this document are in git.
