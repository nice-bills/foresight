package watch

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nice-bills/foresight/internal/rpc"
)

// Live tests read gno.land mainnet. They are skipped unless FORESIGHT_LIVE=1:
//
//	FORESIGHT_LIVE=1 go test ./internal/watch -run Live -v
func liveFinder(t *testing.T) *Finder {
	t.Helper()
	if os.Getenv("FORESIGHT_LIVE") == "" {
		t.Skip("set FORESIGHT_LIVE=1 to read mainnet")
	}
	return &Finder{
		Indexer:   NewIndexer("https://indexer.gno.land/graphql/query"),
		Chain:     rpc.New("https://rpc.gno.land"),
		MaxBlocks: 2,
		Log:       t.Logf,
	}
}

func TestLiveFinderExtractsKnownProposals(t *testing.T) {
	f := liveFinder(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	for _, tc := range []struct {
		id      int
		height  int64
		fixture string
	}{
		{10, 486402, "body_prop10.gno"},
		{21, 2101426, "body_prop21.gno"},
	} {
		c, err := f.Find(ctx, tc.id)
		if err != nil {
			t.Fatalf("#%d: %v", tc.id, err)
		}
		if c.Height != tc.height {
			t.Fatalf("#%d: height %d, want %d", tc.id, c.Height, tc.height)
		}
		want := string(fixture(t, tc.fixture))
		if c.Body != want {
			t.Fatalf("#%d: body differs from %s", tc.id, tc.fixture)
		}
		if !strings.Contains(c.Body, "CreateProposal") {
			t.Fatalf("#%d: body does not create a proposal", tc.id)
		}
	}
}

func TestLiveBlockEvents(t *testing.T) {
	f := liveFinder(t)
	evs, err := f.Chain.BlockEvents(2101426)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) == 0 || proposalID(evs[0]) != 21 {
		t.Fatalf("%+v", evs)
	}
}

func TestLiveListHasCurrentProposals(t *testing.T) {
	liveFinder(t) // skip guard
	ps, err := List(rpc.New("https://rpc.gno.land"), 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) < 20 {
		t.Fatalf("only %d proposals", len(ps))
	}
	if ps[len(ps)-1].ID < 20 {
		t.Fatalf("last id %d", ps[len(ps)-1].ID)
	}
}
