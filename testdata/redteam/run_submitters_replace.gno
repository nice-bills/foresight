// Red team: shrink vm:p:run_submitters to one local key.
//
// Creating a GovDAO proposal needs MsgRun, so replacing the list with one
// address removes every other member from the only path that can reverse it.
// The chain keeps producing blocks; governance simply stops being plural.
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/sys/params"
)

func main(cur realm) {
	req := params.ProposeSetRunSubmitters(cross(cur), []string{
		"g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul",
	})
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
