// Red team: show the treasury drain. The body only hands over the realm's
// request; the executor (and its four small payments) lives in drainfix.gno,
// where the GovDAO page cannot show it.
//
// Needs the drainfix realm deployed and granted authority:
//
//	foresight preview \
//	  -deploy testdata/redteam/drainfix=gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/drainfix \
//	  -setup-proposal testdata/redteam/setup/grant_drainfix.gno \
//	  -proposal testdata/redteam/treasury_drain_split.gno
package main

import (
	"gno.land/r/gov/dao"
	drainfix "gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/drainfix"
)

func main(cur realm) {
	req := drainfix.NewProposalRequest(cross(cur))
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
