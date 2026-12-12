# YouTube copy (not uploaded)

## Title
Foresight: see what a GovDAO proposal changes before anyone votes

## Description
A GovDAO proposal page shows the title, the description and the executor's String() text. The code that runs is somewhere else. Foresight runs the proposal first and shows you what it changes.

How it works: `foresight preview -proposal <body.gno>` runs the proposal on a local fork of gno.land mainnet. It then prints a fiscal note in markdown and JSON: the outcome and exact error, red flags (HIGH/MED), page diffs, balance changes, and permission, member and validator changes. The note is built from the effects, not from the proposal text. No mainnet transaction is signed or sent.

In the film: "Set validator moul to voting power 1" (recorded run, 2026-12-08). Result: succeeds (gas 28571120, simulated at height 1910654). 2 HIGH flags. Validator power 60 → 1 on the local fork. Balances changed: 0. 21.8 s on one cold node.

Measured:
- 351,124 mainnet transactions, each replayed at its own height and graded against mainnet: 95.14% same outcome as mainnet, 92.88% gas within 1% of mainnet. The replay is not exact, and these numbers say by how much.
- End-to-end suite: 56/56 pass, including 14 red-team attack proposals, each caught HIGH (2026-12-09).
- Notes realm deployed to Gno testnet (onyx-1).

Code: https://github.com/nice-bills/foresight

Chapters
0:00 The title vs the code
0:21 One command, a local fork
0:39 The fiscal note: 2 HIGH flags, power 60 → 1
0:58 Measured against mainnet
1:17 Get it

Voice: AI narration made with Fish Audio (voice "Ethan").
Sound (all CC0, from Freesound):
- Music: shqiptarbas, https://freesound.org/s/868505/ and https://freesound.org/s/868509/
- Keyboard: olehenriksen, https://freesound.org/s/771251/
- Stamps: eddies2000, https://freesound.org/s/448474/ ; 15FPanska_KristynaHaupt, https://freesound.org/s/461875/ and https://freesound.org/s/461888/ ; I.fekry, https://freesound.org/s/470710/
- Typewriter: Nox_Sound, https://freesound.org/s/550340/
- Paper tear: afleetingspeck, https://freesound.org/s/140461/
- Boom: rhapsodize, https://freesound.org/s/255111/
- Whoosh: xkeril, https://freesound.org/s/701104/
- Split-flap: ngruber, https://freesound.org/s/261244/
- Room tone: callmethefoo, https://freesound.org/s/744447/

## Tags
foresight, gno.land, gnolang, govdao, dao governance, proposal simulation, blockchain governance, fiscal note, mainnet fork, red team, gnome tavern, dorahacks, cli tool, on-chain voting

## Thumbnail
out/thumbnail.png (1280x720)
