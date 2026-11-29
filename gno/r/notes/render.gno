package notes

import (
	"strconv"
	"strings"
)

const self = "/r/foresight/notes/v0"

// Render serves:
//
//	""             latest notes
//	"t/<target>"   every note on one target, with agreement
//	"n/<id>"       one full note
func Render(path string) string {
	switch {
	case path == "":
		return home()
	case strings.HasPrefix(path, "t/"):
		return target(strings.TrimPrefix(path, "t/"))
	case strings.HasPrefix(path, "n/"):
		id, err := strconv.Atoi(strings.TrimPrefix(path, "n/"))
		if err == nil {
			if n, ok := Get(id); ok {
				return full(n)
			}
		}
	}
	return "# Not found\n\n[Foresight notes](" + self + ")\n"
}

func home() string {
	var b strings.Builder
	b.WriteString("# Foresight notes\n\n")
	b.WriteString("Previews of what a transaction or GovDAO proposal would do, simulated on a copy of the chain before anyone signs or votes.\n\n")
	if len(all) == 0 {
		b.WriteString("_No notes yet._\n")
		return b.String()
	}
	b.WriteString("| Note | Target | Verdict | Flags | Sim height |\n|---|---|---|---|---|\n")
	for i := len(all) - 1; i >= 0 && i >= len(all)-30; i-- {
		n := all[i]
		b.WriteString("| [#" + strconv.Itoa(n.ID) + " " + esc(n.Title) + "](" + self + ":n/" + strconv.Itoa(n.ID) + ") | ")
		b.WriteString("[" + n.Target + "](" + self + ":t/" + n.Target + ") | " + verdictBadge(n.Verdict) + " | ")
		b.WriteString(strconv.Itoa(len(n.Flags)) + " | " + strconv.FormatInt(n.SimHeight, 10) + " |\n")
	}
	return b.String()
}

func target(t string) string {
	ids := byTarget[t]
	if len(ids) == 0 {
		return "# No notes for " + esc(t) + "\n\n[All notes](" + self + ")\n"
	}
	notes, digests := Agreement(t)
	var b strings.Builder
	b.WriteString("# " + esc(t) + "\n\n")
	if digests == 1 {
		b.WriteString("**" + strconv.Itoa(notes) + " note(s), all publishers agree.**\n\n")
	} else {
		b.WriteString("**" + strconv.Itoa(notes) + " notes, " + strconv.Itoa(digests) + " different results: re-run before trusting any.**\n\n")
	}
	for _, id := range ids {
		n := all[id-1]
		b.WriteString("- [#" + strconv.Itoa(n.ID) + "](" + self + ":n/" + strconv.Itoa(n.ID) + ") " + verdictBadge(n.Verdict) +
			" by " + n.Publisher.String() + " at " + n.Network + " height " + strconv.FormatInt(n.SimHeight, 10) + " · digest `" + n.Digest[:12] + "`\n")
	}
	return b.String()
}

func full(n Note) string {
	var b strings.Builder
	b.WriteString("# Note #" + strconv.Itoa(n.ID) + ": " + esc(n.Title) + "\n\n")
	b.WriteString("- Target: [" + n.Target + "](" + self + ":t/" + n.Target + ")\n")
	b.WriteString("- Verdict: " + verdictBadge(n.Verdict) + "\n")
	b.WriteString("- Simulated on: " + n.Network + " at height " + strconv.FormatInt(n.SimHeight, 10) + "\n")
	b.WriteString("- Published by: " + n.Publisher.String() + " at height " + strconv.FormatInt(n.PostedAt, 10) + "\n")
	b.WriteString("- Report digest: `" + n.Digest + "`\n\n")
	if len(n.Flags) > 0 {
		b.WriteString("## Red flags\n\n")
		for _, f := range n.Flags {
			b.WriteString("- " + esc(f) + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString(n.Body)
	return b.String()
}

func verdictBadge(v Verdict) string {
	if v == Fails {
		return "❌ fails"
	}
	return "✅ succeeds"
}

// esc keeps user text from breaking tables or injecting links.
func esc(s string) string {
	r := strings.NewReplacer("|", "\\|", "[", "\\[", "]", "\\]", "<", "&lt;", ">", "&gt;", "\n", " ")
	return r.Replace(s)
}
