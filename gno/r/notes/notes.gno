// Package notes is where Foresight publishes its previews.
//
// A preview ("fiscal note") says what a transaction or GovDAO proposal would
// do if it ran now: whether it succeeds, the red flags, the money that moves
// and the realm pages that change. Foresight computes it off chain, on a copy
// of mainnet; this realm only stores what was claimed, by whom and against
// which state, so anyone can re-run the same preview and compare.
//
// Anyone may publish. A note is signed by its publisher's address and pinned
// to a target ("govdao:12", or a tx hash) and to the chain height it was
// simulated at. Several publishers can preview the same target; the page
// shows whether they agree.
package notes

import (
	"chain"
	"chain/runtime"
	"chain/runtime/unsafe"
	"strconv"
	"strings"
)

const (
	MaxTarget  = 128
	MaxTitle   = 160
	MaxBody    = 16000
	MaxFlags   = 20
	MaxFlagLen = 300
	DigestLen  = 64 // hex sha256 of the full JSON report
)

// Verdict is what the preview predicts.
type Verdict string

const (
	Succeeds Verdict = "succeeds"
	Fails    Verdict = "fails"
)

// Note is one published preview.
type Note struct {
	ID        int
	Target    string
	Title     string
	Publisher address
	Network   string // chain the copy was made from, e.g. "gnoland-1"
	SimHeight int64  // height of the copy
	PostedAt  int64  // height on this chain
	Verdict   Verdict
	Flags     []string // "high: Changes the validator set"
	Body      string   // markdown fiscal note with page diffs
	Digest    string   // sha256 of the full report, for re-run comparison
}

var (
	all      []*Note
	byTarget = map[string][]int{}
	targets  []string // order of first appearance
)

// Publish stores a preview and returns its id.
func Publish(cur realm, target, title, network string, simHeight int64, verdict, flags, body, digest string) int {
	caller := unsafe.PreviousRealm().Address()
	target = strings.TrimSpace(target)
	if target == "" || len(target) > MaxTarget || strings.ContainsAny(target, " /\n") {
		panic("notes: target must be 1-128 chars, no spaces, slashes or newlines")
	}
	if len(title) > MaxTitle || strings.Contains(title, "\n") {
		panic("notes: title too long or has a newline")
	}
	if len(body) > MaxBody {
		panic("notes: body over " + strconv.Itoa(MaxBody) + " bytes")
	}
	v := Verdict(verdict)
	if v != Succeeds && v != Fails {
		panic("notes: verdict must be succeeds or fails")
	}
	if len(digest) != DigestLen || !isHex(digest) {
		panic("notes: digest must be 64 hex chars")
	}
	if simHeight <= 0 {
		panic("notes: simHeight must be positive")
	}
	var fl []string
	for _, f := range strings.Split(flags, "\n") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if len(f) > MaxFlagLen {
			panic("notes: flag too long")
		}
		fl = append(fl, f)
	}
	if len(fl) > MaxFlags {
		panic("notes: too many flags")
	}

	n := &Note{
		ID: len(all) + 1, Target: target, Title: title, Publisher: caller,
		Network: network, SimHeight: simHeight, PostedAt: runtime.ChainHeight(),
		Verdict: v, Flags: fl, Body: body, Digest: digest,
	}
	all = append(all, n)
	if _, ok := byTarget[target]; !ok {
		targets = append(targets, target)
	}
	byTarget[target] = append(byTarget[target], n.ID)
	chain.Emit("NotePublished", "id", strconv.Itoa(n.ID), "target", target, "verdict", verdict, "digest", digest)
	return n.ID
}

// Get returns a copy of note id, or false.
func Get(id int) (Note, bool) {
	if id < 1 || id > len(all) {
		return Note{}, false
	}
	return *all[id-1], true
}

// ForTarget returns the ids of every note on target, oldest first.
func ForTarget(target string) []int {
	ids := byTarget[target]
	out := make([]int, len(ids))
	copy(out, ids)
	return out
}

// Agreement reports, for a target, how many notes exist and how many
// distinct report digests they carry (1 means every publisher agrees).
func Agreement(target string) (notes, digests int) {
	seen := map[string]bool{}
	for _, id := range byTarget[target] {
		seen[all[id-1].Digest] = true
	}
	return len(byTarget[target]), len(seen)
}

func isHex(s string) bool {
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
