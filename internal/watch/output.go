package watch

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// StaleAfterBlocks is how far the fork base may trail mainnet before every
// report carries a warning. Mainnet has produced blocks at a few seconds each
// (3.5s measured across the GovDAO corpus), so 1,000 is roughly an hour of
// state the preview cannot see. The number is a warning threshold, not a
// correctness claim: a proposal that depends on any later block is already
// mis-previewed at a lag of 1.
const StaleAfterBlocks = 1000

// Output is the JSON half of one proposal's record. The markdown half is
// Output.Markdown.
type Output struct {
	ID         int             `json:"id"`
	Title      string          `json:"title"`
	Status     string          `json:"status"`
	URL        string          `json:"url"`
	Dry        bool            `json:"dry"`
	DetectedAt time.Time       `json:"detected_at"`
	Creation   *Creation       `json:"creation,omitempty"`
	Preview    json.RawMessage `json:"preview,omitempty"`
	Digest     string          `json:"digest,omitempty"`
	Error      string          `json:"error,omitempty"`
	// BaseHeight is the fork height the preview ran at (the "before"
	// snapshot's height, a few blocks past the pristine base on a warm node);
	// MainnetHeight is mainnet's head when the pass started, and LagBlocks is
	// their difference. They are zero when unknown (dry run, failed preview,
	// offline head). The key keeps its name so recorded JSON stays readable.
	BaseHeight    int64 `json:"base_height,omitempty"`
	MainnetHeight int64 `json:"mainnet_height,omitempty"`
	LagBlocks     int64 `json:"lag_blocks,omitempty"`
}

// Markdown renders the human-readable half. previewMD is the report body
// from the previewer (empty in dry mode or on failure).
func (o *Output) Markdown(previewMD string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Foresight: %s (GovDAO #%d)\n\n", titleOrID(o.Title, o.ID), o.ID)
	fmt.Fprintf(&b, "- Proposal: https://%s\n", o.URL)
	fmt.Fprintf(&b, "- Status: %s\n", orDash(o.Status))
	if o.Creation != nil {
		fmt.Fprintf(&b, "- Created: tx `%s`, block %d, index %d, by `%s`\n",
			o.Creation.TxHash, o.Creation.Height, o.Creation.TxIndex, orDash(o.Creation.Caller))
		if o.Creation.File != "" {
			fmt.Fprintf(&b, "- Replayed body: `bodies/%d.gno` (`%s`)\n", o.ID, o.Creation.File)
		}
	}
	fmt.Fprintf(&b, "- Detected: %s\n", o.DetectedAt.Format(time.RFC3339))
	if o.BaseHeight > 0 && o.MainnetHeight > 0 {
		fmt.Fprintf(&b, "- Fork height: %d (mainnet head %d: %d blocks behind)\n", o.BaseHeight, o.MainnetHeight, o.LagBlocks)
	} else if o.MainnetHeight > 0 {
		fmt.Fprintf(&b, "- Fork height not recorded (mainnet head %d)\n", o.MainnetHeight)
	} else if o.BaseHeight > 0 {
		fmt.Fprintf(&b, "- Fork height: %d (mainnet head not read)\n", o.BaseHeight)
	}
	b.WriteString("\n")

	if o.LagBlocks > StaleAfterBlocks {
		fmt.Fprintf(&b, "> **Stale base.** The fork is %d blocks behind mainnet (warning above %d). "+
			"Anything that changed on mainnet in those blocks is not in this preview.\n\n",
			o.LagBlocks, StaleAfterBlocks)
	}

	switch {
	case o.Error != "":
		fmt.Fprintf(&b, "> **Not previewed:** %s\n\n", o.Error)
	case o.Dry:
		b.WriteString("> Dry run: the proposal was detected and its transaction body extracted, but nothing was simulated.\n\n")
	case previewMD != "":
		b.WriteString(previewMD)
		b.WriteString("\n")
		if o.Digest != "" {
			fmt.Fprintf(&b, "_Report digest: `%s`_\n", o.Digest)
		}
	}
	return b.String()
}

func titleOrID(title string, id int) string {
	if title == "" {
		return fmt.Sprintf("GovDAO #%d", id)
	}
	return title
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
