package predict

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nice-bills/foresight/internal/backtest"
)

// SkipRow is one (reason, truth class) bucket of transactions that were not
// predicted. The class comes from mainnet, so the table answers the honest
// question: which kinds of failures did the fork not let us judge?
type SkipRow struct {
	Reason string
	Class  string
	Count  int
}

// SkipsByClass joins skips with the truth corpus by hash and groups them. A
// skip whose hash is not in truth still shows, under class "unknown", so a
// corpus mismatch is visible instead of silently dropped.
func SkipsByClass(truth []backtest.Result, skips []Skip) []SkipRow {
	class := make(map[string]string, len(truth))
	for _, t := range truth {
		c := backtest.Class(t.Error)
		if t.Success {
			c = "success"
		}
		class[t.Hash] = c
	}
	counts := map[SkipRow]int{}
	for _, s := range skips {
		c, ok := class[s.Hash]
		if !ok {
			c = "unknown"
		}
		counts[SkipRow{Reason: s.Reason, Class: c}]++
	}
	rows := make([]SkipRow, 0, len(counts))
	for k, n := range counts {
		k.Count = n
		rows = append(rows, k)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Count != rows[j].Count {
			return rows[i].Count > rows[j].Count
		}
		if rows[i].Reason != rows[j].Reason {
			return rows[i].Reason < rows[j].Reason
		}
		return rows[i].Class < rows[j].Class
	})
	return rows
}

// SkipMarkdown renders the skips as the section that follows the backtest
// table. It is deliberately separate from Score.Markdown: the headline hit
// rate must never include a skipped transaction as a lucky "predicted fail".
func SkipMarkdown(truth []backtest.Result, preds []backtest.Result, skips []Skip) string {
	rows := SkipsByClass(truth, skips)
	var b strings.Builder
	b.WriteString("\n### Not predicted\n\n")
	if len(rows) == 0 {
		b.WriteString("Every transaction was predicted.\n")
		return b.String()
	}
	predicted := map[string]bool{}
	for _, p := range preds {
		predicted[p.Hash] = true
	}
	inTruth := 0
	for _, t := range truth {
		if predicted[t.Hash] {
			inTruth++
		}
	}
	fmt.Fprintf(&b, "Predicted %d of %d. The rest are left out of the score above; their reasons:\n\n", inTruth, len(truth))
	b.WriteString("| Why not predicted | Mainnet said | Count |\n|---|---|---:|\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "| %s | %s | %d |\n", r.Reason, r.Class, r.Count)
	}
	b.WriteString("\nA skip is a limit of the fork, not a result. `signature`, `code-bearing` and `session` are " +
		"state a fork at head cannot reproduce; `pre-execution` means the node rejected the transaction before " +
		"running it, usually a balance or account that has moved since its height.\n")
	return b.String()
}
