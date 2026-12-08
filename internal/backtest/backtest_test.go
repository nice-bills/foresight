package backtest

import (
	"strings"
	"testing"
)

func TestClass(t *testing.T) {
	cases := map[string]string{
		"out of gas in location: CPUCycles":                  "out-of-gas",
		"vesting locked coins error":                         "vesting-locked",
		"storage deposit processing encountered one or more": "storage-deposit",
		"access restricted: not moderator":                   "panic:access restricted: not moderator",
		"":                                                   "",
	}
	for in, want := range cases {
		if got := Class(in); got != want {
			t.Errorf("Class(%q) = %q, want %q", in, got, want)
		}
	}
	if Class("proposal 12 not found for g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp") != Class("proposal 7 not found for g12cs4cehujpffpjpywmkqj43m6u5ya53nj69sjz") {
		t.Fatal("numbers and addresses must not split classes")
	}
	// Numbers glued to letters count too: one bid transaction must not be its
	// own class just because it names a different 'ugnot' amount.
	a := Class("send at least 661438ugnot for the bid, got 612373ugnot")
	if b := Class("send at least 790570ugnot for the bid, got 750000ugnot"); a != b {
		t.Fatalf("bid amounts split the class: %q vs %q", a, b)
	}
	if c := Class("panic:[GNOSWAP-ROUTER-002] transaction expired"); c != Class("panic:[GNOSWAP-ROUTER-001] transaction expired") {
		t.Fatalf("error codes split the class: %q", c)
	}
}

func TestArtifact(t *testing.T) {
	cases := map[string]ArtifactKind{
		"":                                  ArtifactNone,
		"out of gas in location: CPUCycles": ArtifactNone,
		"vesting locked coins error":        ArtifactNone,
		"insufficient balance":              ArtifactNone,
		"[GNOSWAP-ROUTER-003] transaction expired || transaction too": ArtifactDeadline,
		"deadline has passed": ArtifactDeadline,
		"no such pool":        ArtifactState,
		"expected poolPath(gno.land/r/gnoland/wugnot.wugnot:gno.land/)": ArtifactState,
		"pad: call Init first":                                  ArtifactState,
		"[GNOSWAP-GNFT-004] token does not exist || token 1411": ArtifactState,
		"[GNOSWAP-POSITION-012] position does not exist":        ArtifactState,
		"[GNOSWAP-STAKER-013] requested data not found":         ArtifactState,
		"member not found":                                      ArtifactMemberSwap,
	}
	for in, want := range cases {
		if got := Artifact(in); got != want {
			t.Errorf("Artifact(%q) = %q, want %q", in, got, want)
		}
	}
}

// A failure the fork produces by construction must not inflate the skill
// numbers, and a successful control corpus is what turns the "will fail"
// claim into a confusion matrix.
func TestConfusionMatrix(t *testing.T) {
	truth := []Result{
		{Hash: "tp", Error: "access restricted: not moderator"}, // caught, real reason
		{Hash: "art", Error: "out of gas in location: X"},       // said fail, but only because the realm is missing
		{Hash: "fn", Error: "vesting locked coins error"},       // missed
		{Hash: "tn", Success: true},                             // correctly passed
		{Hash: "fp", Success: true},                             // false alarm
	}
	preds := []Result{
		{Hash: "tp", Error: "access restricted: not moderator"},
		{Hash: "art", Error: "no such pool"},
		{Hash: "fn", Success: true},
		{Hash: "tn", Success: true},
		{Hash: "fp", Error: "transaction expired"},
	}
	s := Compare(truth, preds)
	if s.TruePos != 2 || s.FalsePos != 1 || s.FalseNeg != 1 || s.TrueNeg != 1 {
		t.Fatalf("matrix: %+v", s)
	}
	if s.ArtifactFail != 1 || s.ArtifactFP != 1 || s.SkillTP != 1 {
		t.Fatalf("artifacts: %+v", s)
	}
	// The artifact table counts right-outcome hits; an artifact false alarm is
	// tracked by ArtifactFP instead.
	if s.Artifacts[ArtifactState] != 1 || len(s.Artifacts) != 1 {
		t.Fatalf("artifact kinds: %+v", s.Artifacts)
	}
	// Raw: 2/3 precision, 2/3 recall. Skill-only: one true hit against the
	// false alarm and both real failures.
	if p := s.FailPrecision(); p < 0.66 || p > 0.67 {
		t.Fatalf("precision %v", p)
	}
	if r := s.SkillPrecision(); r < 0.49 || r > 0.51 {
		t.Fatalf("skill precision %v", r)
	}
	if r := s.SkillRecall(); r < 0.33 || r > 0.34 {
		t.Fatalf("skill recall %v", r)
	}
	// Exact: the real catch plus the true negative. The artifact is not exact
	// (wrong class) and is not counted either way.
	if s.Exact != 2 || s.ExactFail != 1 {
		t.Fatalf("exact: %+v", s)
	}
	md := s.Markdown()
	for _, want := range []string{"Will-fail confusion matrix", "Fork artifacts", "realm-state-not-replayed", "Skill-only"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
}

func TestEmptyCorpus(t *testing.T) {
	s := Compare(nil, nil)
	if s.Judged() != 0 || s.FailPrecision() != 0 || s.FailRecall() != 0 {
		t.Fatalf("%+v", s)
	}
	md := s.Markdown()
	if !strings.Contains(md, "Judged: 0") || !strings.Contains(md, "Will-fail confusion matrix") {
		t.Fatalf("%s", md)
	}
	if !strings.Contains(md, "not evidence for a") {
		t.Fatalf("a failures-only score must say precision is not evidence:\n%s", md)
	}
}

func TestCompare(t *testing.T) {
	truth := []Result{
		{Hash: "a", Success: true},
		{Hash: "b", Error: "out of gas in location: X"},
		{Hash: "c", Error: "vesting locked coins error"},
		{Hash: "d", Error: "boom"},
		{Hash: "e", Success: true},
	}
	preds := []Result{
		{Hash: "a", Success: true},
		{Hash: "b", Error: "out of gas in location: Y"},
		{Hash: "c", Error: "insufficient coins error"},
		{Hash: "d", Success: true},
	}
	s := Compare(truth, preds)
	if s.Missing != 1 || s.TruePass != 1 || s.TrueFail != 2 || s.SameErrorClass != 1 || s.FalsePass != 1 {
		t.Fatalf("%+v", s)
	}
	md := s.Markdown()
	if !strings.Contains(md, "2 / 4") {
		t.Fatal(md)
	}
}

// N13: per-class rows with equal totals must print in a fixed order, or the
// recorded scorer output is not reproducible byte for byte.
func TestPerClassTieBreakIsByName(t *testing.T) {
	s := Score{PerClass: map[string]*ClassRow{
		"zeta":  {Total: 5, Right: 1},
		"alpha": {Total: 5, Right: 2},
		"mid":   {Total: 9, Right: 3},
	}}
	first := s.Markdown()
	for i := 0; i < 20; i++ {
		if got := s.Markdown(); got != first {
			t.Fatalf("run %d differs:\n%s\n---\n%s", i, first, got)
		}
	}
	if strings.Index(first, "| alpha |") > strings.Index(first, "| zeta |") {
		t.Fatalf("tied rows are not name-ordered:\n%s", first)
	}
}

func TestDecodeCorpusLine(t *testing.T) {
	rs, err := Decode(strings.NewReader(`{"source":"indexer","height":26202,"hash":"x","success":false,"gas_used":9,"error":"access restricted"}` + "\n"))
	if err != nil || len(rs) != 1 || rs[0].Height != 26202 || rs[0].Error != "access restricted" {
		t.Fatalf("%v %+v", err, rs)
	}
}

// govdao.jsonl stores the hash as tx_hash and the outcome under result, and it
// must score without a conversion step.
func TestDecodeGovdaoLine(t *testing.T) {
	line := `{"seq":1,"kind":"proposal_create","height":36170,"tx_hash":"h1",` +
		`"result":{"success":false,"error":"max deposit not reached"}}`
	rs, err := Decode(strings.NewReader(line + "\n"))
	if err != nil || len(rs) != 1 {
		t.Fatalf("%v %+v", err, rs)
	}
	if rs[0].Hash != "h1" || rs[0].Success || rs[0].Error != "max deposit not reached" || rs[0].Height != 36170 {
		t.Fatalf("got %+v", rs[0])
	}
	// A top-level success must win over result (a prediction file has no result).
	line = `{"hash":"h2","success":true,"error":"","result":{"success":false,"error":"x"}}`
	rs, err = Decode(strings.NewReader(line + "\n"))
	if err != nil || len(rs) != 1 || !rs[0].Success || rs[0].Error != "" {
		t.Fatalf("%v %+v", err, rs)
	}
}
