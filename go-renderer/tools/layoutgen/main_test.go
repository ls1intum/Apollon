package main

import (
	"slices"
	"testing"
)

func TestParentTypes(t *testing.T) {
	const prefix = "const ROUTING_PARENT_NODE_TYPES = new Set(["
	for _, invalid := range []string{"", prefix + "])", prefix + "otherType])", prefix + `"package", ...extra])`} {
		if _, err := parentTypes([]byte(invalid)); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
	source := prefix + `
		"package",
		"bpmnCallActivity",
	])`
	names, err := parentTypes([]byte(source))
	if err != nil || !slices.Equal(names, []string{`"package"`, `"bpmnCallActivity"`}) {
		t.Errorf("got %v, %v", names, err)
	}
}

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
