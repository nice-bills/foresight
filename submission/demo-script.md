# Demo script: what the film shows

The film is already made: `video/out/foresight-demo.mp4`, 87.0 s, 1920×1080, 30 fps (probed 2026-12-12). It has **no voiceover**. Typed text, diffs and stamped labels carry it, plus music and sound effects (all CC0, credits in `video/YOUTUBE.md`). This script matches the film as built, from `video/STORYBOARD.md`, `video/BRIEF.md` and `video/anim/timeline.js`. Upload is the owner's job (unlisted YouTube). The title, description, chapters and tags are in `video/YOUTUBE.md`, and the thumbnail is `video/out/thumbnail.png` (1280×720).

Video length limit: not found in the repo's notes on the rules. Check the form. At 87 s there is room under any limit I would expect, but this is unchecked.

## Beat sheet

Times are scene starts from `video/anim/timeline.js`; chapters in `YOUTUBE.md` round them (0:00, 0:21, 0:39, 0:58, 1:17).

| # | Time | Length | What is on screen (every string is real tool output or a repo quote) | Sound |
|---|---|---|---|---|
| 1 Hook | 0:00 to 0:09 | 9.0 s | The real proposal title, "Set validator moul to voting power 1", types at poster size. Then: **"See what a proposal changes, before anyone votes."** Source line: the proposal's `.gno` file path. | Key clicks; a low hit as "changes" turns red (5.9 s). |
| 2 Problem | 0:09 to 0:21.5 | 12.5 s | The real proposal body (`testdata/proposals/h486402_…gno`, lines 22 to 39). Line 31, the call that sets validator power to 1, lights red. Headline: "The page shows the title. The code is somewhere else." Quote, cited to `docs/redteam-result.md`: "A GovDAO proposal page shows its title, its description and the executor's String() text. The code behind the executor is not on that page." | A dry tick on line 31 (11.3 s). |
| 3 Solution | 0:21.5 to 0:39 | 17.5 s | The command types itself: `./bin/foresight preview -proposal testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno -title "Set validator moul to voting power 1"`. A height counter rolls to 1,910,654 (see "What is staged" below). Then **"Result: succeeds (gas 28571120, simulated at height 1910654)"**. Caption: "The proposal really runs. 21.8 s on one cold node. No mainnet transaction is signed or sent." | Enter (30.0 s), counter roll, a pop on the result (34.0 s). |
| 4 Payoff | 0:39 to 0:58.5 | 19.5 s | Two stamped chips: **HIGH** "Changes the consensus validator set (chain:validators)" and **HIGH** "Changes the validator set (gno.land/r/sys/validators/v0:)". Then the real diff hunk `### chain:validators (changed, +1 −1)`: `power 60` struck through in red, `power 1` in green. "Balances changed: 0". Caveat on screen: "Fork copy. Member tiers, YES percentages and validator powers are the copy's, not mainnet's." | Stamp at 41.35 s and 42.45 s (the two biggest hits), strike at 45.6 s, soft pop at 46.95 s. |
| 5 Trust | 0:58.5 to 1:17 | 18.5 s | "How close is the replay to mainnet? Measured." **351,124** mainnet transactions "every one replayed at its own height and graded against mainnet". **95.14%** same outcome as mainnet. **92.88%** gas within 1% of mainnet. Then **56 / 56 pass**, "including 14 red-team attack proposals, each caught HIGH", with the 14 attack names listed and tagged HIGH one by one. | Count-up bed, soft pops, 14 small stamps (69.0 to 73.5 s). |
| 6 CTA | 1:17 to 1:27 | 10.0 s | "Foresight". "Read the **effects**, not the title." `github.com/nice-bills/foresight`. Small print: "CLI + markdown/JSON notes. Notes realm deployed to Gno testnet (onyx-1): gno.land/r/g15fy6…/foresight/notes/v0". Holds about 3 s. | Music resolves; last hit under the URL underline (81.8 s). |

Total: 87.0 s. The shortest beat is 9 s, and text holds at least 0.8 s after it lands.

## About the "product working" part (beats 3 and 4)

- It is **real recorded CLI output**, not a mock. The note text comes from `docs/live/2026-12-08/proposal-moul-power-1.md` (run on 2026-12-08: result succeeds, 2 HIGH flags, validator power 60 → 1, balances changed 0, 21.8 s cold).
- **A fresh run on 2026-12-12 (about 20:30 UTC) confirmed it**: same command, same 2 HIGH flags, same 60 → 1, 0 balances changed, same gas (28571120). Differences: the run was GovDAO #31 on the fork, at height 1910659, and took 19.8 s in total. The film keeps the 2026-12-08 numbers (height 1910654, 21.8 s). The fresh output is in `.scratch/video/moul.out` (local, not committed).
- It is **not** a run against the deployed realm. The film does not show the notes realm rendering, because the testnet has not approved it. It only names the path on the last frame.

## What is staged (say it if asked)

- The fork-height counter in beat 3 is a visual device. The tool does not replay blocks during the run. Of the 21.8 s, about 13.9 s is the node starting (`docs/live/2026-12-08/04-moul-power-1.md`).
- The film is an animated, typeset rendering of real text. It is not a screen recording of a terminal, and it has no mock GovDAO or gnoweb page.
- The design is a guess (a "fiscal note" paper-and-ink look); the project has no logo. No Gno.land logo or branding is used.

## If the video is cut for time

Keep beats 1, 4 and 6 (about 38 s). Beat 4 is the payoff; beat 6 is the repo link.

## Before upload (owner)

1. Watch the mp4 once with sound. Check the music and the stamp hits against `video/SOUND-SOURCES.md`.
2. Upload as unlisted YouTube. Use the title, description, chapters and tags in `video/YOUTUBE.md`, and `video/out/thumbnail.png`.
3. Put the YouTube link in the form's Video field (see [form-answers.md](form-answers.md)).
4. The film's last frame says the realm is "deployed to Gno testnet". True as a deploy, not yet readable. If the testnet is still unapproved at upload time, keep the line as is: it says "deployed", not "live".
5. If the mainnet deploy lands before upload, consider re-cutting the last frame to name it. Optional.
