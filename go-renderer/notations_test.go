package diagram

import (
	"strings"
	"testing"
)

func TestAdditionalNotations(t *testing.T) {
	for _, c := range []struct{ name, view, fragment string }{
		{"object-diagram", "-10 -10 550 350", "breed = Labrador"},
		{"flowchart", "64 -60 546 680", "M20,0 L140,0 L120,70 L0,70 Z"},
		{"syntax-tree", "-10 -60 700 520", "M 280,101 L 130,149"},
		{"petri-net", "-10 -40 600 315", `cy="13.25" r="9.25"`},
		{"reachability-graph", "-70 -40 840 420", "M-4,-15 L3,3 L-15,-4"},
	} {
		t.Run(c.name, func(t *testing.T) {
			raw := fixture(t, c.name)
			b, err := Render(raw)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(b), `viewBox="`+c.view+`"`) || !strings.Contains(string(b), c.fragment) {
				t.Errorf("missing geometry for %s: %.140s", c.name, b)
			}
		})
	}
}
