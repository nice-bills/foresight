package report

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Where a note is posted. Keep these in sync with gno/r/notes: the realm
// validates the same limits, its gnomod.toml module must equal NotesPkgPath,
// and its pagediff import must equal PagediffPkgPath (onchain_test.go checks
// all of them).
const (
	NotesPkgPathV0  = "gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0"
	NotesPkgPath    = "gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v1"
	PagediffPkgPath = "gno.land/p/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/pagediff/v0"
	NotesPublishFn  = "Publish"

	MaxNoteTitle      = 160
	MaxNoteNetwork    = 64
	MaxNoteBody       = 16000
	MaxNoteFlags      = 20
	MaxNoteFlagLen    = 300
	MaxNoteVersions   = 50
	MaxNotePages      = 12
	MaxNotePageKey    = 200
	MaxNotePageText   = 8000
	MaxNotePageLines  = 400
	MaxNotePagesBytes = 32000
)

// OnchainPost says where and what a note describes: the GovDAO proposal id
// on the simulated network, that network's chain id, the sha256 of the fork's
// base state the preview ran on, and optionally the target notes realm path
// (defaulting to NotesPkgPath, i.e. v1; pass NotesPkgPathV0 or any .../v0 path
// for v0's 9-argument Publish).
type OnchainPost struct {
	Proposal   int64
	Network    string
	ForkDigest string
	Realm      string
}

// MsgCall is a ready-to-sign realm call. The args are strings because that is
// what a gno MsgCall carries; the VM converts them to the realm's declared
// parameter types.
type MsgCall struct {
	PkgPath string
	Func    string
	Args    []string
}

// IsV0Realm reports whether pkgPath targets a v0 notes realm (9-arg Publish
// with pre-rendered diffs in body) rather than v1 (10-arg Publish with raw
// before/after pages diffed on chain).
func IsV0Realm(pkgPath string) bool {
	p := strings.TrimSpace(pkgPath)
	return p == NotesPkgPathV0 || strings.HasSuffix(p, "/v0")
}

// MsgCallArgs turns a finished note into the exact argument list of
// notes.Publish, in realm order.
//
// For v1 (the default):
//
//	proposal int64, title, network string, simHeight int64,
//	forkDigest, verdict, flags, body, digest, pages string
//
// where body is n.SummaryMarkdown() and pages carries length-prefixed
// before/after Render text (compacted to changed hunks if needed) so the realm
// computes page diffs on chain with pagediff.
//
// For v0 (when p.Realm is NotesPkgPathV0 or ends with "/v0"):
//
//	proposal int64, title, network string, simHeight int64,
//	forkDigest, verdict, flags, body, digest string
//
// where body is n.Markdown() including off-chain diffs.
//
// It does not broadcast anything, and returns an error instead of building
// args the realm would reject.
func (n *Note) MsgCallArgs(p OnchainPost) ([]string, error) {
	if n == nil {
		return nil, errors.New("nil note")
	}
	if p.Proposal <= 0 {
		return nil, fmt.Errorf("proposal id must be positive, got %d", p.Proposal)
	}
	if n.Height <= 0 {
		return nil, fmt.Errorf("sim height must be positive, got %d", n.Height)
	}
	title := strings.TrimSpace(n.Title)
	if title == "" || len(title) > MaxNoteTitle || strings.ContainsAny(title, "\n\r") {
		return nil, fmt.Errorf("title must be 1-%d chars on one line", MaxNoteTitle)
	}
	network := strings.TrimSpace(p.Network)
	if !validNetwork(network) {
		return nil, fmt.Errorf("network must be 1-%d chars of [a-z0-9._-], got %q", MaxNoteNetwork, p.Network)
	}
	if !validDigest(p.ForkDigest) {
		return nil, fmt.Errorf("fork digest must be 64 lowercase hex chars, got %q", p.ForkDigest)
	}
	verdict := "succeeds"
	if !n.Outcome.Success {
		verdict = "fails"
	}
	flags := make([]string, 0, len(n.Flags))
	for _, f := range n.Flags {
		line := oneLine(string(f.Severity) + ": " + f.Message)
		if len(line) > MaxNoteFlagLen {
			return nil, fmt.Errorf("flag over %d bytes: %q", MaxNoteFlagLen, line)
		}
		if line == "" {
			continue
		}
		flags = append(flags, line)
	}
	if len(flags) > MaxNoteFlags {
		return nil, fmt.Errorf("%d flags, realm allows %d", len(flags), MaxNoteFlags)
	}
	digest := n.Digest()
	if !validDigest(digest) {
		return nil, fmt.Errorf("report digest is not 64 hex chars: %q", digest)
	}

	if IsV0Realm(p.Realm) {
		body := n.Markdown()
		if body == "" || len(body) > MaxNoteBody {
			return nil, fmt.Errorf("note markdown is %d bytes, realm allows 1-%d (shrink page diffs)", len(body), MaxNoteBody)
		}
		return []string{
			strconv.FormatInt(p.Proposal, 10),
			title,
			network,
			strconv.FormatInt(n.Height, 10),
			p.ForkDigest,
			verdict,
			strings.Join(flags, "\n"),
			body,
			digest,
		}, nil
	}

	body := n.SummaryMarkdown()
	if body == "" || len(body) > MaxNoteBody {
		return nil, fmt.Errorf("note summary markdown is %d bytes, realm allows 1-%d", len(body), MaxNoteBody)
	}
	pages, err := EncodePages(n.Pages)
	if err != nil {
		return nil, err
	}
	return []string{
		strconv.FormatInt(p.Proposal, 10),
		title,
		network,
		strconv.FormatInt(n.Height, 10),
		p.ForkDigest,
		verdict,
		strings.Join(flags, "\n"),
		body,
		digest,
		pages,
	}, nil
}

// PostMsgCall is MsgCallArgs plus the realm path and function name, for a
// caller that builds (but does not broadcast) a gnokey maketx call.
func (n *Note) PostMsgCall(p OnchainPost) (MsgCall, error) {
	pkgPath := strings.TrimSpace(p.Realm)
	if pkgPath == "" {
		pkgPath = NotesPkgPath
	}
	p.Realm = pkgPath
	args, err := n.MsgCallArgs(p)
	if err != nil {
		return MsgCall{}, err
	}
	return MsgCall{PkgPath: pkgPath, Func: NotesPublishFn, Args: args}, nil
}

type pagePair struct {
	key, before, after string
}

// EncodePages encodes changed pages as length-prefixed before/after records for
// notes/v1 Publish:
//
//	<key>\n<beforeLen> <afterLen>\n<beforeBytes><afterBytes>
//
// When a page (or the combined payload) exceeds the realm's storage caps, it
// compacts large pages to changed hunks with surrounding context so pagediff
// still computes the exact diff on chain within storage limits.
func EncodePages(pages []PageChange) (string, error) {
	if len(pages) == 0 {
		return "", nil
	}
	if len(pages) > MaxNotePages {
		return "", fmt.Errorf("%d pages, realm allows %d", len(pages), MaxNotePages)
	}
	raw := make([]pagePair, 0, len(pages))
	seen := map[string]bool{}
	for _, p := range pages {
		key := strings.TrimSpace(p.Key)
		if key == "" || len(key) > MaxNotePageKey || strings.ContainsAny(key, "\n\r") {
			return "", fmt.Errorf("page key must be 1-%d chars on one line, got %q", MaxNotePageKey, p.Key)
		}
		if seen[key] {
			return "", fmt.Errorf("duplicate page key %q", key)
		}
		seen[key] = true
		if p.Before == "" && p.After == "" {
			return "", fmt.Errorf("page %q has no before/after text; regenerate the note JSON with `foresight preview -json` for notes/v1 (or pass -realm v0)", key)
		}
		if p.Before == p.After {
			return "", fmt.Errorf("page %q has identical before and after text", key)
		}
		raw = append(raw, pagePair{key: key, before: p.Before, after: p.After})
	}

	// First pass: keep full pages whenever they fit, compacting only oversized
	// individual pages.
	prepared := make([]pagePair, len(raw))
	for i, r := range raw {
		b, a, ok := fitOnePage(r.before, r.after)
		if !ok {
			return "", fmt.Errorf("page %q exceeds realm limit (%d bytes / %d lines per side even after compaction)", r.key, MaxNotePageText, MaxNotePageLines)
		}
		prepared[i] = pagePair{key: r.key, before: b, after: a}
	}
	if enc := formatPagePairs(prepared); len(enc) <= MaxNotePagesBytes {
		return enc, nil
	}

	// Second pass: if the combined payload exceeds MaxNotePagesBytes, compact
	// every page to hunk windows with decreasing context.
	for _, ctx := range []int{2, 1, 0} {
		compacted := make([]pagePair, len(raw))
		okAll := true
		for i, r := range raw {
			cb, ca := compactPage(r.before, r.after, ctx)
			if !fitsPage(cb, ca) || cb == ca {
				okAll = false
				break
			}
			compacted[i] = pagePair{key: r.key, before: cb, after: ca}
		}
		if !okAll {
			continue
		}
		if enc := formatPagePairs(compacted); len(enc) <= MaxNotePagesBytes {
			return enc, nil
		}
	}
	return "", fmt.Errorf("encoded pages exceed realm limit of %d bytes even after compaction", MaxNotePagesBytes)
}

func formatPagePairs(pairs []pagePair) string {
	var b strings.Builder
	for _, p := range pairs {
		fmt.Fprintf(&b, "%s\n%d %d\n%s%s", p.key, len(p.before), len(p.after), p.before, p.after)
	}
	return b.String()
}

func fitOnePage(before, after string) (string, string, bool) {
	if fitsPage(before, after) {
		return before, after, true
	}
	for _, ctx := range []int{3, 2, 1, 0} {
		cb, ca := compactPage(before, after, ctx)
		if cb != ca && fitsPage(cb, ca) {
			return cb, ca, true
		}
	}
	return "", "", false
}

func fitsPage(before, after string) bool {
	return len(before) <= MaxNotePageText &&
		len(after) <= MaxNotePageText &&
		countPageLines(before) <= MaxNotePageLines &&
		countPageLines(after) <= MaxNotePageLines
}

func countPageLines(s string) int {
	if s == "" {
		return 0
	}
	s = strings.TrimSuffix(s, "\n")
	return strings.Count(s, "\n") + 1
}

// compactPage keeps every changed line plus context unchanged lines around each
// change, replacing elided unchanged runs with a matching "..." line in both
// sides so pagediff computes the same change hunks on chain.
func compactPage(before, after string, context int) (string, string) {
	d := DiffLines(before, after)
	if len(d) == 0 {
		return before, after
	}
	keep := make([]bool, len(d))
	for i, l := range d {
		if l.Op == ' ' {
			continue
		}
		for k := i - context; k <= i+context; k++ {
			if k >= 0 && k < len(d) {
				keep[k] = true
			}
		}
	}
	var bLines, aLines []string
	gap := false
	for i, l := range d {
		if !keep[i] {
			gap = true
			continue
		}
		if gap {
			bLines = append(bLines, "...")
			aLines = append(aLines, "...")
			gap = false
		}
		switch l.Op {
		case ' ':
			bLines = append(bLines, l.Text)
			aLines = append(aLines, l.Text)
		case '-':
			bLines = append(bLines, l.Text)
		case '+':
			aLines = append(aLines, l.Text)
		}
	}
	if gap {
		bLines = append(bLines, "...")
		aLines = append(aLines, "...")
	}
	return joinPageLines(bLines), joinPageLines(aLines)
}

func joinPageLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func validNetwork(s string) bool {
	if s == "" || len(s) > MaxNoteNetwork {
		return false
	}
	for _, c := range s {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

func validDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// oneLine keeps a flag on one line; the realm stores one flag per line.
func oneLine(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(s)
	return strings.TrimSpace(s)
}
