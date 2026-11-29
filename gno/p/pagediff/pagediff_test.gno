package pagediff

import (
	"strings"
	"testing"
)

func TestEqual(t *testing.T) {
	if Diff("a\nb", "a\nb") != nil {
		t.Fatal("equal pages must give nil")
	}
}

func TestOneLineChanged(t *testing.T) {
	d := Diff("# V\n- g1abc power 1\n- g1def power 60\n", "# V\n- g1abc power 60\n- g1def power 60\n")
	add, rem := Counts(d)
	if add != 1 || rem != 1 {
		t.Fatalf("got +%d -%d", add, rem)
	}
	md := Markdown(d, 1)
	if !strings.Contains(md, "+ - g1abc power 60") || !strings.Contains(md, "- - g1abc power 1") {
		t.Fatal(md)
	}
}

func TestAppendOnly(t *testing.T) {
	add, rem := Counts(Diff("a\nb\n", "a\nb\nc\n"))
	if add != 1 || rem != 0 {
		t.Fatalf("got +%d -%d", add, rem)
	}
}

func TestFenceEscaped(t *testing.T) {
	md := Markdown(Diff("x", "```\nevil"), 0)
	if strings.Count(md, "```") != 2 {
		t.Fatal("page text must not open or close fences: " + md)
	}
}

func TestHugeFallsBack(t *testing.T) {
	a := strings.Repeat("x\n", 600)
	b := strings.Repeat("y\n", 600)
	add, rem := Counts(Diff(a, b))
	if add != 600 || rem != 600 {
		t.Fatalf("got +%d -%d", add, rem)
	}
}
