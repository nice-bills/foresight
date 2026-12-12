# Foresight demo film: storyboard

Board stage only, made 2026-12-12. Stills: `video/frames/f1.png` … `f6.png`, sheet `video/frames/sheet.png`, HTML sources `video/frames/src/`. Nothing animated, nothing published, nothing committed. Brief: `BRIEF.md`.

## Hook

Three hook types, weighed:
1. **Provocation:** "You vote on a title. The code runs." Provable from the repo (the proposal page shows title, description and `String()` text; the code lives in the creating tx). But it points a finger at GovDAO's own page, and gno.land people are the judges. Kept as the *problem* beat, not the hook.
2. **Bold promise:** "See what a proposal changes, before anyone votes." The film proves it with one real run (moul, 60 → 1, 2 HIGH) and backs it with real numbers (351,124 / 95.14% / 92.88% / 56/56).
3. **Story:** a voter who almost signed something bad. No footage, no real incident to point to, and the brand doesn't live there. Rejected.

**Picked: bold promise.**

> **Hook line: "See what a proposal changes, before anyone votes."**

## Retention arc
Hook (the title alone) → problem (the title is all the page shows; the code is elsewhere) → solution (one command, run on a local fork) → payoff (the diff: power 60 → 1, two HIGH flags, balances 0) → trust (measured fork accuracy, 56/56, 14 red-team attacks) → CTA (repo).

## Beats (about 78 s)

| # | Time | Visual | Motion move | On-screen text | Sound cue |
|---|---|---|---|---|---|
| 1 Hook | 0:00-0:08 | Paper. The real proposal title in huge serif, red caret. | **Typed text** (remix: *swap the scale*, the title types at poster size). The caret overshoots one char, snaps back, blinks twice; then the hook line slides up under it. Hero move in the first second: the first word slams in at 108% and settles. | "Set validator moul to voting power 1" / "See what a proposal changes, before anyone votes." | Real keyboard foley per letter (3-6 takes, varied); soft low hit as "changes" turns red. |
| 2 Problem | 0:08-0:20 | Ink. The real proposal body (`h486402…gno`, lines 22-39, description arg elided as "…") beside the redteam-result quote. | **Diff wipe** in from f1 (signature). Code scrolls slowly up; line 31 (`NewValoperChange(... , 1)`) lights red, the gutter "−" lands on it. Then the serif headline sets in two lines. | "The page shows the title. The code is somewhere else." + quote, cited `docs/redteam-result.md` | Music bed enters low; a dry tick when line 31 lights. |
| 3 Solution | 0:20-0:34 | Paper. The real command, then the fork height as the hero object. | Command **types itself** at reading speed. No spinner: the height counter rolls up to **1,910,654**. This is a visual device only: the tool does not replay blocks during the run (the real split is node up 13.9 s of 21.8 s, per `04-moul-power-1.md`). Then the `Result: succeeds` line pops. Small "21.8 s" caption. | `$ ./bin/foresight preview -proposal …h486402….gno -title "…"` / "Result: succeeds (gas 28571120, simulated at height 1910654)" / "The proposal really runs. 21.8 s on one cold node. No mainnet transaction is signed or sent." | Counter: low mechanical tick bed (split-flap foley), stops dead on the number; a short silence. |
| 4 Payoff | 0:34-0:52 | Ink. Two HIGH chips, then the `chain:validators` diff hunk, cropped huge. | **Hold / breath beat** (0.5 s near-empty) then **confirmation pop** remixed (*make it literal*): each HIGH chip stamps down (0→108→100%). Then the "−" row slides in red, "60" gets struck through; the "+" row slides in green with "1". "Balances changed 0" settles last. | HIGH flags verbatim; diff rows verbatim; "Balances changed 0"; "Fork copy. … validator powers are the copy's, not mainnet's." | The two biggest hits: a rubber-stamp foley + low body + room tail on each HIGH (sub layer); a paper-tear/strike on "60"; music ducks 4-6 dB. |
| 5 Trust | 0:52-1:08 | Paper. 351,124 hero number; 95.14% and 92.88%; right column, 56/56 and the 14 red-team names each tagged HIGH. | **Data beat**, in two halves: the left side lands first and holds (351,124 counts up, then the two percentages one per bar); only then does the right column come in, as the red-team ledger fills row by row, each HIGH tag a tiny stamp (varied takes, quieter than f4). | "How close is the replay to mainnet? Measured." / "351,124 mainnet transactions, every one replayed at its own height and graded against mainnet" / "95.14% same outcome as mainnet" / "92.88% gas within 1% of mainnet" / "56 / 56 pass, including 14 red-team attack proposals, each caught HIGH" | Count-up ticks; 14 soft stamps (round-robin, ±5% pitch). |
| 6 CTA | 1:08-1:18 | Ink. Wordmark, tagline, repo URL, testnet line. | Diff wipe with a "+" only (the film ends on an addition). The URL underline draws left to right; hold 3 s. | "Foresight" / "Read the effects, not the title." / "github.com/nice-bills/foresight" / "CLI + markdown/JSON notes. Notes realm deployed to Gno testnet (onyx-1): gno.land/r/g15fy6…/foresight/notes/v0" | Music resolves; one last soft hit under the underline; tail ≥1 s. |

Under each frame (what moves, and how it hands on):
- **f1** — title types, hook line rises; the title line turns into a red "−" row and wipes into f2's code.
- **f2** — code scrolls, line 31 lights red; the red line becomes a "+" green command line that wipes into f3.
- **f3** — command types, height counts up, result pops; the green Result line wipes into f4's diff.
- **f4** — HIGH chips stamp, the −/+ rows slide in; the "+ power 1" row grows into the f5 ground.
- **f5** — numbers count up, the ledger fills; the last HIGH row wipes to ink for f6.
- **f6** — wordmark sets, URL underline draws, hold.

## Creative direction
**Pacing:** slow and readable, about 1 cut per 10 s (near the brand median of 1.85, on the calm side). Text holds at least 0.8 s after it lands. It is fast only in two places: the typing in f1/f3 and the count-ups in f5. It holds hardest on f4, the payoff, which gets 18 s and a real silence before the first HIGH stamp. The music hits land on three things only: the HIGH stamps, the "60 → 1" strike and the CTA underline. **Signature transition: the diff wipe.** Every cut is a diff: the outgoing frame's key line turns red with a "−" in the gutter and slides out, and the incoming frame arrives as a green "+" line. The film is literally a diff of itself, the same object the product prints. **Recurring visual device:** the left diff gutter (a hairline, a line number, and a "−" or "+" mark), in every frame at the same x, and it never moves. The grounds alternate paper and ink by beat (colour field per section, light/dark contrast between neighbours). Diff red and diff green are the only saturated colours, and red only ever means "removed" or "HIGH".

## UI sources (every on-screen string)

| Frame | On-screen piece | Source | Date |
|---|---|---|---|
| f1 | proposal title; file path | `testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno` | in repo |
| f1 | hook line | written for the film (claim backed by the run below) | 2026-12-12 |
| f2 | code excerpt, lines 22-39 (description arg shown as "…"); line 31 highlight | same `.gno` file | in repo |
| f2 | quote | `docs/redteam-result.md` ("The attack" section) | 2026-12-07/08 |
| f3 | command line | `docs/live/2026-12-08/04-moul-power-1.md` | run 2026-12-08 |
| f3 | "Result: succeeds (gas 28571120, simulated at height 1910654)" | `docs/live/2026-12-08/proposal-moul-power-1.md` (printed by `internal/report/note.go` `Markdown()`) | run 2026-12-08 |
| f3 | 21.8 s cold; "No mainnet transaction is signed or sent" | `04-moul-power-1.md`; `docs/live/2026-12-08/README.md` | 2026-12-08 |
| f4 | 2 HIGH flags, diff hunk, `### chain:validators (changed, +1 −1)`, Balances changed: 0, Fork copy line | `proposal-moul-power-1.md` | run 2026-12-08 |
| f5 | 351,124 / 95.14% / 92.88% within 1% | `README.md` table; `docs/mainnet-judge.md` | 2026-12-10 README |
| f5 | 56/56, 14 red-team names each HIGH | `docs/e2e-results.md` | 2026-12-09 |
| f6 | repo URL, testnet realm path | the brief (owner) | — |

`.scratch/video/moul.out` was still empty (0 bytes) at the final capture, so every frame uses the 2026-12-08 recorded run. If a fresh run lands, swap in its text and its date in f3 and f4.

Wording guards used: the fork is never called exact; "60 → 1" is labelled as being on the local fork, with the note's own Fork copy caveat on screen. The diff address (`g1g0yrm…`) is not captioned as the operator address in the proposal (`g1manfred…`). There is no gnoweb or GovDAO page mock, and the notes realm is shown only as a path with "deployed to Gno testnet".

## Sound plan (to fetch later, nothing downloaded)
- **Music:** one calm, low-end-heavy instrumental bed (piano or felt-keys plus sub pulse, 80-100 BPM, a clean bar grid). Search **Pixabay Music** (Pixabay Content License: commercial use, no attribution) with "minimal piano tension", "ambient documentary pulse". Check the licence on the page at download.
- **Foley / hero sounds (lossless WAV):** **Sonniss #GameAudioGDC bundles** (royalty-free, commercial, no attribution) for the rubber stamp, paper strike, mechanical counter and room tails. **Freesound with the CC0 filter only** for keyboard typing (several takes), split-flap / counter ticks and room tone. Search terms: "rubber stamp", "mechanical keyboard typing", "split flap", "paper tear short", "room tone quiet".
- **Pixabay sound effects** are for sweeteners only. Kenney and Mixkit are for scratch only; free UI packs never go on hero moments.
- **Hits that must land:** (1) "changes" turns red in f1, (2) HIGH stamp #1 and (3) HIGH stamp #2 in f4, (4) the "60" strike, (5) the CTA underline. Sub layer only on 2-4. A real 0.5 s silence before (2).
- **Mix target:** about −16 LUFS integrated, ≤ −1 dBTP, 14-16 dB peak-to-loudness. Duck the music 4-6 dB around the hero hits. One shared room reverb on the SFX bus. Typing and stamps use 3-6 takes with ±3-8% pitch scatter.

## Preflight checklist (run on the board, 2026-12-12)
- [x] **Hook:** the first second is a hero move: the first word slams in at 108% and settles, then the caret types on. Not a fade-in.
- [n/a] **Character drives UI:** there is no mascot. The actor is the user's command (typed in f3) and the gutter mark. Board stage; revisit if the owner wants a character.
- [n/a] **Approval shown:** nothing sends, books or buys. The film says no mainnet tx is signed or sent.
- [x] **No generic progress UI:** no spinner for the 21.8 s run. The fork height counter is the waiting object. HIGH flags are stamps, not checkmarks; 56/56 is a ledger of named attacks, not a bar.
- [n/a] **3D is real:** no 3D. Everything is flat type and real text (Blender is not installed and nothing moves in depth).
- [x] **Intro composition:** the hero object (the title, then the diff hunk) enters at the centre of attention with negative space. ~ Mild deviation: the planes stay flat-on rather than at an angle, on purpose (a document look). Owner to confirm.
- [x] **Pacing readable:** shortest beat 8 s, about 1 cut per 10 s, holds ≥0.8 s planned. To be verified on the animatic.
- [x] **Product proof:** checked on the 980×560 contact-sheet thumbnails. "power 60" → "power 1", both HIGH chips and "Result: succeeds" are readable before any headline.
- [x] **Safe zones:** no moving element is planned to cross live text. f2's long line 31 was fixed so it no longer runs into the headline column.
- [ ] **Sound is real:** not yet. Sources are named above; nothing has been fetched. Must pass before the animatic is shown.
- [ ] **Sound quality** (layering, transients, tails, variation, foley, space, A/B): planned above; checked at the mix.
- [x] **Principles check:** *constant* = the left diff gutter and the paper/ink type system. *One idea per beat* = (f5 is split in time: left numbers first, then the ledger) title / hidden code / command / diff / numbers / repo. *Removed* = the full note (only one hunk kept, no balance table, no gov dao page diff). *Hero contrast* = red/green are the only colours, and the diff is the only big mono. *Setup → payoff* = "What will it change?" (f1) → "power 60 → 1" (f4). *Hits* = the 5 listed above.
- [x] **Originality (remix operators):** typed text → *swap the scale* (the title types at poster size). Confirmation pop → *make it literal* (HIGH as a stamp). Element wipe → *move the medium* (each cut is a diff row). Data beat → *constrain it* (one number per beat, all black serif).
- [x] **QA:** all 6 PNGs and the sheet were viewed at full size. The f2 overflow and the f3 fake line break were found and fixed. All files probe 1920×1080 (sheet 2940×1120). A second pass fixed: the full Result line in f3, the println line restored in f2, invented gutter line numbers removed from f4, and the f5 label changed from "the fork" to "the replay". Sheet rebuilt and viewed.
- [x] **Don't publish:** nothing posted, uploaded or committed.

Open for the owner: the demo ran on the slim preview base (`.cache/fork/base`), while 351,124 / 95.14% / 92.88% grade the full replay base (`base-exact`, 87.02% on VM calls, per README). f5 now says "the replay", not "the fork"; decide whether the film should say this out loud. Also: the look is a guess (no brand exists). The flat document planes vs the skill's "grow at an angle" rule. Whether to keep the f2 line "The code is somewhere else" (true, but it gently points at the GovDAO page).
