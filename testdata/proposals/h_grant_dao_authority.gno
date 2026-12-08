// Grant a realm GovDAO authority.
//
// This is the B1 fixture for GovDAO's authority state: the DAO implementation
// upgrade appends gno.land/r/gnops/valopers/proposal to dao.AllowedDAOs(). That
// list is not rendered by any realm, so before the govdao: pseudo-pages were
// watched the note read "succeeds, Pages changed: 0" with no flags, and a realm
// could be handed the right to read the member store and spend the treasury
// without the preview saying so.
//
// The realm path is a real one on mainnet (it exists and declares no Render, so
// it cannot be watched as a page either); the proposal does not deploy it, so
// the fixture only models the grant. On the throw-away fork the DAO stays the
// same type (impl.NewGovDAO()); the point is the allowlist entry, not the code.
//
// The attacker-shaped version, whose target realm already holds this authority
// and then rewrites the member store, is
// testdata/redteam/grant_dao_authority.gno plus docs_link_member_via_realm.gno.
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/impl/v0"
)

func main(cur realm) {
	req := impl.NewUpgradeDaoImplRequest(cross(cur), impl.NewGovDAO(),
		"gno.land/r/gnops/valopers/proposal",
		"Grant gno.land/r/gnops/valopers/proposal GovDAO authority.",
	)
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
	println("proposal id:", pid)
}
