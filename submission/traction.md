# Traction

Honest version, as of 2026-12-16. No outside user has been contacted or quoted yet. On-chain deployment, live mainnet notes, hosted MCP, interactive MCP App card, and live website are shipped and verified; outside traction is still 0 and stated plainly.

## Outside people

| Measure | Count |
|---|---:|
| Outside users who ran Foresight | 0 |
| Sign-ups or waitlist entries | 0 |
| Quotes or written feedback from GovDAO members or voters | 0 |
| Quotes or feedback from realm developers | 0 |
| Public posts about the project | 0 (drafts exist in `posts/`, none sent) |
| GitHub stars | 0 |
| Notes published on mainnet (`gnoland-1`, by author key) | 5 (#10, #20, #21 ACTIVE, #22, #23) |
| Notes published on testnet (`onyx-1`, by author key) | 2 (#21, #31 on `notes/v1`; plus 2 on `notes/v0`) |
| External `Attest` calls on mainnet `notes/v1` | 0 |

Nobody outside the project has been asked for feedback yet, so there are no outside quotes to report. The owner decides who to ask and when; this pack contacted no one.

## Build timeline (real, from git)

Full dated list: [build-log.md](build-log.md). Short form:

| Date | What shipped |
|---|---|
| 2026-11-29 | Idea, plan, report engine, watcher, first Gno code, 778-tx backtest corpus |
| 2026-12-01 | First end-to-end preview on the mainnet fork (16 s) |
| 2026-12-07 | Any-tx preview, warm pool, watcher, red-team result, first core review |
| 2026-12-08 | 66 commits: review fixes, live runs, backtest with success control |
| 2026-12-09 | Mainnet judge (351,124 txs), shadow mode, 14-attack red-team corpus, e2e 56/56 |
| 2026-12-10 | Honesty pass: every precision published with its base rate |
| 2026-12-12 | Initial testnet deploys, README rewrite, first film, initial submission pack |
| 2026-12-14 | Testnet `notes/v1` live with on-chain `pagediff`, 2 real notes, MCP setup, landing page |
| 2026-12-15 | Hosted Modal MCP HTTP server + JSON API, Render website live, cached red-team test proposals, e2e 56/56 |
| 2026-12-16 | Upgraded `notes/v1` (live `r/gov/dao` reads, on-chain risk flags, `Attest`), **mainnet deploy live** (`pagediff/v0` + `notes/v1` + 5 GovDAO notes), interactive SEP-1865 MCP App card verified in `claude.ai`, v2 82 s film (`https://youtu.be/PMY5tnDRgtg`) |

## Internal evidence: measured runs

These are the author's own runs, not outside validation. Each is checkable in the repo or on chain.

| Run | Result | Date | Source |
|---|---|---|---|
| Mainnet package deploys (`gnoland-1`) | `pagediff/v0` (height 2326441) and `notes/v1` (height 2331675) passed GPAS and enabled | 2026-12-16 | [docs/deployments.md](../docs/deployments.md) |
| Mainnet GovDAO fiscal notes published | 5 real proposals (#10, #20, #21 ACTIVE, #22, #23), heights 2332626–2332640, HTTP 200 on gnoweb | 2026-12-16 | [docs/deployments.md](../docs/deployments.md) |
| Hosted MCP + interactive MCP App card | Live on Modal (`.../mcp`), rendered edge-to-edge inline in `claude.ai` with live Unified/Split diff | 2026-12-16 | [internal/mcpserver/ui_app.go](../internal/mcpserver/ui_app.go) |
| Website automated checks | 41/41 checks pass (desktop + mobile + reduced motion + live HTTP 200 links) | 2026-12-16 | `node web/check.mjs` |
| Replay of every mainnet tx, graded against mainnet | 351,124 txs; 97.69% same outcome; 95.74% gas within 1%; 16.73% exact gas; VM calls 93.89%, bank sends 99.88% | 2026-12-12 | [docs/mainnet-judge.md](../docs/mainnet-judge.md), `data/judge/summary.json` |
| End-to-end suite, real binary on a real fork | 56 passed, 0 failed; 14 red-team attacks each flagged HIGH | 2026-12-15 | [docs/e2e-results.md](../docs/e2e-results.md) |
| Backtest, "will this tx fail?", whole mainnet | 351,124 txs: precision 8.07% against a 0.22% base rate; recall 90.62%; false alarms 2.29% | 2026-12-12 | [docs/mainnet-judge.md](../docs/mainnet-judge.md) Target 3 |
| Backtest, "will this tx fail?", failure-heavy corpus | Precision 61.18% against a 56.00% always-fail baseline (1,350 judged); 0.27% at mainnet's real failure rate | 2026-12-10 | [docs/backtest-results.md](../docs/backtest-results.md) |
| Shadow mode on 20 executed GovDAO proposals | 12/20 outcomes confirmed. A constant "it executes" note also scores 20/20. No page, balance or flag claim confirmed. | 2026-12-09 | [docs/shadow.md](../docs/shadow.md) |
| Warm node vs cold node | 4.17 s warm hit against 21.8 to 22.2 s cold | 2026-12-08 | [docs/fast-preview.md](../docs/fast-preview.md) |

## What would add outside traction before 2026-12-18 01:00 UTC

The owner decides and does all outreach:
1. Share the live mainnet notes page (`https://gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1`) or hosted MCP URL (`https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp`) with 2–3 GovDAO voters / Gno builders in Discord and record any real feedback (or an outside `Attest` tx).
2. Post the updated launch post or reveal thread from [posts/](posts/).
