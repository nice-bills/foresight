# Demo script: what the v2 film shows

The final film is `video/v2/out/foresight-v2.mp4`, **82.0 s**, 1920×1080, 30 fps, H.264/AAC (-14 LUFS), uploaded at `https://youtu.be/PMY5tnDRgtg`. Narration uses Fish Audio voice "Sarah" plus CC0 music and sound effects (credits in `video/v2/YOUTUBE.md` and `video/v2/SOUND-SOURCES.md`). Thumbnail: `video/v2/out/thumbnail.png` (1280×720).

## Beat sheet

| # | Chapter | Time | What is on screen |
|---|---|---|---|
| 1 | Would you vote yes? | 0:00 – 0:03 | Hook: a GovDAO proposal titled "Update the docs site link." |
| 2 | The title is just words | 0:03 – 0:16 | Reveals the hidden payload: the test proposal (`pkg_approvers_add`) actually writes to `vm:p:pkg_approvers`, adding a 5th approver address. |
| 3 | What does the parameter do? | 0:16 – 0:34 | Explains why `vm:p:pkg_approvers` matters — it controls who approves new code on the network. |
| 4 | Ask your agent (interactive MCP App card) | 0:34 – 0:58 | Real, unscripted `claude.ai` screen recording calling the hosted Foresight MCP connector on `pkg_approvers_add`: 6-second real wait, inline SEP-1865 interactive Fiscal Note card, 2 HIGH red flags, live click switching the diff from **Unified → Split** showing `vm:p:pkg_approvers` growing from 4 addresses to 5. |
| 5 | The answer: no | 0:58 – 1:14 | Claude's answer opens with *"No, don't vote yes on this one."* |
| 6 | Foresight live on Gno mainnet | 1:14 – 1:22 | Live screenshot of the Foresight `notes/v1` realm on Gno.land mainnet (`gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1`), reading `gno.land/r/gov/dao` on chain with 5 published fiscal notes, plus website and GitHub CTA. |

## What is real vs. animated

- **Beat 4** is a real Chromium recording of `claude.ai` talking to the live Modal MCP server (`https://nice-bills--foresight-hosted-serve.us-east.modal.run/mcp`) on cached red-team test proposal `pkg_approvers_add`.
- **Beat 6** shows a real screenshot of the live mainnet `notes/v1` gnoweb page (`docs/screenshots/mainnet-notes-home.png`).
- **Beats 1–3 and 5** are animated typography and paper-and-ink motion graphics explaining the attack and framing the live recording.
