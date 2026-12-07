package watch

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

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
	fmt.Fprintf(&b, "- Detected: %s\n\n", o.DetectedAt.Format(time.RFC3339))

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
