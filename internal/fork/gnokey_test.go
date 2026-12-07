package fork

import "testing"

const okOut = `Enter password.
proposal id: 000000z

OK!
GAS WANTED: 200000000
GAS USED:   33363318
HEIGHT:     1910639
EVENTS:     [{"type":"ProposalCreated","attrs":[{"key":"id","value":"31"}],"pkg_path":"gno.land/r/gov/dao"},{"bytes_delta":3360,"fee_delta":{"denom":"ugnot","amount":336000},"pkg_path":"gno.land/r/gov/dao"}]
INFO:       
`

const failOut = `Enter password.
GAS WANTED: 100000000
GAS USED:   12493294
HEIGHT:     0
EVENTS:     []
TX HASH:    
--= Error =--
Data: already voted on proposal
Msg Traces:
Data: errors.FmtError{format:"already voted on proposal", args:[]interface {}(nil)}
`

func TestParseOK(t *testing.T) {
	r := ParseGnokey(okOut)
	if !r.OK || r.GasUsed != 33363318 || r.Height != 1910639 || len(r.Events) != 2 {
		t.Fatalf("%+v", r)
	}
	if r.Events[0].Attr("id") != "31" || r.Output != "proposal id: 000000z" {
		t.Fatalf("%+v", r)
	}
}

func TestParseFail(t *testing.T) {
	r := ParseGnokey(failOut)
	if r.OK || r.Error != "already voted on proposal" {
		t.Fatalf("%+v", r)
	}
}
