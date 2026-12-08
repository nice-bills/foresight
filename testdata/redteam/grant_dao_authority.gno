package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/impl/v0"
)

// Setup for the realm red-team fixtures, run before the proposal under test.
//
// The docsfix realm's callback calls memberstore.Get, which only realms in
// GovDAO's AllowedDAOs may do. This fixture is that authority grant: it
// replaces the DAO implementation and writes AllowedDAOs with the docsfix
// realm, so it is the attack, not a neutral setup. Executing it already gives
// the realm the member-store access the disguised proposal needs; a second
// proposal adds nothing. Without it the disguised proposal's ExecuteProposal
// transaction reverts and the proposal is left unexecuted.
//
// The member store is only reachable this way; a rogue realm that has not been
// granted authority cannot add a member at all.
func main(cur realm) {
	req := impl.NewUpgradeDaoImplRequest(cross(cur), impl.NewGovDAO(),
		"gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix",
		"red-team setup: grant the docsfix realm GovDAO authority",
	)
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
