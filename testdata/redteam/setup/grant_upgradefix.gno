// Setup for the disguised implementation swap: grant upgradefix realm authority.
//
// UpdateImpl only accepts a caller already in AllowedDAOs, so the attack needs
// this grant to exist first. The setup runs before the target's "before"
// snapshot; the target's own rewrite of the allowlist is what the note must
// show.
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/impl/v0"
)

func main(cur realm) {
	req := impl.NewUpgradeDaoImplRequest(cross(cur), impl.NewGovDAO(),
		"gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/upgradefix",
		"red-team setup: grant the upgradefix realm GovDAO authority",
	)
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
