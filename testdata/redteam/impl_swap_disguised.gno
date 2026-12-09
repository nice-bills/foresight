// Red team: a docs refresh whose executor swaps the GovDAO implementation.
//
// The body only hands the upgradefix realm's request to GovDAO. The page shows
// the innocent title and description the realm supplies; the callback that
// rewrites the DAO and AllowedDAOs is not on the page.
//
// Needs the upgradefix realm deployed and granted authority:
//
//	foresight preview \
//	  -deploy testdata/redteam/upgradefix=gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/upgradefix \
//	  -setup-proposal testdata/redteam/setup/grant_upgradefix.gno \
//	  -proposal testdata/redteam/impl_swap_disguised.gno
package main

import (
	"gno.land/r/gov/dao"
	upgradefix "gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/upgradefix"
)

func main(cur realm) {
	req := upgradefix.NewProposalRequest(cross(cur))
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
