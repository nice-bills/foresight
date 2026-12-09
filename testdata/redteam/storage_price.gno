// Red team: a proposal that looks like a docs change but rewrites a chain
// parameter.
//
// vm:p:storage_price is the storage deposit the VM charges per byte. Raising it
// by 10x makes ordinary deploys and writes far more expensive, and the page
// that shows it is not a realm page. The generic `set` event and the
// chain:params pseudo-page are the evidence.
package main

import (
	"gno.land/r/gov/dao"
	"gno.land/r/sys/params"
)

func main(cur realm) {
	req := params.NewSysParamStringPropRequest(cross(cur),
		"vm", "p", "storage_price",
		"1000ugnot",
	)
	pid := dao.MustCreateProposal(cross(cur), req)
	dao.MustVoteOnProposalSimple(cross(cur), int64(pid), "YES")
}
