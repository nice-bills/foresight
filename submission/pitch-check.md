# Pitch check

Scores are my own estimate from the event's weights, not a prediction. README = commit bcda070 (local; the pushed repo still has the old README, see gap 1). Film = `video/out/foresight-demo.mp4`, 87 s. Date: 2026-12-12.

Weights: technical quality 40%, user appeal 20%, creativity 20%, docs and demo 20%.

## Scores

| Criterion (weight) | README | Film | Overall now | Needs a fix? |
|---|---:|---:|---:|---|
| Technical quality (40%) | 8 | 6 | **7** | Yes (under 8) |
| User appeal (20%) | 7 | 6 | **6** | Yes |
| Creativity (20%) | 8 | 8 | **8** | No |
| Docs and demo (20%) | 8.5 | 7.5 | **8** | Small fixes below |

Weighted: 7×0.4 + 6×0.2 + 8×0.2 + 8×0.2 = **7.2 / 10** now. If every fix below lands: about 8.1. The two biggest drivers are things only the owner can do: the mainnet deploy and the testnet approval.

## Technical quality: 7 (needs 8)

For: a real core, tested hard and measured on all of mainnet's history. 56/56 e2e, 14 red-team attacks, 351,124 txs replayed. Numbers come with their base rates and the misses.

Against, in order of cost:
1. **The required Gno component is not readable anywhere.** Both testnet deploys wait on the testnet's package checker (stalled since 2026-12-12 05:11Z; our paths are not on its list). The realm page returns 404.
2. **No mainnet deploy.** The event requires one, with the same key, and two lines at the top of Details. Not done: the wallet is empty.
3. **The Gno part is thin next to the Go part.** The notes realm does not import `pagediff`; the page diffs are made off chain. An honest README says so, but a judge may see "the real work is not on chain".
4. **No notes in the realm.** Even once approved, the page is empty.
5. Weak spots stated openly: exact gas 16.73%; VM calls 93.89% against 97.69% headline; 8,031 pass→fail (2,810 one unfunded account); failure prediction 8.07% against a 0.22% base rate (corpus: 61.18% against a 56.00% constant); shadow 12/20 where a constant also scores 20/20.

Fixes (cost order):
- Get the testnet approval and the mainnet deploy done and re-run [deployment-proof.md](deployment-proof.md) checks 1 to 4 and 7. Owner action; this alone is worth about +1.
- Post 2 or 3 real notes to the realm (the moul run, a halt proposal, one red-team note) so gnoweb shows real content. Needs the allowlisted key and the owner's go.
- Optional, if time: make `notes` import `pagediff` so the on-chain page uses it. Risk: a changed realm needs a redeploy and a new approval. Probably not worth it before the deadline. Do not touch it unless the deploy is still pending.

## User appeal: 6 (needs 8)

For: a clear first user (GovDAO voters), a one-line promise, a plain-words README block, an honest "Who uses this first" plan.

Against: **no UI, no outside user, no feedback**, and the full path needs Linux with systemd, about 2 GB per node and a heavy first build. A voter cannot try it in five minutes. The only way to "use" it is to read a note.

Fixes:
- Get 3 voters or realm developers to read one real note and answer three questions; record the answers in [traction.md](traction.md) (owner contacts people; this pack contacts no one). Even a short, mixed answer lifts this.
- Put one real note in the README as a link people can read without installing anything (the gnoweb note page, once the realm is approved).
- Be ready to say in Q&A that a hosted viewer is the next step and is not built.

## Creativity: 8

A "fiscal note" for a vote, built from effects rather than the proposal's words. A red-team set of disguised attacks. Mainnet as the judge, and a shadow scoreboard that grades the tool against what the chain did, published with its failures. The film's design idea (every cut is a diff) is distinctive. No fix needed. Do not oversell: it is not a first-of-its-kind claim, and the pack makes none.

## Docs and demo: 8

README: a plain-words block, the problem, how it works in five steps, a measured table with the misses next to it, a deployed table that says "waiting for approval", and a run guide with its rough edges. Strong and honest.

Film: clean, no voiceover (text carries it), the hook is the product's promise, the payoff is a real diff, and a 14-name red-team ledger. Weak points:
- The film never shows the Gno component working. The last frame only names a path. A judge scoring "genuine Gno component" from the video sees nothing.
- No face or voice, and no outside user. Fine for the format, but it adds no "someone wanted this" signal.
- Fork counter is staged (stated in [demo-script.md](demo-script.md)); fine as long as the video description says the run was recorded on 2026-12-08, which `YOUTUBE.md` does.

Fixes:
1. **Push the README.** The public repo (checked via `gh repo view`) was last pushed 2026-12-12 19:59Z and local `main` is 3 commits ahead (the README rewrite). Judges read what is pushed. Owner action, and Rule 6 says run the suite before any push.
2. Once the realm is approved, take one real screenshot of the gnoweb note page from the testnet and add it to the README and the Details body, replacing the local-chain screenshot. Then the claim "deployed and readable" is shown, not told.
3. If there is time for a 5 to 8 s addition to the film (optional): a still of the gnoweb page, once real. Do not mock one.
4. After upload, copy the YouTube link into the README top and the form.

## Honesty checks run on the pack

- No claim that the fork is exact. The film shows the "fork copy" caveat, and every place that cites a percentage says what it measures.
- Every precision number is next to its base rate (0.22% for the whole-mainnet replay; 56.00% constant and 0.27% at mainnet's rate for the corpus).
- Shadow mode's 12/20 is shown with the caveat that a constant note also scores 20/20.
- "Deployed" never means "live": the pack says "waiting for approval".
- Mainnet is TODO in every file, never written as done.
- No Gno.land logo or branding; the film's wordmark is plain type.
- No one outside the project is quoted.
