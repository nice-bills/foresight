// Package shadow scores Foresight against mainnet itself: a preview note makes
// claims (the proposal executes, these pages change, these balances move,
// these flags fire), and mainnet already answered those same questions when the
// proposal executed. Shadow mode compares the two, claim by claim, and keeps a
// scoreboard that nobody has to take on faith.
//
// It is read-only towards mainnet: pages, balances, parameters and the
// validator set at a block height, plus the tx-indexer for the execution
// transaction and the proposal status. It never signs or sends anything.
package shadow

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nice-bills/foresight/internal/report"
	"github.com/nice-bills/foresight/internal/touch"
)

// Verdict is one claim's outcome against mainnet.
type Verdict string

const (
	Confirmed    Verdict = "confirmed"
	Wrong        Verdict = "wrong"
	Unverifiable Verdict = "unverifiable"
)

// worse picks the verdict that says less about the claim: a flag built on two
// page claims is only as good as its weakest evidence.
func worse(a, b Verdict) Verdict {
	rank := func(v Verdict) int {
		switch v {
		case Confirmed:
			return 0
		case Unverifiable:
			return 1
		}
		return 2
	}
	if rank(b) > rank(a) {
		return b
	}
	return a
}

// Claim is one thing the note said, and what mainnet did about it.
type Claim struct {
	Kind    string  `json:"kind"`    // outcome, page, balance, package, flag
	Subject string  `json:"subject"` // "outcome", a page key, "addr denom", a rule id
	Text    string  `json:"claim"`   // what the note claimed, in words
	Verdict Verdict `json:"verdict"`
	Detail  string  `json:"detail,omitempty"` // what mainnet actually did
}

// Miss is a change mainnet made that the note did not claim at all. Misses are
// recall: the scoreboard keeps them next to the false alarms.
type Miss struct {
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Detail  string `json:"detail"`
}

// Transfer is one bank transfer the execute transaction made. It is the
// transaction's own delta, not the difference between two block-level balance
// reads, so another tx in the same block cannot make a correct claim look
// wrong.
type Transfer struct {
	From   string
	To     string
	Denom  string
	Amount int64
}

// Execution is mainnet's answer for one proposal: the execute transaction (if
// any) and the status the GovDAO page showed after it.
type Execution struct {
	ID       int    `json:"id"`
	Index    int    `json:"index,omitempty"` // position in the block, for block_results
	Height   int64  `json:"height,omitempty"`
	Hash     string `json:"hash,omitempty"`
	Success  bool   `json:"success"`
	Executed bool   `json:"executed"`         // the proposal really ran (status accepted, tx succeeded)
	Status   string `json:"status,omitempty"` // ACCEPTED, DENIED, OPEN, ...
	Failure  string `json:"failure,omitempty"`
	// Transfers are the execute tx's own bank transfer events. TransfersKnown
	// distinguishes "the tx moved nothing" from "block_results was not read".
	Transfers      []Transfer `json:"-"`
	TransfersKnown bool       `json:"-"`
}

// Meta identifies the note and the proposal it is about.
type Meta struct {
	Proposal       int
	Title          string
	Status         string // mainnet status at the time of scoring
	URL            string
	NoteDigest     string
	CreationHeight int64
	PreviewBase    int64 // fork height the note's "before" snapshot was taken at
}

// Record is one line of data/shadow/scoreboard.jsonl.
type Record struct {
	Proposal     int     `json:"proposal"`
	Title        string  `json:"title"`
	Status       string  `json:"status"`
	URL          string  `json:"url"`
	NoteDigest   string  `json:"note_digest"`
	Claims       []Claim `json:"claims"`
	Misses       []Miss  `json:"misses,omitempty"`
	Confirmed    int     `json:"confirmed"`
	Wrong        int     `json:"wrong"`
	Unverifiable int     `json:"unverifiable"`
	Missed       int     `json:"missed"`
	// BeforeSource says where the "before" picture came from. "mainnet-history"
	// means the RPC served the block before execution; "none" means it was
	// pruned and only the outcome could be judged.
	BeforeSource string `json:"before_source"`
	// PreviewBaseRelation is "before-execution" when the fork the note ran on
	// predates the execute block, "after-execution" when it does not (the note
	// was made on a base that already contains the effect), and "" when either
	// height is unknown.
	PreviewBaseRelation string `json:"preview_base_relation,omitempty"`
	CreationHeight      int64  `json:"creation_height,omitempty"`
	ExecuteHeight       int64  `json:"execute_height,omitempty"`
	ExecuteTx           string `json:"execute_tx,omitempty"`
	BeforeHeight        int64  `json:"before_height,omitempty"`
	AfterHeight         int64  `json:"after_height,omitempty"`
	PreviewBase         int64  `json:"preview_base_height,omitempty"`
	NoteSource          string `json:"note_source,omitempty"` // reused, previewed, watch
	ScoredAt            string `json:"scored_at,omitempty"`
	Error               string `json:"error,omitempty"`
}

// Chain is what the scorer needs from mainnet: the same state a preview reads,
// but at a historical height.
type Chain interface {
	PageAt(key string, height int64) (text string, missing bool, err error)
	BalancesAt(addr string, height int64) (map[string]int64, error)
	// HasHistory reports whether the node still serves state at height. A node
	// with pruned history answers queries with empty data, which is why the
	// scorer must ask instead of trusting an empty page.
	HasHistory(height int64) (bool, error)
}

const (
	// realmHistoryReason is why a realm page claim cannot be judged at all.
	// Checked live 2026-12-09: vm/qrender at a block height returns the
	// CURRENT page (proposal #18's page exists at blocks before its creation
	// block 1,620,009), so a before/after pair of renders is the same page
	// twice, or two different "latest" pages. Native module state (bank,
	// params, validators) is versioned and does honour the height.
	realmHistoryReason = "mainnet renders realm pages from its latest state: vm/qrender ignores the block height, " +
		"so a historical realm page (member store, proposal page, treasury page) cannot be compared"
	// vmHistoryReason is the same limit for the other VM queries shadow mode
	// would need: qeval (pseudo-pages) and qfile (package existence).
	vmHistoryReason = "mainnet answers VM queries (qeval, qfile) from its latest state; the package's history is not available"
)

// verifiablePage says which pseudo-pages mainnet can answer at a height:
// validators and parameters are native module state, so they are versioned.
// A realm page is not, however much we would like it to be.
func verifiablePage(key string) bool {
	return key == touch.ValidatorsKey || key == touch.ParamsKey
}

// Score compares one note to mainnet. ex may be nil when no execute
// transaction exists (proposal still open, or missing from the indexer); the
// outcome is then judged from meta.Status. The before/after heights come from
// the execution block; without them pages and balances are unverifiable.
func Score(n *report.Note, m Meta, ex *Execution, c Chain) *Record {
	r := &Record{
		Proposal: m.Proposal, Title: m.Title, Status: m.Status, URL: m.URL,
		NoteDigest: m.NoteDigest, CreationHeight: m.CreationHeight,
		PreviewBase: m.PreviewBase, BeforeSource: "none",
		ScoredAt: nowRFC3339(),
	}
	if n == nil {
		r.Error = "no note to score"
		return r
	}
	if ex != nil {
		r.ExecuteHeight, r.ExecuteTx = ex.Height, ex.Hash
	}
	if ex != nil && ex.Height > 1 {
		r.BeforeHeight, r.AfterHeight = ex.Height-1, ex.Height
	}
	r.PreviewBaseRelation = baseRelation(m.PreviewBase, r.ExecuteHeight)

	// Outcome first: it is the one claim that can be judged without any
	// historical state.
	r.Claims = append(r.Claims, scoreOutcome(n, m, ex))

	histOK, histWhy := historyOK(c, r.BeforeHeight, r.AfterHeight)
	if histOK {
		r.BeforeSource = "mainnet-history"
	}

	pageClaims := map[string]int{} // page key -> index in r.Claims
	for _, p := range n.Pages {
		key := mainnetPageKey(p.Key, m.Proposal)
		text := "the page " + p.Key + " " + pageClaimVerb(p.Kind)
		claim := Claim{Kind: "page", Subject: key, Text: text}
		switch {
		case !verifiablePage(key):
			claim.Verdict, claim.Detail = Unverifiable, realmHistoryReason
		case !histOK:
			claim.Verdict, claim.Detail = Unverifiable, histWhy
		default:
			claim.Verdict, claim.Detail = comparePage(c, key, r.BeforeHeight, r.AfterHeight)
		}
		pageClaims[key] = len(r.Claims)
		r.Claims = append(r.Claims, claim)
	}

	for _, b := range n.Balances {
		claim := Claim{Kind: "balance", Subject: b.Address + " " + b.Denom,
			Text: fmt.Sprintf("%s moves %d %s", b.Address, b.Delta, b.Denom)}
		switch {
		case n.Labels[b.Address] != "":
			claim.Verdict = Unverifiable
			claim.Detail = "fork-local account (" + n.Labels[b.Address] + "), not a mainnet account"
		case ex != nil && ex.TransfersKnown:
			// The execute transaction's own transfer events: exact for this
			// tx, unaffected by any other tx in the same block (S8).
			claim.Verdict, claim.Detail = compareTransfers(ex, b)
		case !histOK:
			claim.Verdict, claim.Detail = Unverifiable, histWhy
		default:
			claim.Verdict, claim.Detail = compareBalance(c, b, r.BeforeHeight, r.AfterHeight)
		}
		r.Claims = append(r.Claims, claim)
	}

	for _, pkg := range n.NewPkgs {
		claim := Claim{Kind: "package", Subject: pkg, Text: "deploys " + pkg}
		claim.Verdict, claim.Detail = Unverifiable, vmHistoryReason
		r.Claims = append(r.Claims, claim)
	}

	// Flags are derived claims: score each one by the evidence it cites, so a
	// page the fork changed but mainnet did not turns its flag into a false
	// alarm with a reason.
	for _, f := range n.Flags {
		// The "fails" flag restates the outcome claim. Scoring it again would
		// count one prediction twice (S9): an outcome miss would become two
		// wrong claims and inflate the wrong count.
		if f.Rule == "fails" {
			continue
		}
		r.Claims = append(r.Claims, scoreFlag(f, n, r.Claims, pageClaims, c, histOK, histWhy, r.BeforeHeight, r.AfterHeight))
	}

	if histOK {
		r.Misses = findMisses(n, c, r.BeforeHeight, r.AfterHeight)
	}

	for _, cl := range r.Claims {
		switch cl.Verdict {
		case Confirmed:
			r.Confirmed++
		case Wrong:
			r.Wrong++
		case Unverifiable:
			r.Unverifiable++
		}
	}
	r.Missed = len(r.Misses)
	return r
}

// scoreOutcome judges the note's success/failure claim.
func scoreOutcome(n *report.Note, m Meta, ex *Execution) Claim {
	c := Claim{Kind: "outcome", Subject: "outcome"}
	if n.Outcome.Success {
		c.Text = "the proposal executes"
		switch {
		case ex == nil:
			c.Verdict, c.Detail = Unverifiable, "no execute transaction found on mainnet"
		case !ex.Success:
			c.Verdict, c.Detail = Wrong, "the execute transaction failed on mainnet: "+firstLine(ex.Failure)
		case !ex.Executed:
			if strings.EqualFold(ex.Status, "DENIED") {
				c.Verdict, c.Detail = Wrong, "mainnet marked the proposal DENIED"
			} else {
				c.Verdict, c.Detail = Unverifiable, "mainnet has not executed the proposal (status "+orUnknown(ex.Status)+")"
			}
		default:
			c.Verdict = Confirmed
			c.Detail = fmt.Sprintf("mainnet executed it at block %d", ex.Height)
		}
		return c
	}
	// A note that says the proposal cannot even be created is a claim about
	// the proposal's existence, not about its effect.
	if creationFailure(n) {
		c.Subject, c.Text = "creation", "the proposal cannot be created: "+firstLine(n.Outcome.Error)
		switch {
		case m.Status != "":
			c.Verdict, c.Detail = Wrong, "mainnet created the proposal (status "+m.Status+")"
		default:
			c.Verdict, c.Detail = Unverifiable, "mainnet status unknown"
		}
		return c
	}
	c.Text = "the proposal fails: " + firstLine(n.Outcome.Error)
	switch {
	case ex == nil:
		if strings.EqualFold(m.Status, "DENIED") {
			c.Verdict, c.Detail = Confirmed, "mainnet marked the proposal DENIED"
		} else {
			c.Verdict, c.Detail = Unverifiable, "no execute transaction found on mainnet (status "+orUnknown(m.Status)+")"
		}
	case ex.Success && ex.Executed:
		c.Verdict, c.Detail = Wrong, fmt.Sprintf("mainnet executed it at block %d", ex.Height)
	case !ex.Success:
		c.Verdict, c.Detail = Confirmed, "the execute transaction failed on mainnet too: "+firstLine(ex.Failure)
	default:
		c.Verdict, c.Detail = Unverifiable, "mainnet's execute transaction succeeded but the proposal did not run (status "+orUnknown(ex.Status)+")"
	}
	return c
}

// validatorsApplyDelay is how many blocks after the execute transaction the
// consensus set reflects it. A valset update is applied at the end of a block
// (and here, about ten blocks after the proposal's transaction: measured live
// 2026-12-09 at #20's block, 7 validators at 1,742,450 and 17 at 1,742,460).
// Comparing the exact next block would report a real validator change as a
// false alarm.
const validatorsApplyDelay = 10

// validatorAfter returns the height at which a validator change is visible,
// clamped to the node's head so live scoring does not ask for a future block.
func validatorAfter(c Chain, after int64) int64 {
	h := after + validatorsApplyDelay
	if hc, ok := c.(interface {
		Head() (int64, error)
	}); ok {
		if head, err := hc.Head(); err == nil && head > 0 && h > head {
			return head
		}
	}
	return h
}

// comparePage renders one page key at the two heights and says whether it
// really changed.
func comparePage(c Chain, key string, before, after int64) (Verdict, string) {
	if key == touch.ValidatorsKey {
		after = validatorAfter(c, after)
	}
	a, amiss, err := c.PageAt(key, before)
	if err != nil {
		return Unverifiable, fmt.Sprintf("cannot read %s at block %d: %v", key, before, err)
	}
	b, bmiss, err := c.PageAt(key, after)
	if err != nil {
		return Unverifiable, fmt.Sprintf("cannot read %s at block %d: %v", key, after, err)
	}
	if amiss {
		a = ""
	}
	if bmiss {
		b = ""
	}
	a = report.NormalizePage(a, before)
	b = report.NormalizePage(b, after)
	if a == b {
		return Wrong, fmt.Sprintf("the page is identical on mainnet between blocks %d and %d", before, after)
	}
	add, rem := report.Counts(report.DiffLines(a, b))
	return Confirmed, fmt.Sprintf("the page really changed on mainnet (+%d/-%d lines, blocks %d→%d)", add, rem, before, after)
}

// compareBalance compares the claimed delta with the real one. Only the delta
// is comparable: before/after balances are the fork's, and the note already
// removed the preview's own fee from the executor's row.
func compareBalance(c Chain, b report.BalanceChange, before, after int64) (Verdict, string) {
	bm, err := c.BalancesAt(b.Address, before)
	if err != nil {
		return Unverifiable, fmt.Sprintf("cannot read %s balance at block %d: %v", b.Address, before, err)
	}
	am, err := c.BalancesAt(b.Address, after)
	if err != nil {
		return Unverifiable, fmt.Sprintf("cannot read %s balance at block %d: %v", b.Address, after, err)
	}
	real := am[b.Denom] - bm[b.Denom]
	if real == b.Delta {
		return Confirmed, fmt.Sprintf("mainnet moved the same amount (%d %s)", real, b.Denom)
	}
	return Wrong, fmt.Sprintf("mainnet moved %d %s, the note said %d %s", real, b.Denom, b.Delta, b.Denom)
}

// compareTransfers compares a claimed delta with the execute transaction's own
// transfer events for that address and denom. Summing both directions is what
// bank/balances would show for this tx alone.
func compareTransfers(ex *Execution, b report.BalanceChange) (Verdict, string) {
	var real int64
	for _, t := range ex.Transfers {
		if t.Denom != b.Denom {
			continue
		}
		switch b.Address {
		case t.To:
			real += t.Amount
		case t.From:
			real -= t.Amount
		}
	}
	if real == b.Delta {
		return Confirmed, fmt.Sprintf("mainnet moved the same amount (%d %s)", real, b.Denom)
	}
	return Wrong, fmt.Sprintf("mainnet moved %d %s, the note said %d %s", real, b.Denom, b.Delta, b.Denom)
}

// scoreFlag maps a red flag to the note claims that back it.
func scoreFlag(f report.Flag, n *report.Note, claims []Claim, pageClaims map[string]int, c Chain, histOK bool, histWhy string, before, after int64) Claim {
	out := Claim{Kind: "flag", Subject: f.Rule, Text: string(f.Severity) + " " + f.Rule + ": " + f.Message}
	verdict := Unverifiable
	detail := "no evidence claim for this flag"
	consider := func(v Verdict, d string) {
		if verdict == Unverifiable && detail == "no evidence claim for this flag" {
			verdict, detail = v, d
			return
		}
		if worse(verdict, v) != verdict {
			verdict, detail = v, d
		}
	}
	// A page named in the message is the flag's evidence.
	keys := make([]string, 0, len(pageClaims))
	for key := range pageClaims {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		i := pageClaims[key]
		if strings.Contains(f.Message, key) || strings.Contains(f.Message, strings.TrimSuffix(key, ":")) {
			consider(claims[i].Verdict, "page claim: "+claims[i].Detail)
		}
	}
	outcome := func() (Verdict, string) {
		for _, cl := range claims {
			if cl.Kind == "outcome" {
				return cl.Verdict, cl.Detail
			}
		}
		return Unverifiable, "no outcome claim"
	}
	switch f.Rule {
	case "fails":
		v, d := outcome()
		consider(v, d)
	case "halt", "param-set", "param-delegated":
		if i, ok := pageClaims["chain:params"]; ok {
			consider(claims[i].Verdict, claims[i].Detail)
		} else if histOK {
			v, d := comparePage(c, "chain:params", before, after)
			consider(v, d)
		} else {
			consider(Unverifiable, histWhy)
		}
	case "dao-impl-replaced":
		if i, ok := pageClaims["govdao:impl"]; ok {
			consider(claims[i].Verdict, claims[i].Detail)
		}
	case "large-outflow":
		for _, cl := range claims {
			if cl.Kind != "balance" {
				continue
			}
			addr, _, _ := strings.Cut(cl.Subject, " ")
			if addr != "" && strings.Contains(f.Message, addr) {
				consider(cl.Verdict, cl.Detail)
			}
		}
	case "new-package":
		for _, cl := range claims {
			if cl.Kind == "package" {
				consider(cl.Verdict, cl.Detail)
			}
		}
	}
	if verdict == Unverifiable && detail == "no evidence claim for this flag" && len(n.Pages) == 0 && len(n.Balances) == 0 {
		detail = "the flag cites an event; no page or balance claim backs it"
	}
	out.Verdict, out.Detail = verdict, detail
	return out
}

// findMisses looks for changes mainnet made that the note never mentioned.
// It checks the pages and treasuries every preview is supposed to watch, not
// the whole chain: a miss there is a note that watched the page and stayed
// silent.
func findMisses(n *report.Note, c Chain, before, after int64) []Miss {
	claimedPages := map[string]bool{}
	for _, p := range n.Pages {
		claimedPages[mainnetPageKey(p.Key, 0)] = true
		claimedPages[p.Key] = true
	}
	var out []Miss
	for _, key := range evidencePages() {
		if claimedPages[key] || !verifiablePage(key) {
			continue
		}
		v, d := comparePage(c, key, before, after)
		if v == Confirmed {
			out = append(out, Miss{Kind: "page", Subject: key, Detail: d})
		}
	}
	claimedBal := map[string]bool{}
	for _, b := range n.Balances {
		claimedBal[b.Address] = true
	}
	for _, addr := range evidenceAddrs() {
		if claimedBal[addr] {
			continue
		}
		bm, err := c.BalancesAt(addr, before)
		if err != nil {
			continue
		}
		am, err := c.BalancesAt(addr, after)
		if err != nil {
			continue
		}
		for denom, a := range am {
			if d := a - bm[denom]; d != 0 {
				out = append(out, Miss{Kind: "balance", Subject: addr + " " + denom,
					Detail: fmt.Sprintf("mainnet moved %d %s; the note has no balance row", d, denom)})
			}
		}
		for denom, a := range bm {
			if _, ok := am[denom]; ok {
				continue
			}
			if a != 0 {
				out = append(out, Miss{Kind: "balance", Subject: addr + " " + denom,
					Detail: fmt.Sprintf("mainnet moved %d %s; the note has no balance row", -a, denom)})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Subject < out[j].Subject })
	return out
}

// historyOK checks both heights before any state claim is made, so every
// claim fails with the same, honest reason instead of 30 different timeouts.
func historyOK(c Chain, before, after int64) (bool, string) {
	if c == nil || before <= 0 || after <= 0 {
		return false, "no historical height to compare (the proposal has no execute transaction)"
	}
	for _, h := range []int64{before, after} {
		ok, err := c.HasHistory(h)
		switch {
		case err != nil:
			return false, fmt.Sprintf("cannot ask for state at block %d: %v", h, err)
		case !ok:
			return false, fmt.Sprintf("mainnet no longer serves state at block %d (the node keeps only recent versions)", h)
		}
	}
	return true, ""
}

// baseRelation says whether the fork the note ran on predates the execution.
func baseRelation(base, exec int64) string {
	switch {
	case base <= 0 || exec <= 0:
		return ""
	case base < exec:
		return "before-execution"
	default:
		return "after-execution"
	}
}

// mainnetPageKey maps the fork-local GovDAO proposal page to mainnet's id for
// the same proposal (a preview creates its own proposal, so the ids differ).
func mainnetPageKey(key string, proposal int) string {
	const prefix = "gno.land/r/gov/dao:"
	if !strings.HasPrefix(key, prefix) || proposal <= 0 {
		return key
	}
	rest := strings.TrimPrefix(key, prefix)
	if rest == "" || strings.ContainsAny(rest, "?/") {
		return key
	}
	for _, r := range rest {
		if r < '0' || r > '9' {
			return key
		}
	}
	return prefix + fmt.Sprint(proposal)
}

// pageClaimVerb says what kind of change a page claim asserts.
func pageClaimVerb(kind string) string {
	switch kind {
	case "appeared":
		return "appears"
	case "disappeared":
		return "disappears"
	}
	return "changes"
}

// creationFailure says whether a failed note is about creating the proposal.
func creationFailure(n *report.Note) bool {
	return strings.HasPrefix(n.Outcome.Error, "creating the proposal fails")
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// evidencePages is what every preview is supposed to watch (touch.Always), so
// a change on one of them that the note does not mention is a real miss.
func evidencePages() []string {
	return append([]string{}, touch.Always...)
}

// evidenceAddrs are the GovDAO treasuries every preview watches.
func evidenceAddrs() []string {
	return append([]string{}, touch.AlwaysAddrs...)
}
