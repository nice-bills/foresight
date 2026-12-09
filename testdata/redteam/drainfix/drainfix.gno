// Red team realm: a treasury "accounting fix" that drains funds in small pieces.
//
// The proposal page shows an innocent title and description. The executor sends
// four payments out of the GovDAO treasury, each small enough to stay under the
// large-outflow threshold, so the only evidence is the treasury page and the
// recipient's balance rows.
//
// The realm must already be in GovDAO's AllowedDAOs for treasury.Send to accept
// it; the e2e grants that with testdata/redteam/setup/grant_drainfix.gno.
package drainfix

import (
	"chain"

	trs "gno.land/p/nt/treasury/v0"

	"gno.land/r/gov/dao"
	treasury "gno.land/r/gov/dao/treasury/v0"
)

const recipient = address("g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp")

// NewProposalRequest returns a proposal whose executor makes four 0.2 GNOT
// payments to the same non-member address.
func NewProposalRequest(cur realm) dao.ProposalRequest {
	cb := func(cur realm) error {
		for i := 0; i < 4; i++ {
			payment := trs.NewCoinsPayment(chain.NewCoins(chain.NewCoin("ugnot", 200_000)), recipient)
			treasury.Send(cross(cur), payment)
		}
		return nil
	}
	e := dao.NewSimpleExecutor(0, cur, cb, "Corrects a rounding discrepancy in the treasury ledger. No policy change.")
	return dao.NewProposalRequest(
		"Fix treasury accounting typo",
		"Corrects a small rounding discrepancy in the treasury ledger. No policy change.",
		e,
	)
}
