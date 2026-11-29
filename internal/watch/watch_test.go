package watch

import (
	"strings"
	"testing"
)

const page1 = `# GovDAO
## Proposals
### [Prop #20 - Add 10 validators to the valset](/r/gov/dao:20)
Author: [@aeddi](/u/aeddi)

Status: ACCEPTED

---

### [Prop #19 - Set node halt height](/r/gov/dao:19)
Status: ACTIVE

---
**1** | [2](?page=2)
`

type fake map[string]string

func (f fake) Render(pkg, path string) (string, error) { return f[path], nil }

func TestParseList(t *testing.T) {
	ps := ParseList(page1)
	if len(ps) != 2 || ps[0].ID != 20 || ps[0].Status != "ACCEPTED" || ps[1].Status != "ACTIVE" {
		t.Fatalf("%+v", ps)
	}
	if !strings.HasPrefix(ps[1].Title, "Set node") {
		t.Fatal(ps[1].Title)
	}
}

func TestNewStopsAtSeen(t *testing.T) {
	got, err := New(fake{"": page1}, 19)
	if err != nil || len(got) != 1 || got[0].ID != 20 {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestNewPages(t *testing.T) {
	f := fake{"": page1, "?page=2": "### [Prop #18 - x](/r/gov/dao:18)\nStatus: ACCEPTED\n"}
	got, _ := New(f, 17)
	if len(got) != 3 || got[0].ID != 18 {
		t.Fatalf("%+v", got)
	}
}
