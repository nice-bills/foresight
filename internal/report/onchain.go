package report

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Where a note is posted. Keep these in sync with gno/r/notes: the realm
// validates the same limits, and its gnomod.toml module must equal
// NotesPkgPath (onchain_test.go checks both).
const (
	NotesPkgPath    = "gno.land/r/g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh/foresight/notes/v0"
	NotesPublishFn  = "Publish"
	MaxNoteTitle    = 160
	MaxNoteNetwork  = 64
	MaxNoteBody     = 16000
	MaxNoteFlags    = 20
	MaxNoteFlagLen  = 300
	MaxNoteVersions = 50
)

// OnchainPost says where and what a note describes: the GovDAO proposal id
// on the simulated network, that network's chain id, and the sha256 of the
// fork's base state the preview ran on.
type OnchainPost struct {
	Proposal   int64
	Network    string
	ForkDigest string
}

// MsgCall is a ready-to-sign realm call. The args are strings because that is
// what a gno MsgCall carries; the VM converts them to the realm's declared
// parameter types.
type MsgCall struct {
	PkgPath string
	Func    string
	Args    []string
}

// MsgCallArgs turns a finished note into the exact argument list of
// notes.Publish, in realm order:
//
//	proposal int64, title, network string, simHeight int64,
//	forkDigest, verdict, flags, body, digest string
//
// It does not broadcast anything. Flags become one "severity: message" line
// each (the rule id stays in the JSON report); body is n.Markdown(), the note
// with page diffs that gnoweb shows. It returns an error instead of building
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
	body := n.Markdown()
	if body == "" || len(body) > MaxNoteBody {
		return nil, fmt.Errorf("note markdown is %d bytes, realm allows 1-%d (shrink page diffs)", len(body), MaxNoteBody)
	}
	digest := n.Digest()
	if !validDigest(digest) {
		return nil, fmt.Errorf("report digest is not 64 hex chars: %q", digest)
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

// PostMsgCall is MsgCallArgs plus the realm path and function name, for a
// caller that builds (but does not broadcast) a gnokey maketx call.
func (n *Note) PostMsgCall(p OnchainPost) (MsgCall, error) {
	args, err := n.MsgCallArgs(p)
	if err != nil {
		return MsgCall{}, err
	}
	return MsgCall{PkgPath: NotesPkgPath, Func: NotesPublishFn, Args: args}, nil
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
