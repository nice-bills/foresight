# Mockup checks

## Browser and unslop pass

Rendered all six pages in Chromium at 1440 and 390 pixels wide. The PNGs are full-page captures. The before and after slider moved from 50% to 72% in the browser on every page. No horizontal overflow or broken in-page links appeared. The slider keeps both validator lines visible and wraps them on mobile.

Ran the unslop skill's copy and visual checklist on each HTML file and reviewed the full-page sheet. The skill provides guidance and references, but no standalone check command. No gradients, glows, shadows, emoji, outside assets, or extra colors appear. Headings use sentence case; “HIGH” is retained as the proposal's real flag label. Group spacing is 16 pixels within content, 32 pixels between groups, and 72 pixels between sections. The shared radius is 18 pixels in A, 4 pixels in B, and 12 pixels in C. Each page uses one button style and one link style.

## Direction A: Yosuku paper

1. **Feeling:** Calm, exact, warm. Greige paper, a black proposal shell, and cream transcript/control surfaces.
2. **Hierarchy:** 52, 16, and 12 pixel text on desktop; 36, 16, and 12 on mobile. One orange-red main button.
3. **Grouping:** 16 pixel label gaps, 32 pixel group gaps, 76 pixel section spacing. No shadow.
4. **Edges:** Desktop hero copy starts at x=161; proposal shell at x=794. Mobile content starts at x=20, with card text inset to x=44. Headings are left aligned; none are centered.
5. **Fonts:** Two families, Georgia and Avenir Next with system fallbacks.
6. **Colors:** Four base colors: paper `#e8e4dc`, cream `#f7f3e9`, ink `#171614`, accent `#b63e2b`. Lines and muted text use ink or cream with opacity.
7. **Repetition:** One 18 pixel radius, one button style, one link style, no shadow.

## Direction B: Paper and ink

1. **Feeling:** Calm, exact, warm. Flat paper, dark ink blocks, square edges, and no effects.
2. **Hierarchy:** 52, 16, and 12 pixel text on desktop; 36, 16, and 12 on mobile. One dark main button.
3. **Grouping:** 16 pixel label gaps, 32 pixel group gaps, 72 pixel section spacing. No shadow.
4. **Edges:** Desktop hero copy starts at x=129; proposal panel at x=816. Mobile content starts at x=20, with panel text inset to x=44. Headings are left aligned; none are centered.
5. **Fonts:** Two families, Georgia and Helvetica Neue with system fallbacks.
6. **Colors:** Four base colors: paper `#eeeae0`, cream `#f8f5ed`, ink `#171714`, accent `#b63e2b`. Lines and muted text use ink or paper with opacity.
7. **Repetition:** One 4 pixel radius, one button style, one link style, no shadow.

## Direction C: Field notes

1. **Feeling:** Calm, exact, warm. A green-black ink and paper palette with a narrow editorial rail.
2. **Hierarchy:** 52, 16, and 12 pixel text on desktop; 36, 16, and 12 on mobile. One dark main button.
3. **Grouping:** 16 pixel label gaps, 32 pixel group gaps, 72 pixel section spacing. No shadow.
4. **Edges:** Desktop hero copy starts at x=167 and its proposal detail at x=691. In later sections, headings start at x=167 and content at x=439. Mobile content starts at x=20. Headings are left aligned; none are centered.
5. **Fonts:** Two families, Georgia and Trebuchet MS with system fallbacks.
6. **Colors:** Four base colors: paper `#f2f0e9`, cream `#fbfaf5`, ink `#26302c`, accent `#b63e2b`. Lines and muted text use ink with opacity.
7. **Repetition:** One 12 pixel radius, one button style, one link style, no shadow.

## Output sizes

- A: 1440 × 2996 and 390 × 3275.
- B: 1440 × 2956 and 390 × 3289.
- C: 1440 × 2451 and 390 × 3267.

All three requested public links returned HTTP 200: the notes/v1 realm, proposal 31, proposal 21, and the GitHub repository.

## Round 3: bolder directions

All three replace round 2. Each is one self-contained HTML file: no network fetches, no images, only inline SVG drawn by hand. Fonts are system fonts: a serif (Newsreader / Iowan / Georgia) plus one quiet face. Each page has a floating pill nav, pill toggles that switch the install command between four clients, one huge number per card, and a working drag-one-line before/after slider (pointer, keyboard arrows, and Before/Split/After pills). A Chromium check with real mouse input moved the slider from its start to 20% on all six page/width pairs. The Before pill snapped it to 100% and ArrowLeft moved it 5%. There is no horizontal overflow at 1440 or 390. Facts used: #31, #21, 4 → 5 approvers, 2 HIGH flags, power 60 → 1, 97.69% over 351,124 transactions. The docs-link proposal is labelled "test proposal" without a number, because #31 is the validator proposal.

- **A · Pocket app:** the most like yosuku. A black phone-style shell holds the story: your prompt bubble, the agent's verdict, then a cream fiscal-note card with a huge 4 → 5. Below it is a cream and dark bento grid with a lookout mascot holding a telescope. The pill tab bar floats at the bottom.
- **B · The fiscal note:** a poster-sized editorial page. The headline *is* the prompt, set in 128px italic: “Should I vote yes on this?” Below it a tilted cream note sheet answers with 4 → 5, and a hand-drawn pen circle around the 5. Dark full-bleed bands hold the install step and the live notes, which carry rubber stamps that say SUCCEEDS or FAILS. The pill nav floats at the top centre.
- **C · Storyboard at night:** a dark page with a typewriter (mono) body face. The hero is a three-panel comic strip joined by hand-drawn arrows: you ask (a laptop doodle), Foresight forks mainnet (a doodle of a chain with a branch), then the note (4 → 5). Cream, greige and dark cards sit on the night background. The diff reads like a line-numbered page source. The pill nav floats at the top left.

Renders: a-1440 1440×2708, a-390 390×4084; b-1440 1440×3924, b-390 390×4238; c-1440 1440×2932, c-390 390×4464. sheet.png shows all three side by side, each at desktop and mobile width.
