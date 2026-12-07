package report

import "regexp"

// heightNoise matches a block height baked into rendered page text, e.g.
// "## Valset at height 1910642". Two snapshots of the same unchanged state
// taken in different blocks differ there, so those lines would show up as
// changes in every note.
var heightNoise = regexp.MustCompile(`(?i)\bheight\s*[:#]?\s*\d{2,}\b`)

// inlineImage matches a base64 data URI, e.g. the SVG chips and pie charts the
// member store renders. The payload is derived from state that shows up as
// text elsewhere on the page, and one changed line of it is thousands of
// characters wide, so a note keeps the media type and drops the bytes.
var inlineImage = regexp.MustCompile(`data:([a-z]+/[a-z0-9.+-]+);base64,[A-Za-z0-9+/=]+`)

// normalizePage removes parts of a rendered page that differ between two
// snapshots without telling the reader anything: the block height the page was
// rendered at, and inline image bytes.
func normalizePage(s string) string {
	s = heightNoise.ReplaceAllString(s, "height <height>")
	return inlineImage.ReplaceAllString(s, "data:$1;base64,<data>")
}
