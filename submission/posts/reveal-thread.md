# Reveal thread (draft, do not post until the owner decides)

Default timing from the pack's plan: the last 1 to 2 days before the deadline (2026-12-18 01:00 UTC), or after submitting. Post from the owner's own account. Nothing here has been posted.

Before posting: fill the TODO links, re-check every number against the file named in brackets, and attach the images named in each post. Character counts are at the bottom of each post.

---

**1/6**
```
Before you vote YES on a Gno GovDAO proposal, what do you actually see? A title and a description. The code that runs is somewhere else.

I built Foresight over two weeks for the Gnome Tavern hackathon. It runs the proposal first and shows what it changes. Thread:
```
Image: `video/out/thumbnail.png`.

**2/6**
```
Day 1 was 29 Nov: an idea and a spec. 1 Dec: the first preview ran end to end on a local copy of gno.land mainnet, in 16 seconds.

The idea: build the note from what changed (pages, balances, validators), not from what the proposal says it does.
```
[build-log.md: 2026-11-29, 2026-12-01]

**3/6**
```
The demo: "Set validator moul to voting power 1". Foresight says it succeeds, raises 2 HIGH flags, and shows one validator's power going 60 → 1 on the local copy. 0 balances change. No mainnet transaction is sent.
```
Image: a frame of the film at about 0:45 (the diff). [docs/live/2026-12-08/proposal-moul-power-1.md, fresh run 2026-12-12 matched]

**4/6**
```
How close is the local copy? I replayed all 351,124 mainnet transactions and graded each against what mainnet did: 95.14% same outcome, 92.88% gas within 1%, exact gas 0%.

Most are plain sends. On smart-contract calls it is 87.02%. It is close, not exact.
```
[docs/mainnet-judge.md]

**5/6**
```
I also wrote 14 disguised attack proposals (hidden authority grants, a split treasury drain, a halt in disguise). The end-to-end suite passes 56/56, and each attack is flagged HIGH.

Where it is weak: guessing failures. 61.18% precision, against 56.00% for always saying "fail".
```
[docs/e2e-results.md, docs/mainnet-judge.md Target 3]

**6/6**
```
Not done yet: no web UI, no outside users, and mainnet is not live yet (the notes realm is live on the gno.land testnet with two notes). Code and the 87 s film: https://github.com/nice-bills/foresight  TODO: YouTube link
```
[deployment-proof.md, traction.md] Update this post if mainnet or testnet status changes before you post: say only what is true that day.

---

## Optional 7th post (only if it is true when posted)

```
The notes realm is live on gno.land: TODO link. Voters can read a Foresight note in gnoweb and re-run it to check its digest.
```
Use only after the realm loads and holds at least one real note.

## Character counts

- Post 1: 264 characters
- Post 2: 245 characters
- Post 3: 213 characters
- Post 4: 256 characters
- Post 5: 278 characters
- Post 6: 213 characters
- Optional 7th: 125 characters

(X/Twitter limit 280. Links count as 23. All posts are under it.)
