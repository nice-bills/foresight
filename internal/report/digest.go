package report

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// Digest is the sha256 of the note's canonical JSON. Two runs of the same
// preview on the same state must give the same digest; that is what the
// on-chain notes realm compares across publishers.
func (n *Note) Digest() string {
	b, _ := json.Marshal(n) // struct field order is fixed, maps are sorted
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
