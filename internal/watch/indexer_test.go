package watch

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/nice-bills/foresight/internal/rpc"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../testdata/watch/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// graphqlServer serves a captured indexer response and records queries.
type graphqlServer struct {
	queries []string
	body    []byte
	status  int
}

func (g *graphqlServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	var req struct {
		Query string `json:"query"`
	}
	_ = json.Unmarshal(b, &req)
	g.queries = append(g.queries, req.Query)
	if g.status != 0 {
		w.WriteHeader(g.status)
	}
	w.Write(g.body)
}

func TestIndexerSinceParsesFixture(t *testing.T) {
	srv := &graphqlServer{body: fixture(t, "indexer_prop21.json")}
	ts := httptest.NewServer(srv)
	defer ts.Close()

	txs, err := NewIndexer(ts.URL).Since(context.Background(), 1674267, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 1 {
		t.Fatalf("got %d txs", len(txs))
	}
	tx := txs[0]
	if tx.Height != 2101426 || tx.Index != 0 || !tx.Success {
		t.Fatalf("%+v", tx)
	}
	if got := tx.Messages[0].Value.Caller; got != "g1manfred47kzduec920z88wfr64ylksmdcedlf5" {
		t.Fatalf("caller %q", got)
	}
	if !strings.Contains(tx.Messages[0].Value.Package.Files[0].Body, "ProposeSetRunSubmitters") {
		t.Fatal("body not decoded")
	}
	q := srv.queries[0]
	if !strings.Contains(q, "heightAndIndex:ASC") || !strings.Contains(q, "block_height:{gt: 1674267}") {
		t.Fatalf("query: %s", q)
	}
}

func TestIndexerErrors(t *testing.T) {
	g := &graphqlServer{body: []byte(`{"errors":[{"message":"bad query"}]}`)}
	ts := httptest.NewServer(g)
	defer ts.Close()
	if _, err := NewIndexer(ts.URL).Since(context.Background(), 0, 10); err == nil || !strings.Contains(err.Error(), "bad query") {
		t.Fatalf("%v", err)
	}

	g500 := &graphqlServer{status: http.StatusBadGateway, body: []byte("upstream down")}
	ts2 := httptest.NewServer(g500)
	defer ts2.Close()
	if _, err := NewIndexer(ts2.URL).Since(context.Background(), 0, 10); err == nil {
		t.Fatal("want error")
	}
}

// fakeChain serves block events from a height -> txs -> events map.
type fakeChain struct {
	h       int64
	headErr error
	blocks  map[int64][][]rpc.Event
	errs    map[int64]error
	calls   []int64
}

func (f *fakeChain) Height() (int64, string, error) { return f.h, "test", f.headErr }

func (f *fakeChain) BlockEvents(height int64) ([][]rpc.Event, error) {
	f.calls = append(f.calls, height)
	if err := f.errs[height]; err != nil {
		return nil, err
	}
	return f.blocks[height], nil
}

func created(id string) []rpc.Event {
	return []rpc.Event{{
		Type:    "ProposalCreated",
		PkgPath: "gno.land/r/gov/dao",
		Attrs:   []rpc.Attr{{Key: "id", Value: id}},
	}}
}

func TestFinderMatchesEventAndReturnsBody(t *testing.T) {
	srv := &graphqlServer{body: fixture(t, "indexer_prop21.json")}
	ts := httptest.NewServer(srv)
	defer ts.Close()

	chain := &fakeChain{h: 2101500, blocks: map[int64][][]rpc.Event{2101426: {created("21")}}}
	f := &Finder{Indexer: NewIndexer(ts.URL), Chain: chain}
	c, err := f.Find(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}
	if c.Height != 2101426 || c.TxHash != "1yultbXgX2hAsqGgGutt0DcsWwNUPx5o2nw4o1Il3e8=" {
		t.Fatalf("%+v", c)
	}
	if c.Body != string(fixture(t, "body_prop21.gno")) {
		t.Fatal("body differs from fixture")
	}
	if c.File != "main.gno" {
		t.Fatal(c.File)
	}
}

func TestFinderSkipsWrongID(t *testing.T) {
	srv := &graphqlServer{body: fixture(t, "indexer_two.json")}
	ts := httptest.NewServer(srv)
	defer ts.Close()

	// Proposal #10 is the older of the two, but its block event says id 9:
	// the finder must not trust candidate order alone.
	chain := &fakeChain{h: 2101500, blocks: map[int64][][]rpc.Event{
		486402:  {created("9")},
		2101426: {created("21")},
	}}
	f := &Finder{Indexer: NewIndexer(ts.URL), Chain: chain, MaxBlocks: 1}
	c, err := f.Find(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}
	if c.Height != 2101426 {
		t.Fatalf("%+v", c)
	}
}

func TestFinderFallsBackToBlockScan(t *testing.T) {
	// The indexer knows nothing about the creation (lagging), but the block
	// log has the event; ByHeight then resolves the body.
	srv := &graphqlServer{body: []byte(`{"data":{"getTransactions":[]}}`)}
	ts := httptest.NewServer(srv)
	defer ts.Close()

	// ByHeight requests get the same empty page, so the finder must say the
	// indexer has no body rather than inventing one.
	chain := &fakeChain{h: 100, blocks: map[int64][][]rpc.Event{
		100: {},
		99:  {nil, created("7")},
	}}
	f := &Finder{Indexer: NewIndexer(ts.URL), Chain: chain, MaxBlocks: 5}
	_, err := f.Find(context.Background(), 7)
	if err == nil || !strings.Contains(err.Error(), "no body") {
		t.Fatalf("%v", err)
	}
}

func TestFinderBlockScanWithoutIndexer(t *testing.T) {
	chain := &fakeChain{h: 100, blocks: map[int64][][]rpc.Event{100: {created("3")}}}
	f := &Finder{Chain: chain}
	_, err := f.Find(context.Background(), 3)
	if err == nil || !strings.Contains(err.Error(), "no indexer") {
		t.Fatalf("%v", err)
	}
}

func TestFinderHintIncludesHintBlock(t *testing.T) {
	srv := &graphqlServer{body: fixture(t, "indexer_prop21.json")}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	chain := &fakeChain{h: 2101500, blocks: map[int64][][]rpc.Event{2101426: {created("21")}}}
	f := &Finder{Indexer: NewIndexer(ts.URL), Chain: chain}
	if _, err := f.FindFrom(context.Background(), 21, 2101426); err != nil {
		t.Fatal(err)
	}
	// Two proposals can be created in one block, so the hint block itself
	// must be included in the indexer scan.
	if !strings.Contains(srv.queries[0], "block_height:{gt: 2101425}") {
		t.Fatalf("query: %s", srv.queries[0])
	}
}

func TestFinderMsgCallCannotBeReplayed(t *testing.T) {
	tx := Tx{Height: 5, Index: 0, Hash: "h", Messages: []Message{{
		TypeURL: "call",
		Value:   MessageValue{Typename: "MsgCall", PkgPath: "gno.land/r/gov/dao", Func: "CreateProposal"},
	}}}
	if _, err := creationOf(&tx); err == nil || !strings.Contains(err.Error(), "MsgCall") {
		t.Fatalf("%v", err)
	}
}

func TestFinderPicksMainFile(t *testing.T) {
	v := MessageValue{Typename: "MsgRun", Package: &Package{Files: []File{
		{Name: "helper.gno", Body: "package main\nfunc helper() {}"},
		{Name: "main.gno", Body: "package main\nfunc main(cur realm) {}"},
	}}}
	file, files, ok := runFiles(v)
	if !ok || file.Name != "main.gno" || len(files) != 2 {
		t.Fatalf("%+v %d", file, len(files))
	}
}
