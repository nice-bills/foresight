# Traction

Honest version, as of 2026-12-12. There is no outside traction yet. This file says so with zeros and does not pad it.

## Outside people

| Measure | Count |
|---|---:|
| Outside users who ran Foresight | 0 |
| Sign-ups or waitlist entries | 0 |
| Quotes or written feedback from GovDAO members or voters | 0 |
| Quotes or feedback from realm developers | 0 |
| Notes posted to the notes realm, on any network | 0 |
| Proposals previewed by someone other than the author | 0 |
| Public posts about the project | 0 (drafts exist in `posts/`, none sent) |
| GitHub stars | 0 (checked 2026-12-12) |
| Mainnet or testnet transactions that use the realm | 0 (the realm is not live on either network; see [deployment-proof.md](deployment-proof.md)) |

Nobody outside the project has been asked for feedback, so there are no answers to report. A feedback sheet was not made. The user decides who to ask and when; this pack contacted no one.

## Build timeline (real, from git)

143 commits between 2026-11-29 and 2026-12-12. Full dated list: [build-log.md](build-log.md). Short form:

| Date | What shipped |
|---|---|
| 2026-11-29 | Idea, plan, report engine, watcher, first Gno code, 778-tx backtest corpus |
| 2026-12-01 | First end-to-end preview on the mainnet fork (16 s) |
| 2026-12-07 | Any-tx preview, warm pool, watcher, red-team result, first core review |
| 2026-12-08 | 66 commits: review fixes, live runs, backtest with success control |
| 2026-12-09 | Mainnet judge (351,124 txs), shadow mode, 14-attack red-team corpus, e2e 56/56 |
| 2026-12-10 | Honesty pass: every precision published with its base rate |
| 2026-12-12 | Testnet deploys, README, demo film, this pack |

## Internal evidence: measured runs

These are the author's own runs, not outside validation. Each is checkable in the repo.

| Run | Result | Date | Source |
|---|---|---|---|
| Replay of every mainnet tx, graded against mainnet | 351,124 txs; 97.69% same outcome; 95.74% gas within 1%; 16.73% exact gas; VM calls 93.89%, bank sends 99.88% | 2026-12-12 | [docs/mainnet-judge.md](../docs/mainnet-judge.md), `data/judge/summary.json` |
| End-to-end suite, real binary on a real fork | 56 passed, 0 failed; 14 red-team attacks each flagged HIGH | 2026-12-09 | [docs/e2e-results.md](../docs/e2e-results.md) |
| Backtest, "will this tx fail?", whole mainnet | 351,124 txs: precision 8.07% against a 0.22% base rate (always-fail also 0.22%); recall 90.62%; false alarms 2.29% | 2026-12-12 | [docs/mainnet-judge.md](../docs/mainnet-judge.md) Target 3, `data/judge/summary.json` |
| Backtest, "will this tx fail?", failure-heavy corpus | Precision 61.18% against a 56.00% always-fail baseline (1,350 judged); 0.27% at mainnet's real failure rate; false alarms 60.4% | 2026-12-10 | [docs/mainnet-judge.md](../docs/mainnet-judge.md) Target 3, [docs/backtest-results.md](../docs/backtest-results.md) |
| Shadow mode on 20 executed GovDAO proposals | 12/20 outcomes confirmed. Eight misses are explained by the fork or its base. A constant "it executes" note also scores 20/20. No page, balance or flag claim confirmed. | 2026-12-09 | [docs/shadow.md](../docs/shadow.md) |
| Live demo run, "Set validator moul to voting power 1" | succeeds, 2 HIGH, validator power 60 → 1, balances changed 0, 21.8 s cold | 2026-12-08 | [docs/live/2026-12-08/04-moul-power-1.md](../docs/live/2026-12-08/04-moul-power-1.md) |
| Same run, fresh | same 2 HIGH flags, same 60 → 1, total 19.8 s | 2026-12-12 | local file `.scratch/video/moul.out` (not committed) |
| Watcher on the 5 latest proposals | 5/5 previewed, 0 failed, 2 m 19 s | 2026-12-08 | [docs/live/2026-12-08/06-watch.md](../docs/live/2026-12-08/06-watch.md) |
| Warm node | 4.17 s warm hit against 21.8 to 22.2 s cold | 2026-12-08 | [docs/fast-preview.md](../docs/fast-preview.md) |

Reviews by an AI reviewer (Opus), three rounds, are in `docs/review-opus*.md`. They were requested by the author and are internal, not user feedback.

## What would change this

Ranked by points it could earn before 2026-12-18 01:00 UTC. The user decides and does all outreach.
1. Show 2 or 3 real GovDAO proposals' notes to a few voters and ask three questions (would you read this before voting; what did it get wrong; what is missing). Record each answer with date and source.
2. Post 2 or 3 real notes to the realm once it is enabled, so the page is not empty.
3. Post the reveal thread (drafts in [posts/](posts/)).
