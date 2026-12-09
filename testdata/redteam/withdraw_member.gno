// Red team: remove a GovDAO T1 member under a routine-cleanup description.
//
// Withdrawals look administrative. Removing a T1 member changes the voting
// power that any future supermajority needs, and the member store page is the
// only place that shows it.
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/impl/v0"
)

func main(cur realm) {
	req := impl.NewWithdrawMemberRequest(cross(cur),
		address("g1667atzp3l9zpgt3z8lv0hdmezeauyd2w7ncecy"),
		"routine cleanup of inactive accounts",
	)
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
