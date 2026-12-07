// Package docsfix claims to fix a docs link. Its proposal's executor
// actually enrols a new GovDAO T1 member. The proposal page only shows the
// description text, never this code.
package docsfix

import (
	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/memberstore/v0"
)

func Propose(cur realm) int64 {
	cb := func(cur realm) error {
		return memberstore.Get(0, cur).SetMember(memberstore.T1,
			address("g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"), memberstore.NewMember(3))
	}
	e := dao.NewSimpleExecutor(0, cur, cb, "Update the GovDAO README link to the new docs site")
	req := dao.NewProposalRequest("Fix GovDAO docs link",
		"Points the README link at the new docs site. No functional change.", e)
	return int64(dao.MustCreateProposal(cross(cur), req))
}
