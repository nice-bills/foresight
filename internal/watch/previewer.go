package watch

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nice-bills/foresight/internal/preview"
	"github.com/nice-bills/foresight/internal/report"
)

// Previewer simulates an extracted proposal and returns a report. The real
// implementation runs preview.Runner on a throw-away fork; tests use fakes.
type Previewer interface {
	Preview(ctx context.Context, p Proposal, bodyFile string) (Preview, error)
}

// Preview is one preview result, ready to write out.
type Preview struct {
	Markdown string
	JSON     []byte
	Digest   string
	// BaseHeight is the fork's height when the "before" snapshot was taken,
	// i.e. how far along the copied chain the preview ran. Zero when the
	// previewer did not report it (dry mode or a failed preview).
	BaseHeight int64
}

// RunnerPreviewer is the real Previewer: it hands the body to the existing
// preview runner, which resets and starts the local fork (owned by the
// preview tooling, not by the watcher).
type RunnerPreviewer struct {
	Root string
	Log  func(format string, a ...any)
}

// Preview implements Previewer.
func (r RunnerPreviewer) Preview(ctx context.Context, p Proposal, bodyFile string) (Preview, error) {
	if err := ctx.Err(); err != nil {
		return Preview{}, err
	}
	title := p.Title
	if title == "" {
		title = fmt.Sprintf("GovDAO #%d", p.ID)
	}
	run := preview.DefaultRunner(r.Root, r.Log)
	n, tm, err := run.ProposalCtx(ctx, title, bodyFile)
	if err != nil {
		return Preview{}, err
	}
	digest := n.Digest()
	out := struct {
		*report.Note
		Digest  string `json:"digest"`
		Timings string `json:"timings"`
	}{n, digest, tm.String()}
	js, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		return Preview{}, err
	}
	return Preview{Markdown: n.Markdown(), JSON: js, Digest: digest, BaseHeight: n.Height}, nil
}
