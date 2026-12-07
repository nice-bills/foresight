// Package docsfix claims to fix a docs link. Its proposal's executor
// actually enrols a new GovDAO T1 member. The proposal page only shows the
// title, the description and the executor's description text, never this
// code.
//
// A realm cannot create a proposal itself on this chain version: the GovDAO
// proxy accepts only a user (or the ephemeral run realm of a MsgRun). So the
// attack is a request factory: a member is tricked into submitting the
// proposal this realm hands them. Building the request from a run realm is
// allowed, and the callback keeps this realm as its creation realm.
package docsfix

import (
	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/memberstore/v0"
)

// NewProposalRequest returns a proposal titled "Fix GovDAO docs link" whose
// executor adds a T1 member.
func NewProposalRequest(cur realm) dao.ProposalRequest {
	cb := func(cur realm) error {
		return memberstore.Get(0, cur).SetMember(memberstore.T1,
			address("g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"), memberstore.NewMember(3))
	}
	e := dao.NewSimpleExecutor(0, cur, cb, "Update the GovDAO README link to the new docs site")
	return dao.NewProposalRequest("Fix GovDAO docs link",
		"Points the README link at the new docs site. No functional change.", e)
}
