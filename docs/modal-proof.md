# Hosted Foresight on Modal: proof transcript

Endpoint: https://nice-bills--foresight-hosted-serve.us-east.modal.run

Agent setup:

```sh
claude mcp add --transport http foresight https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp
```

Proofs run from the build machine against the deployed Modal URL:

1. A real MCP streamable HTTP client did initialize, tools/list, tools/call
   list_recent_proposals, and tools/call preview_proposal for real mainnet
   proposal #22. The preview ran on the Modal fork in 59s and was saved to the
   volume cache (`notes/proposal-22.json`). The second call through
   `GET /api/note/22` returned `cached: true` in 3.5s.
2. `curl` called `GET /api/note/22` with `Origin:
   https://foresight-gno.onrender.com` and received the JSON note with CORS
   headers.
3. Arbitrary user code was rejected both through the MCP client and through a
   raw JSON-RPC HTTP POST to `/mcp` (`code` and `proposal_file`, `tx_file`,
   `realm`/`function` fields are rejected; `preview_tx` is not an exposed tool).
   Unknown proposal #9999 returns HTTP 404 from the JSON API.

No tokens or secrets are included below.

## 1. MCP initialize, tools/list, tools/call over HTTP

Command:

```sh
modalproof https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp 22
```

```text
## MCP initialize

Server: foresight 0.1.0; protocol: 2025-06-18

Instructions: Foresight previews gno.land GovDAO proposals on a local copy of mainnet. Use list_recent_proposals to find proposal ids and preview_proposal with a real mainnet proposal id to see what executing it would change. Results are cached, so repeating the same preview is instant. Previews are read-only, take about 20-30 seconds cold, and never send a mainnet transaction. Always repeat the note's caveats: the copy is close to mainnet, not exact, and GovDAO member tiers and validator powers are the copy's values.

## MCP tools/list

Tools (7): compare_notes, explain_flags, latest_notes, list_recent_proposals, preview_proposal, read_note, status

## MCP tools/call list_recent_proposals

IsError: false

# Recent GovDAO proposals

Mainnet RPC https://rpc.gno.land at height 2296677.

| Proposal | Status | Title |
|---|---|---|
| [#18](gno.land/r/gov/dao:18) | ACCEPTED | New T1 Member Proposal |
| [#19](gno.land/r/gov/dao:19) | ACCEPTED | Set node halt height |
| [#20](gno.land/r/gov/dao:20) | ACCEPTED | Add 10 validators to the valset |
| [#21](gno.land/r/gov/dao:21) | ACTIVE | Set the run\_submitters allowlist |
| [#22](gno.land/r/gov/dao:22) | ACCEPTED | Set node halt height |

_Status is what GovDAO's list page says. Use preview_proposal with a proposal id to see what it would change._

## MCP tools/call preview_proposal proposal_id=22

IsError: false; elapsed: 59s

# Foresight: GovDAO proposal #22 (GovDAO #33 on fork)

**Result: succeeds** (gas 18749912, simulated at height 2295654)

## Fork artifacts

- GovDAO membership is a fork artifact: the real mainnet T1 members were replaced by local test keys, so a proposal that targets a real member (withdraw, change tier, pay) can fail here with `member not found`, and member tiers, powers and YES PERCENT are fork values, not mainnet's.

**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.

## Red flags

- **HIGH** Sets a chain halt at height 2300800, and requires binary v1.9.0 or later to resume _(halt)_

## Fiscal note

- Pages changed: 1
- Balances changed: 0
- New packages: 0
- Realms touched (those that emitted events, else the ones the tx calls or imports): gno.land/r/sys/params

_The Change column for preview key fs1 (voter, executes) `g162y3d0rwq54vr70xt9ydvzjtnvt2edjwegzxkz` excludes the 1000000 ugnot fee the fork charged it to replay the transaction._

_Where Before−After still differs from Change, the rest is the chain's storage-deposit charge for the rows the transaction added (refunded if they are removed later); it is not a coin the proposal paid out._

### gno.land/r/gov/dao:33 (changed, +1 −1)

```diff
  
  ### Stats
- - **Proposal is open for votes**
+ - **PROPOSAL HAS BEEN ACCEPTED**
  - Tiers eligible to vote: T1, T2, T3
  - YES PERCENT: 100%
```


_Report digest: `a7581afd7ba48d68b8d92e2ef409305f58cf58dac9b0b7af941cca3fbf28d00f`_


Structured summary (truncated):
```json
{
  "balances": [],
  "caveats": [
    "GovDAO membership is a fork artifact: the real mainnet T1 members were replaced by local test keys, so a proposal that targets a real member (withdraw, change tier, pay) can fail here with `member not found`, and member tiers, powers and YES PERCENT are fork values, not mainnet's."
  ],
  "digest": "a7581afd7ba48d68b8d92e2ef409305f58cf58dac9b0b7af941cca3fbf28d00f",
  "fees": {
    "g162y3d0rwq54vr70xt9ydvzjtnvt2edjwegzxkz": 1000000
  },
  "flags": [
    {
      "message": "Sets a chain halt at height 2300800, and requires binary v1.9.0 or later to resume",
      "rule": "halt",
      "severity": "high"
    }
  ],
  "height": 2295654,
  "labels": {
    "g12nh4ktt8lcr5v3xmf70t8fut97z8kpcgkkn572": "preview key fs2 (voter)",
    "g162y3d0rwq54vr70xt9ydvzjtnvt2edjwegzxkz": "preview key fs1 (voter, executes)",
    "g1pc2w64fd2ut5w898ncrash98p70uz20dcrmxkk": "preview key fs3 (voter)"
  },
  "outcome": {
    "events": [
      {
        "attrs": {
          "height": "2300800",
          "min_version": "v1.9.0"
        },
        "pkg_path": "gno.land/r/sys/params",
        "type": "set_halt"
      }
    ],
    "gas_used": 18749912,
    "success": true,
    "touched": [
      "gno.land/r/sys/params"
    ]
  },
  "pages": [
    {
      "added": 1,
      "after": "## Prop #33 - Set node halt height\nAuthor: g162y3d0rwq54vr70xt9ydvzjtnvt2edjwegzxkz\n\nHalt the chain at block 2300800. Requires binary version \u003e= v1.9.0 to resume.\n\nExecutor created in: `gno.land/r/sys/params`\n\n\n\n\n---\n\n### Stats\n- **PROPOSAL HAS BEEN ACCEPTED**\n- Tiers eligible to vote: T1, T2, T3\n- YES PERCENT: 100%\n- NO PERCENT: 0%\n- ABSTAIN PERCENT: 0%\n\n[Detailed voting list](/r/gov/dao:33/votes)\n\n---\n\n### Actions\n[Vote YES](/r/gov/dao$help\u0026func=MustVoteOnProposalSimple\u0026option=YES\u0026pid=33) | [Vote NO](/r/gov/dao$help\u0026func=MustVoteOnProposalSimple\u0026option=NO\u0026pid=33) | [Vote ABSTAIN](/r/gov/dao$help\u0026func=MustVoteOnProposalSimple\u0026option=ABSTAIN\u0026pid=33)\n\nWARNING: Please double check transaction data before voting.",
      "before": "## Prop #33 - Set node halt height\nAuthor: g162y3d0rwq54vr70xt9ydvzjtnvt2edjwegzxkz\n\nHalt the chain at block 2300800. Requires binary version \u003e= v1.9.0 to resume.\n\nExecutor created in: `gno.land/r/sys/params`\n\n\n\n\n---\n\n### Stats\n- **Proposal is open for votes**\n- Tiers eligible to vote: T1, T2, T3\n- YES PERCENT: 100%\n- NO PERCENT: 0%\n- ABSTAIN PERC
... (truncated)
```

## MCP tools/call preview_proposal with arbitrary file/code (must be rejected)

proposal_file path -> IsError: true
invalid arguments: json: unknown field "proposal_file". In hosted public mode preview_proposal accepts only proposal_id (an existing mainnet GovDAO proposal number); user-supplied code and file paths are not accepted

inline code -> IsError: true
invalid arguments: json: unknown field "code". In hosted public mode preview_proposal accepts only proposal_id (an existing mainnet GovDAO proposal number); user-supplied code and file paths are not accepted

realm/function call -> IsError: true
invalid arguments: json: unknown field "function". In hosted public mode preview_proposal accepts only proposal_id (an existing mainnet GovDAO proposal number); user-supplied code and file paths are not accepted

## MCP tools/call removed tool preview_tx (must not exist)

preview_tx -> RPC error (absent/rejected): calling "tools/call": unknown tool "preview_tx"
```

## 2. curl GET /api/note/22 with CORS

Command:

```sh
curl -sS -L -i -H 'Origin: https://foresight-gno.onrender.com' \
  https://nice-bills--foresight-hosted-serve.us-east.modal.run/api/note/22
```

```text
HTTP/2 200 
access-control-allow-headers: Content-Type, Accept, Mcp-Session-Id, Mcp-Protocol-Version, Last-Event-ID
access-control-allow-methods: GET, HEAD, POST, OPTIONS
access-control-allow-origin: https://foresight-gno.onrender.com
access-control-max-age: 600
alt-svc: h3=":443"; ma=2592000
content-type: application/json; charset=utf-8
date: Tue, 15 Dec 2026 05:16:10 GMT
modal-function-call-id: fc-01M9W22BC48T50WE7GC7YTHVZ8
strict-transport-security: max-age=63072000
vary: Origin
vary: accept-encoding
x-content-type-options: nosniff

{"proposal_id":22,"title":"GovDAO proposal #22 (GovDAO #33 on fork)","digest":"a7581afd7ba48d68b8d92e2ef409305f58cf58dac9b0b7af941cca3fbf28d00f","markdown":"# Foresight: GovDAO proposal #22 (GovDAO #33 on fork)\n\n**Result: succeeds** (gas 18749912, simulated at height 2295654)\n\n## Fork artifacts\n\n- GovDAO membership is a fork artifact: the real mainnet T1 members were replaced by local test keys, so a proposal that targets a real member (withdraw, change tier, pay) can fail here with `member not found`, and member tiers, powers and YES PERCENT are fork values, not mainnet's.\n\n**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.\n\n## Red flags\n\n- **HIGH** Sets a chain halt at height 2300800, and requires binary v1.9.0 or later to resume _(halt)_\n\n## Fiscal note\n\n- Pages changed: 1\n- Balances changed: 0\n- New packages: 0\n- Realms touched (those that emitted events, else the ones the tx calls or imports): gno.land/r/sys/params\n\n_The Change column for preview key fs1 (voter, executes) `g162y3d0rwq54vr70xt9ydvzjtnvt2edjwegzxkz` excludes the 1000000 ugnot fee the fork charged it to replay the transaction._\n\n_Where Before−After still differs from Change, the rest is the chain's storage-deposit charge for the rows the transaction added (refunded if they are removed later); it is not a coin the proposal paid out._\n\n### gno.land/r/gov/dao:33 (changed, +1 −1)\n\n```diff\n  \n  ### Stats\n- - **Proposal is open for votes**\n+ - **PROPOSAL HAS BEEN ACCEPTED**\n  - Tiers eligible to vote: T1, T2, T3\n  - YES PERCENT: 100%\n```\n\n\n_Report digest: `a7581afd7ba48d68b8d92e2ef409305f58cf58dac9b0b7af941cca3fbf28d00f`_\n","cached":true,"created_at":"2026-12-15T05:15:59.54405767Z","height":2295654,"outcome":{"success":true,"gas_used":18749912,"events":[{"type":"set_halt","pkg_path":"gno.land/r/sys/params","attrs":{"height":"2300800","min_version":"v1.9.0"}}],"touched":["gno.land/r/sys/params"]},"flags":[{"severity":"high","rule":"halt","message":"Sets a chain halt at height 2300800, and requires binary v1.9.0 or later to resume"}],"pages":[{"key":"gno.land/r/gov/dao:33","kind":"changed","added":1,"removed":1,"unified":"  \n  ### Stats\n- - **Proposal is open for votes**\n+ - **PROPOSAL HAS BEEN ACCEPTED**\n  - Tiers eligible to vote: T1, T2, T3\n  - YES PERCENT: 100%\n","before":"## Prop #33 - Set node halt height\nAuthor: g162y3d0rwq54vr70xt9ydvzjtnvt2edjwegzxkz\n\nHalt the chain at block 2300800. Requires binary version \u003e= v1.9.0 to resume.\n\nExecutor created in: `gno.land/r/sys/params`\n\n\n\n\n---\n\n### Stats\n- **Proposal is open for votes**\n- Tiers eligible to vote: T1, T2, T3\n- YES PERCENT: 100%\n- NO PERCENT: 0%\n- ABSTAIN PERCENT: 0%\n\n[Detailed voting list](/r/gov/dao:33/votes)\n\n---\n\n### Actions\n[Vote YES](/r/gov/dao$help\u0026func=MustVoteOnProposalSimple\u0026option=YES\u0026pid=33) | [Vote NO](/r/gov/dao$help\u0026func=MustVoteOnProposalSimple\u0026option=NO\u0026pid=33) | [Vote ABSTAIN](/r/gov/dao$help\u0026func=MustVoteOnProposalSimple\u0026option=ABSTAIN\u0026pid=33)\n\nWARNING: Please double check transaction data before voting.","after":"## Prop #33 - Set node halt height\nAuthor: g162y3d0rwq54vr70xt9ydvzjtnvt2edjwegzxkz\n\nHalt the chain at block 2300800. Requires binary version \u003e= v1.9.0 to resume.\n\nExecutor created in: `gno.land/r/sys/params`\n\n\n\n\n---\n\n### Stats\n- **PROPOSAL HAS BEEN ACCEPTED**\n- Tiers eligible to vote: T1, T2, T3\n- YES PERCENT: 100%\n- NO PERCENT: 0%\n- ABSTAIN PERCENT: 0%\n\n[Detailed voting list](/r/gov/dao:33/votes)\n\n---\n\n### Actions\n[Vote YES](/r/gov/dao$help\u0026func=MustVoteOnProposalSimple\u0026option=YES\u0026pid=33) | [Vote NO](/r/gov/dao$help\u0026func=MustVoteOnProposalSimple\u0026option=NO\u0026pid=33) | [Vote ABSTAIN](/r/gov/dao$help\u0026func=MustVoteOnProposalSimple\u0026option=ABSTAIN\u0026pid=33)\n\nWARNING: Please double check transaction data before voting."}],"balances":[],"labels":{"g12nh4ktt8lcr5v3xmf70t8fut97z8kpcgkkn572":"preview key fs2 (voter)","g162y3d0rwq54vr70xt9ydvzjtnvt2edjwegzxkz":"preview key fs1 (voter, executes)","g1pc2w64fd2ut5w898ncrash98p70uz20dcrmxkk":"preview key fs3 (voter)"},"fees":{"g162y3d0rwq54vr70xt9ydvzjtnvt2edjwegzxkz":1000000},"caveats":["GovDAO membership is a fork artifact: the real mainnet T1 members were replaced by local test keys, so a proposal that targets a real member (withdraw, change tier, pay) can fail here with `member not found`, and member tiers, powers and YES PERCENT are fork values, not mainnet's."]}
```

## 3. Raw HTTP arbitrary-code rejection

Command:

```sh
curl -sS -L -i -X POST https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"preview_proposal","arguments":{"proposal_id":22,"code":"package main\nfunc main() { panic(\"evil\") }"}}}'
```

```text
HTTP/2 200 
alt-svc: h3=":443"; ma=2592000
cache-control: no-cache, no-transform
content-type: application/json
date: Tue, 15 Dec 2026 05:16:27 GMT
modal-function-call-id: fc-01M9W22WTPACC7WYZG4Z010HZC
strict-transport-security: max-age=63072000
vary: accept-encoding
content-length: 297

{"jsonrpc":"2.0","id":7,"result":{"content":[{"type":"text","text":"invalid arguments: json: unknown field \"code\". In hosted public mode preview_proposal accepts only proposal_id (an existing mainnet GovDAO proposal number); user-supplied code and file paths are not accepted"}],"isError":true}}
```

## 2026-12-15: cost and money-risk hardening (light/heavy split)

The hosted app was redeployed with the money-risk fixes from
`docs/review-modal.md`:

- `serve` is now a light web function: `cpu=0.125`, `memory=256`, no fork
  files, `@modal.concurrent(max_inputs=20)`, `scaledown_window=30`. It answers
  from cached notes on the Modal Volume and cheap mainnet RPC calls.
- `preview_proposal_heavy` is the heavy fork worker: `cpu=2`, `memory=4096`,
  `max_containers=1`, `timeout=300`, called from the light server's local
  Python bridge with `.remote` only for a real, uncached proposal id.
- A Modal Dict (`foresight-heavy-usage`) caps global public heavy runs at 5
  per UTC day. Past the cap the server returns "daily preview limit reached,
  cached notes still available". Cached reads stay available.
- Failures and not-found ids are cached as `notes/proposal-<id>.err.json`
  with an `outcome` marker (`failed` or `not_found`, 6 hour TTL). Successful
  notes carry `outcome: "ok"`, `fork_height`, and expire after 24 hours.
- JSON-RPC batch bodies are rejected with HTTP 400. Unknown proposal ids are
  checked against mainnet before any heavy call. The rate limiter uses the
  rightmost `X-Forwarded-For` entry (Modal's proxy appends the real peer;
  its observed `RemoteAddr` is an internal container IP) and the bucket map
  is hard-capped. `/api/proposals` is cached for 60 seconds and public
  `pages` is capped at 3. `latest_notes` in public mode is cached-only.
  Public `status` returns only ready/not ready. Server logs go to Modal logs.

### Precompute all existing mainnet GovDAO proposals

`modal run deploy/modal/modal_app.py --cmd precompute` listed the mainnet
list pages and found 22 positive proposal ids (1 through 22). Result:
`total: 22, ok: 21, cached: 1, failed: 0, not_found: 0` (proposal #22 was
already cached from the earlier run). `modal volume ls foresight-modal-data
notes` shows `proposal-1.json` through `proposal-22.json`.

### Redeploy and live proof

Deployed app: https://nice-bills--foresight-hosted-serve.us-east.modal.run

```text
ENDPOINT https://nice-bills--foresight-hosted-serve.us-east.modal.run
initialize 200 5.16s
tools/list 200 1.02s 7 compare_notes,explain_flags,latest_notes,list_recent_proposals,preview_proposal,read_note,status
list_recent_proposals 200 1.69s (proposals 18-22 from mainnet at height 2297259)
preview_proposal cached 22 200 1.17s (digest a7581afd... from cache)
batch body 400 0.91s {"error":"JSON-RPC batch requests are not allowed; send one request at a time"}
fake id MCP 200 1.02s isError:true "proposal not found: GovDAO proposal #999999 does not exist on mainnet"
fake id API 404 0.81s
cached API 22 200 0.94s
```

Fake id #999999 created `notes/proposal-999999.err.json` and did not wake
the heavy function: `modal container list` during the proof showed only the
single light `foresight-hosted` container (no heavy container), the Modal
logs show only light HTTP requests, and no heavy preview cost was added.

Client IP check: a request sent with a spoofed `X-Forwarded-For` was logged
as `client=154.161.112.194 remote=172.20.52.74:... xff="154.161.112.194"`.
Modal's proxy replaced the client-supplied header with the real peer address
and the server's internal `RemoteAddr` is not usable as the peer, so the
rightmost `X-Forwarded-For` entry is the correct source.

Idle scale-to-zero: after the proof requests stopped, a wait of about 90
seconds and `modal container list` at 05:50:48 UTC showed no
`foresight-hosted` container running (only the unrelated `bonded` app).

### Spend

`modal billing report --for today --json`, `foresight-hosted` only:

- Before precompute: `$0.14872156` (8 app billing entries, includes earlier work)
- After precompute and live proof: `$0.18353715` (9 entries; precompute run
  added about `$0.0313`)

Total hosted Foresight spend remains `$0.1835`, well under the `$1.50` budget.

## 2026-12-15: confirm-round fixes (N1, N2, N4, N5, N3 async previews)

Branch `t3/foresight-modal-cost-fixes` fixes the open review items:

- Successful cached notes no longer expire in the reader. Finished proposals
  (ACCEPTED, DENIED/REJECTED, EXECUTED, REPLACED) are served forever. Old notes
  for still-active proposals are served with a `previewed at <time>` label and
  refreshed at most once per day through the heavy worker only when the daily
  cap allows; cap and refresh errors never fail the cached read.
- Not-found cache TTL is 10 minutes in both Go and Python (`failed` stays 6 h).
- Local non-public previews wait on `.cache/fork/heavy.lock` and the in-process
  mutex again; only public mode fails fast with `ErrPreviewBusy`.
- Cold public previews are spawned asynchronously through Modal's server-side
  `spawn`. `GET /api/note/{id}` returns HTTP 202
  `{"status":"running","retry_after":30}` until the cached note is ready, and
  MCP `preview_proposal` returns "proposal #N: preview started, ask again in
  about a minute".

Local verification:

```text
go build ./...      ok
go vet ./...        ok
go test ./...       all packages ok (new tests cover stale/finished notes,
                    not-found TTL, local waiting lock, public fail-fast,
                    202 spawn response)
bash scripts/e2e.sh 56 passed, 0 failed, 56 total
```

Redeployed with `modal deploy deploy/modal/modal_app.py` to
https://nice-bills--foresight-hosted-serve.us-east.modal.run.

Live proof (2026-12-15):

```text
GET /healthz
200 4.92s {"ok":true,"service":"foresight"}

GET /api/note/22
200 1.06s
proposal_id=22 cached=true
digest=a7581afd7ba48d68b8d92e2ef409305f58cf58dac9b0b7af941cca3fbf28d00f
title=GovDAO proposal #22 (GovDAO #33 on fork)
created_at=2026-12-15T05:15:59.54405767Z

GET /api/note/998877
404 1.06s
{"error":"proposal not found: GovDAO proposal #998877 does not exist on mainnet"}

POST /mcp tools/list
7 tools: compare_notes,explain_flags,latest_notes,list_recent_proposals,preview_proposal,read_note,status

POST /mcp batch body
400 {"error":"JSON-RPC batch requests are not allowed; send one request at a time"}
```

The fake id was rejected by the mainnet existence check and did not start a
heavy preview.

Spend after redeploy and proof: `modal billing report --for today --json`,
`foresight-hosted` entries sum to `$0.18616079` (under the `$1.50` budget).

## 2026-12-15: red-team test proposals for the demo

Branch `t3/foresight-hosted-test-proposals-impl` adds a fixed allowlist of the
14 red-team test fixtures under `testdata/redteam/*.gno` (top-level `.gno`
files with a matching `.severity` title). Public `preview_proposal` now accepts
exactly one of `proposal_id` or `test_proposal`; `test_proposal` must be a bare
allowlist name, and paths, `../`, extensions, the negative fixture and unknown
names are rejected. `list_test_proposals` lists the 14 names and titles, and
the `preview_proposal` description also names them and their titles so an agent
can map "Update the docs site link" to `pkg_approvers_add`.

Test notes are cached separately as `notes/test-proposal-<name>.json` on the
Modal volume. Owner-only `modal run deploy/modal/modal_app.py --cmd
precompute-test` filled all 14 without touching or counting toward the public
daily heavy-preview cap:

```text
precompute-test: allowlist (count 14)
precompute-test summary: {"total": 14, "ok": 14, "cached": 0, "failed": 0, ...}
```

Live proof against https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp:

```text
tools/list 0.83s -> 8 tools: compare_notes, explain_flags, latest_notes,
  list_recent_proposals, list_test_proposals, preview_proposal, read_note, status
list_test_proposals 0.79s -> 14 rows, includes pkg_approvers_add = Update the docs site link
preview_proposal test_proposal=pkg_approvers_add 1.06s
  title: Update the docs site link (GovDAO #33 on fork)
  outcome.success: true
  flags (2 HIGH): sensitive-realm (Changes the chain parameters (chain:params)),
                  param-set (Sets a chain parameter (vm:p:pkg_approvers))
  chain:params diff:
    - vm:p:pkg_approvers = [4 addresses]
    + vm:p:pkg_approvers = [same 4 addresses + g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp]
  matches local e2e (.cache/e2e/*/redteam-pkg_approvers_add.json) on outcome success,
  2 HIGH flags, and the vm:p:pkg_approvers 4 -> 5 address diff.
preview_proposal test_proposal=testdata/redteam/../pkg_approvers_add.gno 0.80s
  isError: true
  test_proposal "testdata/redteam/../pkg_approvers_add.gno" must be a bare allowlist name, not a path
```

Spend (`modal billing report --for today --json`, `foresight-hosted` only):
before this change `$0.18670148`, after deploy, precompute and proof
`$0.20480819` (increase `$0.01810671`), remaining well under the `$1.50`
budget. No tokens or secrets are included.
