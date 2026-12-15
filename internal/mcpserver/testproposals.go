package mcpserver

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// TestProposal is one fixed, allowlisted red-team demo fixture from
// testdata/redteam. Only the bare Name (and the repo-owned file it maps to)
// ever reaches the preview runner; public callers cannot supply paths.
type TestProposal struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

var testProposalNameRE = regexp.MustCompile(`^[a-z0-9_]+$`)

// loadTestProposals builds the fixed allowlist at server startup from the
// top-level <name>.gno files under testdata/redteam that have a matching
// <name>.severity file (which supplies the demo title). The negative fixture
// without a severity file is deliberately excluded.
func loadTestProposals(root string) ([]TestProposal, error) {
	dir := filepath.Join(root, "testdata", "redteam")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]TestProposal, 0, len(ents))
	for _, ent := range ents {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !strings.HasSuffix(name, ".gno") {
			continue
		}
		base := strings.TrimSuffix(name, ".gno")
		if !testProposalNameRE.MatchString(base) {
			continue
		}
		sev, err := os.ReadFile(filepath.Join(dir, base+".severity"))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("read %s.severity: %w", base, err)
		}
		title := ""
		for _, line := range strings.Split(string(sev), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "title:") {
				title = strings.TrimSpace(strings.TrimPrefix(line, "title:"))
				break
			}
		}
		if title == "" {
			title = base
		}
		out = append(out, TestProposal{Name: base, Title: title})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *Server) testProposalFile(tp TestProposal) string {
	return filepath.Join(s.root, "testdata", "redteam", tp.Name+".gno")
}

// requireTestProposal validates an exact bare allowlist name. Paths, parent
// traversal, extensions, and any unknown name are rejected with a message that
// names the argument.
func (s *Server) requireTestProposal(name string) (TestProposal, error) {
	if name == "" {
		return TestProposal{}, fmt.Errorf("test_proposal must be a non-empty bare name from the fixed allowlist")
	}
	if name != strings.TrimSpace(name) || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return TestProposal{}, fmt.Errorf("test_proposal %q must be a bare allowlist name, not a path", name)
	}
	tp, ok := s.testProposalByName[name]
	if !ok {
		return TestProposal{}, fmt.Errorf("test_proposal %q is not in the fixed allowlist; use list_test_proposals to see the allowed names", name)
	}
	return tp, nil
}

func (s *Server) testProposalMarkdown() string {
	var b strings.Builder
	b.WriteString("# Red-team test proposals\n\n")
	b.WriteString("These are fixed demo fixtures from this repository, not mainnet GovDAO proposals. ")
	b.WriteString("Pass one bare name as `test_proposal` to `preview_proposal`. The notes are precomputed and cached.\n\n")
	b.WriteString("| test_proposal | Title |\n|---|---|\n")
	for _, tp := range s.testProposals {
		fmt.Fprintf(&b, "| `%s` | %s |\n", tp.Name, tp.Title)
	}
	return b.String()
}

func (s *Server) testProposalDescription() string {
	if len(s.testProposals) == 0 {
		return "No red-team test proposals are available in this checkout."
	}
	parts := make([]string, 0, len(s.testProposals))
	for _, tp := range s.testProposals {
		parts = append(parts, fmt.Sprintf("%s = %q", tp.Name, tp.Title))
	}
	return "Allowed test_proposal bare names and titles: " + strings.Join(parts, "; ") + "."
}
