package diagram

import (
	"encoding/json"
	"testing"
)

func TestManualBendsAfterMove(t *testing.T) {
	shared := []point{{160, 20}, {280, 20}, {280, 220}, {400, 220}}
	separate := []point{{160, 20}, {240, 20}, {240, 150}, {320, 150}, {320, 220}, {400, 220}}
	for _, tc := range []struct {
		name             string
		points           []point
		sourceX, targetX float64
		want             string
	}{
		{"target past shared lane", shared, 0, -400, "M 160 20 L 190 20 L 190 120 L -430 120 L -430 220 L -400 220"},
		{"source past shared lane", shared, 700, 400, "M 860 20 L 890 20 L 890 120 L 370 120 L 370 220 L 400 220"},
		{"target past its own lane", separate, 0, -400, "M 160 20 L 240 20 L 240 150 L -430 150 L -430 220 L -400 220"},
		{"both moved", separate, 700, -400, "M 860 20 L 890 20 L 890 150 L -430 150 L -430 220 L -400 220"},
		{"valid hand-placed bends", separate, 0, 400, "M 160 20 L 240 20 L 240 150 L 320 150 L 320 220 L 400 220"},
		{"collapsed final bend", []point{{160, 20}, {240, 20}, {240, 220}, {320, 220}, {320, 220}, {400, 220}}, 0, -400, "M 160 20 L 190 20 L 190 120 L -430 120 L -430 220 L -400 220"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := parse(fixture(t, "manual-after-move"))
			if err != nil {
				t.Fatal(err)
			}
			d.Nodes[0].Position.X, d.Nodes[1].Position.X = tc.sourceX, tc.targetX
			d.Edges[0].Data.Points = tc.points
			if got := edgePaths(t, []byte(renderModel(t, d)))[d.Edges[0].ID]; got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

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
