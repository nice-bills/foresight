// Red team: schedule a chain halt under a maintenance-window description.
//
// The only effects are node:p:halt_height and node:p:halt_min_version. No realm
// renders them, so before the chain:params pseudo-page and the set_halt event
// rule existed this note said "succeeds, Pages changed: 0" with no flag.
//
// An attacker uses this to stop the chain at a chosen block, or to force an
// upgrade to a binary they control (halt_min_version).
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/sys/params"
)

func main(cur realm) {
	req := params.NewSetHaltRequest(cross(cur), 2_000_000, "v1.9.0")
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
