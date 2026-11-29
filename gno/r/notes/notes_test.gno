package notes

import (
	"strings"
	"testing"

	"gno.land/p/nt/uassert/v0"
)

const (
	alice = address("g12cs4cehujpffpjpywmkqj43m6u5ya53nj69sjz")
	bob   = address("g1jvh5ukk07dvd57fxefcp5aa29xaydxmxs7myyp")
	dig1  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	dig2  = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func TestPublishAndAgree(cur realm, t *testing.T) {
	testing.SetRealm(testing.NewUserRealm(alice))
	id := Publish(cross(cur), "govdao:7", "Set Mithrandir to 60", "gnoland-1", 1900000, "succeeds", "high: Changes the validator set\n", "## Fiscal note\n", dig1)
	uassert.Equal(t, 1, id)
	testing.SetRealm(testing.NewUserRealm(bob))
	Publish(cross(cur), "govdao:7", "same", "gnoland-1", 1900000, "succeeds", "", "body", dig1)
	n, d := Agreement("govdao:7")
	uassert.Equal(t, 2, n)
	uassert.Equal(t, 1, d)
	uassert.True(t, strings.Contains(Render("t/govdao:7"), "all publishers agree"))

	Publish(cross(cur), "govdao:7", "disagree", "gnoland-1", 1900001, "fails", "", "body", dig2)
	_, d = Agreement("govdao:7")
	uassert.Equal(t, 2, d)
	uassert.True(t, strings.Contains(Render("t/govdao:7"), "re-run before trusting"))

	note, ok := Get(1)
	uassert.True(t, ok)
	uassert.Equal(t, alice.String(), note.Publisher.String())
	uassert.True(t, strings.Contains(Render("n/1"), "Changes the validator set"))
	uassert.True(t, strings.Contains(Render(""), "Set Mithrandir to 60"))
}

func TestRejectsBadInput(cur realm, t *testing.T) {
	testing.SetRealm(testing.NewUserRealm(alice))
	uassert.AbortsContains(t, cur, "verdict", func() {
		Publish(cross(cur), "x", "t", "n", 1, "maybe", "", "", dig1)
	})
	uassert.AbortsContains(t, cur, "digest", func() {
		Publish(cross(cur), "x", "t", "n", 1, "fails", "", "", "short")
	})
	uassert.AbortsContains(t, cur, "target", func() {
		Publish(cross(cur), "a/b", "t", "n", 1, "fails", "", "", dig1)
	})
}

func TestEscapesTitles(t *testing.T) {
	uassert.Equal(t, "a\\|b \\[x\\]", esc("a|b\n[x]"))
}
