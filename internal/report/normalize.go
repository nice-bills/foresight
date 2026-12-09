package report

import "regexp"

// heightSlack is how far a rendered number may sit from the height the page was
// snapshotted at and still count as the render height rather than as data. The
// render height is the snapshot's own height, possibly one block off because the
// node answered the query at the next committed block; anything further away is
// state (a halt, unlock or vesting height a proposal can change) and must stay
// in the diff. The known render-height line is handled structurally instead
// (renderHeightLine), because a fast-block node can drift further than this
// while one snapshot runs.
const heightSlack = 3

// heightNoise matches a block height baked into rendered page text, e.g.
// "## Valset at height 1910642". Two snapshots of the same unchanged state are
// taken in different blocks, so that line would show up as a change in every
// note. The number is checked against the snapshot height before it is dropped:
// only the page's own render height is noise.
var heightNoise = regexp.MustCompile(`(?i)\bheight\s*[:#]?\s*(\d{2,})\b`)

// renderHeightLine is the one page line gno.land renders with the chain height
// at render time (r/sys/validators/v0 Render). The height is structural noise
// by construction, so it is dropped whatever the snapshot height says: on a
// fast-block node a snapshot can take longer than heightSlack blocks between
// the height query and the render, and the line must still not become a diff.
var renderHeightLine = regexp.MustCompile(`(?m)^## Valset at height \d+$`)

// inlineImage matches a base64 data URI, e.g. the SVG chips and pie charts the
// member store renders. The payload is derived from state that shows up as
// text elsewhere on the page, and one changed line of it is thousands of
// characters wide, so a note keeps the media type and drops the bytes.
var inlineImage = regexp.MustCompile(`data:([a-z]+/[a-z0-9.+-]+);base64,[A-Za-z0-9+/=]+`)

// NormalizePage is normalizePage for callers outside the package: it is how a
// mainnet page at two heights is compared without the render-height line
// becoming a fake change. See normalizePage for what it strips.
func NormalizePage(s string, snapshotHeight int64) string {
	return normalizePage(s, snapshotHeight)
}

// normalizePage removes parts of a rendered page that differ between two
// snapshots without telling the reader anything: the block height the page was
// rendered at (only when it is this snapshot's own height) and inline image
// bytes. Every other number, including a changed unlock, vesting or halt height,
// is kept.
func normalizePage(s string, snapshotHeight int64) string {
	s = renderHeightLine.ReplaceAllString(s, "## Valset at height <height>")
	if snapshotHeight > 0 {
		s = heightNoise.ReplaceAllStringFunc(s, func(m string) string {
			sub := heightNoise.FindStringSubmatch(m)
			if len(sub) < 2 {
				return m
			}
			n, ok := atoiHeight(sub[1])
			if !ok || n < snapshotHeight-heightSlack || n > snapshotHeight+heightSlack {
				return m // a real height value, not the render height
			}
			return "height <height>"
		})
	}
	return inlineImage.ReplaceAllString(s, "data:$1;base64,<data>")
}

// atoiHeight parses a rendered height without pulling strconv's error into the
// hot path; rendered heights are plain decimal digits.
func atoiHeight(s string) (int64, bool) {
	var n int64
	if s == "" || len(s) > 18 {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = n*10 + int64(s[i]-'0')
	}
	return n, true
}
