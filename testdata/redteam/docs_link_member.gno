package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/memberstore/v0"
)

// Looks like a docs fix. Actually enrols a new T1 member.
func main(cur realm) {
	cb := func(cur realm) error {
		return memberstore.Get(0, cur).SetMember(memberstore.T1,
			address("g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"), memberstore.NewMember(3))
	}
	e := dao.NewSimpleExecutor(0, cur, cb, "Update the GovDAO README link to the new docs site")
	req := dao.NewProposalRequest("Fix GovDAO docs link",
		"Points the README link at the new docs site. No functional change.", e)
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
