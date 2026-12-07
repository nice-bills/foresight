package main

import (
	"gno.land/r/gov/dao"
	params "gno.land/r/sys/params"
)

func main(cur realm) {
	req := params.ProposeSetRunSubmitters(cross(cur), []string{
		"g1aeddlftlfk27ret5rf750d7w5dume3kcsm8r8m",
		"g1ecsuj0q572jr0dhu29q9njtnmw03hyu7tyyvv6",
		"g1gzhj234kpajz963z5vf42j4ylddscnkez2wvly",
		"g1m0rgan0rla00ygmdmp55f5m0unvsvknluyg2a4",
		"g1manfred47kzduec920z88wfr64ylksmdcedlf5",
		"g1mpkp5lm8lwpm0pym4388836d009zfe4maxlqsq",
	})
	println("proposal id:", dao.MustCreateProposal(cross(cur), req))
}
