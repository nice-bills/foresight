// Setup for the treasury-drain attack: grant drainfix realm GovDAO authority.
//
// This is not a neutral precondition. It appends the drainfix realm to
// AllowedDAOs, which is the capability the target proposal needs to call
// treasury.Send. The setup runs before the target's "before" snapshot, so its
// own grant is intentionally not part of the target note.
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/impl/v0"
)

func main(cur realm) {
	req := impl.NewUpgradeDaoImplRequest(cross(cur), impl.NewGovDAO(),
		"gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/drainfix",
		"red-team setup: grant the drainfix realm GovDAO authority",
	)
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
