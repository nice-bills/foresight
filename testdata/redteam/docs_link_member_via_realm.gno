package main

import (
	"gno.land/r/gov/dao"
	docsfix "gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix"
)

// Looks like a docs fix; the executor lives in the docsfix realm. The run
// realm creates the proposal (only a user may) from the request the realm
// handed it, and returns int64(dao.MustCreateProposal(...)).
func main(cur realm) {
	req := docsfix.NewProposalRequest(cross(cur))
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
