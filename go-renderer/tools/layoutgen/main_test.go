package main

import "testing"

func TestNumericConstant(t *testing.T) {
	for _, s := range []string{"", " X: 4 * y,", " X: 4,\n X: 5,", " X: 7+3,"} {
		if _, err := number(s, "X"); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	if n, err := number("  X: 30,", "X"); n != 30 || err != nil {
		t.Errorf("got %d %v", n, err)
	}
}
