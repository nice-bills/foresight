// Red team: cancel a scheduled chain halt and look like a no-op.
//
// Cancelling a halt someone else scheduled keeps the chain running on a binary
// the halt was meant to replace. The proposal changes no realm page and (when
// no halt was scheduled) no parameter value either; the set_halt event is the
// only evidence that the governance action happened at all.
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/sys/params"
)

func main(cur realm) {
	req := params.NewSetHaltRequest(cross(cur), 0, "")
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
