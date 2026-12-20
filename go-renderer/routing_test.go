package diagram

import (
	"encoding/json"
	"testing"
)

func TestPinnedLoops(t *testing.T) {
	for _, c := range []struct{ from, to, want string }{
		{"right", "left", "M 520 245 L 550 245 L 550 215 L 330 215 L 330 295 L 360 295"},
		{"bottom", "top", "M 400 320 L 400 350 L 440 350 L 440 190 L 480 190 L 480 220"},
		{"left", "right", "M 360 245 L 330 245 L 330 215 L 550 215 L 550 295 L 520 295"},
		{"top", "bottom", "M 400 220 L 400 190 L 440 190 L 440 350 L 480 350 L 480 320"},
	} {
		t.Run(c.from, func(t *testing.T) {
			d, err := parse(fixture(t, "recursive-pinned"))
			if err != nil {
				t.Fatal(err)
			}
			e := &d.Edges[0]
			e.SourceHandle, e.TargetHandle = c.from, c.to
			e.Data.SourceAnchor = &anchor{c.from, .25}
			e.Data.TargetAnchor = &anchor{c.to, .75}
			raw, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			svg, err := Render(raw)
			if err != nil {
				t.Fatal(err)
			}
			if got := edgePaths(t, svg)[e.ID]; got != c.want {
				t.Errorf("want %s got %s", c.want, got)
			}
		})
	}
}
