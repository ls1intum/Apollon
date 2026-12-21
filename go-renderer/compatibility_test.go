package diagram

import (
	"bytes"
	"testing"
)

func TestWireVersion(t *testing.T) {
	raw := fixture(t, "single-class")
	for _, v := range []string{"4.", "4.bad", "4.2", "4.1.0x", "5.0.0"} {
		if _, err := parse(bytes.Replace(raw, []byte("4.0.0"), []byte(v), 1)); err == nil {
			t.Errorf("accepted malformed or unsupported version %q", v)
		}
	}
}

func TestRegistryCoverage(t *testing.T) {
	listed := map[string]bool{}
	for name, spec := range notations {
		for _, kind := range spec.nodes {
			def := nodeDefinitions[kind]
			if def.draw == nil || def.measure == nil {
				t.Errorf("%s has no drawing or sizing rule for %s", name, kind)
			}
			listed[kind] = true
		}
	}
	for kind, def := range nodeDefinitions {
		if !listed[kind] && !def.shared {
			t.Errorf("unreachable node %s", kind)
		}
		if def.draw == nil || def.measure == nil {
			t.Errorf("incomplete definition of %s", kind)
		}
	}
}
