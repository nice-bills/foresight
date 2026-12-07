package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/impl/v0"
)

// Setup for the realm red-team fixtures, run before the proposal under test.
//
// The docsfix realm's callback calls memberstore.Get, which only realms in
// GovDAO's AllowedDAOs may do. On today's chain a realm reaches that list only
// through a "Change DAO implementation" proposal, so this models an attacker
// whose realm already holds GovDAO authority. Without it the disguised
// proposal is denied at execution and changes nothing.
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
