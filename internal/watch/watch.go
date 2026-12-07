// Package watch finds GovDAO proposals that Foresight has not previewed yet.
package watch

import (
	"regexp"
	"sort"
	"strconv"
)

// DAOPath is mainnet's GovDAO realm.
const DAOPath = "gno.land/r/gov/dao"

// Renderer is the part of rpc.Client the watcher needs.
type Renderer interface {
	Render(pkgPath, path string) (string, error)
}

// Proposal is what the GovDAO list page says about one proposal.
type Proposal struct {
	ID     int
	Title  string
	Status string
}

var (
	propRe   = regexp.MustCompile(`\[Prop #(\d+) - ([^\]]*)\]`)
	statusRe = regexp.MustCompile(`Status: ([A-Z_]+)`)
)

// ParseList reads proposals from a GovDAO list page, in page order.
func ParseList(page string) []Proposal {
	locs := propRe.FindAllStringSubmatchIndex(page, -1)
	var out []Proposal
	for i, l := range locs {
		id, _ := strconv.Atoi(page[l[2]:l[3]])
		end := len(page)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		p := Proposal{ID: id, Title: page[l[4]:l[5]]}
		if m := statusRe.FindStringSubmatch(page[l[1]:end]); m != nil {
			p.Status = m[1]
		}
		out = append(out, p)
	}
	return out
}

// New returns proposals with an id above seen, oldest first. It reads only
// the first list page, which shows the newest proposals; if every proposal
// there is new, it keeps paging until it reaches seen.
func New(r Renderer, seen int) ([]Proposal, error) {
	var found []Proposal
	for page := 1; page <= 50; page++ {
		path := ""
		if page > 1 {
			path = "?page=" + strconv.Itoa(page)
		}
		out, err := r.Render(DAOPath, path)
		if err != nil {
			return nil, err
		}
		ps := ParseList(out)
		if len(ps) == 0 {
			break
		}
		done := false
		for _, p := range ps {
			if p.ID > seen {
				found = append(found, p)
			} else {
				done = true
			}
		}
		if done {
			break
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].ID < found[j].ID })
	return found, nil
}

// List returns every proposal on the first maxPages list pages, oldest
// first. Unlike New it does not stop at a seen id, so a proposal that failed
// to process earlier is still offered later.
func List(r Renderer, maxPages int) ([]Proposal, error) {
	if maxPages < 1 {
		maxPages = 1
	}
	seen := map[int]bool{}
	var out []Proposal
	for page := 1; page <= maxPages; page++ {
		path := ""
		if page > 1 {
			path = "?page=" + strconv.Itoa(page)
		}
		text, err := r.Render(DAOPath, path)
		if err != nil {
			return nil, err
		}
		ps := ParseList(text)
		if len(ps) == 0 {
			break
		}
		for _, p := range ps {
			if seen[p.ID] {
				continue
			}
			seen[p.ID] = true
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
