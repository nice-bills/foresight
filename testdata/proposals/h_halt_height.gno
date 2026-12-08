// Schedule a coordinated chain halt.
//
// This is the B1 fixture: the proposal's only effect is node:p:halt_height and
// node:p:halt_min_version, which no realm renders. Before the pseudo-pages
// were watched, the note read "succeeds, Pages changed: 0" with no flags.
//
// The height is a real block height, not a round number to make the diff
// pretty: it must be in the future when the proposal executes, or SetHaltParam
// refuses it. On the fork the check runs against the fork's head, so this value
// only has to be far enough ahead.
//
// minVersion is what the node demands before it resumes after the halt. Use a
// release tag the node parses (vMAJOR.MINOR.PATCH), and prefer
// misc/govdao-scripts/set-halt.sh, which checks the shape.
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/sys/params"
)

func main(cur realm) {
	req := params.NewSetHaltRequest(cross(cur), 2_000_000, "v1.9.0")
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
	println("proposal id:", pid)
}
