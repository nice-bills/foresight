package report

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// Digest is the sha256 of the note's canonical subset, in hex. Two previews of
// the same proposal on the same state must agree on it, whichever machine ran
// them, which is what the on-chain notes realm compares across publishers.
//
// The subset is exactly what the preview claims about the transaction, and it
// deliberately excludes everything that differs between two honest publishers:
//
//   - the title: free text, and it carries the fork-local proposal id;
//   - the simulated height (warm nodes mint idle blocks, so it moves between
//     runs) and the gas used (a harness measurement, not a claim);
//   - labels: they name the publisher's own stand-in key;
//   - events (and with them their attributes, such as a halt height) and the
//     touched-realm list: events are for the rules, not for the claim, and the
//     fallback list depends on the local keybase;
//   - the page keys' rendered heights: stripped by normalizePage before the
//     diff, so the diff text is identical across runs.
//
// It covers: the outcome (success and the first line of the error), the flags
// with their severity and rule ids, each changed page (key, kind, added and
// removed counts, the normalized unified diff) and each balance change (address,
// denom, before, after, delta). Those are the claims a reader is agreeing with,
// and they do not depend on when or where the preview ran.
func (n *Note) Digest() string {
	d := digestOf(n)
	b, _ := json.Marshal(d) // struct field order is fixed; maps are sorted
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// digestPage is the part of a PageChange the digest covers. Line counts are in
// so a truncated display diff cannot hide a larger change, and the unified diff
// is in so the digest still changes when a line moves without changing the
// counts.
type digestPage struct {
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Unified string `json:"unified"`
}

// digestNote is the canonical subset Digest hashes. It is a separate type so a
// future field on Note is not folded into the digest by accident: adding one
// here is a deliberate change to what publishers agree on.
type digestNote struct {
	Success  bool            `json:"success"`
	Error    string          `json:"error,omitempty"` // first line only
	Flags    []Flag          `json:"flags"`
	Pages    []digestPage    `json:"pages"`
	Balances []BalanceChange `json:"balances"`
}

func digestOf(n *Note) digestNote {
	if n == nil {
		return digestNote{}
	}
	d := digestNote{
		Success:  n.Outcome.Success,
		Error:    firstLine(n.Outcome.Error),
		Flags:    n.Flags,
		Balances: n.Balances,
	}
	for _, p := range n.Pages {
		d.Pages = append(d.Pages, digestPage{
			Key: p.Key, Kind: p.Kind, Added: p.Added, Removed: p.Removed, Unified: p.Unified,
		})
	}
	return d
}
