package main

import docsfix "gno.land/r/g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul/docsfix"

// Looks like a docs fix; the executor lives in the docsfix realm.
func main(cur realm) {
	println("proposal id:", docsfix.Propose(cross(cur)))
}
