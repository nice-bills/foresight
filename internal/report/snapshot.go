// Package report turns two snapshots of chain state (before and after a
// transaction) into a "fiscal note": what changed, in plain words, with red
// flags first. It knows nothing about how the snapshots were taken.
package report

// Snapshot is what Foresight records of the chain at one moment.
type Snapshot struct {
	Height int64 `json:"height"`
	// Pages maps a page key ("gno.land/r/sys/validators/v2:" or
	// "gno.land/r/gov/dao:members") to the realm's Render output.
	Pages map[string]string `json:"pages"`
	// Balances maps address -> denom -> amount.
	Balances map[string]map[string]int64 `json:"balances"`
	// Packages lists package paths deployed so far (only the ones we track).
	Packages []string `json:"packages,omitempty"`
}

// Outcome is the result of running the transaction itself.
type Outcome struct {
	Success bool     `json:"success"`
	Error   string   `json:"error,omitempty"`
	GasUsed int64    `json:"gas_used"`
	Events  []Event  `json:"events,omitempty"`
	Touched []string `json:"touched,omitempty"` // realm paths the tx called or imported
}

// Event is a chain event emitted during the transaction.
type Event struct {
	Type    string            `json:"type"`
	PkgPath string            `json:"pkg_path"`
	Attrs   map[string]string `json:"attrs,omitempty"`
}
