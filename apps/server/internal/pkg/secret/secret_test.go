package secret

import "testing"

func TestRandomHexUnique(t *testing.T) {
	a, _ := RandomHex(16)
	b, _ := RandomHex(16)
	if a == b || len(a) != 32 {
		t.Fatalf("随机串不符合预期: %s %s", a, b)
	}
}

func TestMask(t *testing.T) {
	if got := Mask("gw_1234567890abcdef", 5, 4); got != "gw_12****cdef" {
		t.Fatalf("got %s", got)
	}
	if got := Mask("short", 5, 4); got != "********" {
		t.Fatalf("got %s", got)
	}
}
