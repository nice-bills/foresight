# Sound sources: Foresight demo film

All audio is from Freesound and carries **CC0 1.0** (public domain dedication, https://creativecommons.org/publicdomain/zero/1.0/). The licence was read on each sound's own page on 2026-12-12. No account was used, nothing was paid, and nothing was synthesised.

**Limit:** Freesound only serves the original lossless files to signed-in users. These are the public HQ previews (OGG, about 110–160 kbps measured with ffprobe, in `audio/src/`), decoded to 48 kHz WAV in `audio/wav/`. They are lossy, so the skill's "lossless WAV for hero hits" rule is **not** met.

| Use in film | Freesound page | Author | Licence |
|---|---|---|---|
| Music bed (0:00–1:17; very low under the hook, full from 0:10): muted piano + pulsing bass | https://freesound.org/people/shqiptarbas/sounds/868505/ | shqiptarbas | CC0 |
| Music resolve (CTA, 1:16–end): felt piano | https://freesound.org/people/shqiptarbas/sounds/868509/ | shqiptarbas | CC0 |
| Key clicks while the title and the command type (12 takes, ±6% pitch, ±1.5 dB) | https://freesound.org/people/olehenriksen/sounds/771251/ | olehenriksen | CC0 |
| HIGH stamp #1, hook slam transient | https://freesound.org/people/eddies2000/sounds/448474/ | eddies2000 | CC0 |
| HIGH stamp #2 | https://freesound.org/people/15FPanska_KristynaHaupt/sounds/461875/ | 15FPanska_KristynaHaupt | CC0 |
| 14 small ledger stamps (5 takes), soft pops on 95.14% / 92.88% / "1" | https://freesound.org/people/15FPanska_KristynaHaupt/sounds/461888/ | 15FPanska_KristynaHaupt | CC0 |
| "Result: succeeds" pop | https://freesound.org/people/I.fekry/sounds/470710/ | I.fekry | CC0 |
| Line 31 tick, command Enter | https://freesound.org/people/Nox_Sound/sounds/550340/ | Nox_Sound | CC0 |
| Strike through "60" | https://freesound.org/people/afleetingspeck/sounds/140461/ | afleetingspeck | CC0 |
| Sub layer under the hook word, "changes", both stamps, the strike and the CTA underline | https://freesound.org/people/rhapsodize/sounds/255111/ | rhapsodize | CC0 |
| Seam whooshes (5 diff wipes) | https://freesound.org/people/xkeril/sounds/701104/ | xkeril | CC0 |
| Fork-height counter roll (split-flap) | https://freesound.org/people/ngruber/sounds/261244/ | ngruber | CC0 |
| 351,124 count-up ticks (a second segment of the same split-flap file, pitched up 12%) | https://freesound.org/people/ngruber/sounds/261244/ | ngruber | CC0 |
| Room tone under everything | https://freesound.org/people/callmethefoo/sounds/744447/ | callmethefoo | CC0 |
| Downloaded, not used | https://freesound.org/people/Kermetjr/sounds/733406/ , https://freesound.org/people/PerMagnusLindborg/sounds/335898/ , https://freesound.org/people/monotraum/sounds/376193/ (its ticks were too quiet to use without boosting noise) | | CC0 |

Mix: `audio/mix.py` places every effect on the frame of its visible cause from `anim/cues.json` (stamps on the contact frame, not the first frame of the drop). Each take is cut so its peak sits 6–12 ms after its start. The music ducks 5 dB under typing and around the hero hits, and drops out for 0.6 s before the first HIGH stamp (about 29 dB under the film's median level). Effects share one room: a reverb whose impulse response is generated decaying noise (processing only, not a sound source), −20 dB wet. Master (`audio/master.sh`): the music stem is compressed 5:1 and held under −8 dBFS so the effects keep 6+ dB of peak headroom over it; one limiter at −1.9 dBFS on the sum.

Provenance note: both music files are by one Freesound user, and their titles read like prompts for a text-to-music generator ("minimalist ambient, subtle pulsing bass, muted piano notes, …"). They may be AI-generated. Their pages state CC0, but the owner should know.

Measured on `out/foresight-demo.mp4` with `ffmpeg -af ebur128=peak=true`: see the final report (filled in below).

## Voiceover (added 2026-12-12)
Narration generated with Fish Audio text-to-speech (model `s2.1-pro-free`, the free tier; no credits spent), using the community voice "Ethan" (id 536d3a5e000945adb7038665781a4aca). The script and start times are in `audio/vo/lines.tsv`. The music is ducked under the voice with a sidechain compressor. Final mix: `audio/mix_vo_l.wav`, measured at -14.0 LUFS integrated and -2.2 dBFS peak. Film with the voice: `out/foresight-demo-vo.mp4`.
