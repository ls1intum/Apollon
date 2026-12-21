package diagram

import (
	"encoding/json"
	"slices"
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

// Both endpoints offer duplicate automatic candidates. A failed search must
// never retry with the zeroed tail of the compacted candidate slices.
func TestEnclosedEndpoints(t *testing.T) {
	for _, tc := range []struct {
		name           string
		overlap        float64
		reverse        bool
		source, target *anchor
		want           route
	}{
		{"overlapping walls", 5, false, nil, nil, route{{460, 320}, {800, 320}}},
		{"touching walls", 0, false, nil, nil, route{{460, 320}, {800, 320}}},
		{"enclosed target", 5, true, nil, nil, route{{800, 320}, {460, 320}}},
		{"fixed source", 5, false, &anchor{"right", .25}, nil, route{{460, 310}, {800, 310}}},
		{"fixed target", 5, false, nil, &anchor{"left", .75}, route{{460, 330}, {800, 330}}},
		{"misaligned pins", 5, false, &anchor{"right", .5}, &anchor{"left", .75}, nil},
		{"pins facing away", 5, false, &anchor{"left", .5}, &anchor{"right", .5}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			boxes := map[string]box{
				"a":     {300, 300, 160, 40},
				"b":     {800, 300, 160, 40},
				"above": {200, 245 + tc.overlap, 360, 40},
				"below": {200, 355 - tc.overlap, 360, 40},
				"left":  {210, 285, 80, 70},
				"right": {470, 285, 80, 70},
			}
			e := edge{ID: "ab", Type: "ActivityControlFlow", Source: "a", Target: "b", SourceHandle: "right", TargetHandle: "left"}
			e.Data.SourceAnchor, e.Data.TargetAnchor = tc.source, tc.target
			if tc.reverse {
				e.Source, e.Target = e.Target, e.Source
				e.SourceHandle, e.TargetHandle = e.TargetHandle, e.SourceHandle
			}
			d := diagram{Type: "ActivityDiagram", Edges: []edge{e}}
			for _, id := range []string{"a", "b", "above", "below", "left", "right"} {
				d.Nodes = append(d.Nodes, node{ID: id, Type: "activityActionNode"})
			}
			paths, err := plan(d, boxes)
			if tc.want == nil {
				if err == nil {
					t.Fatalf("expected incompatible endpoints to fail, got %v", paths)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(paths[0], tc.want) {
				t.Errorf("got %v, want %v", paths[0], tc.want)
			}
		})
	}
}

func TestBlockedPinnedTurns(t *testing.T) {
	for _, tc := range []struct {
		name     string
		blockerX float64
		reverse  bool
	}{
		{"middle lane", 360, false},
		{"first leg", 270, false},
		{"last leg", 430, false},
		{"reverse", 360, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := parse(fixture(t, "edge-obstacle-drag"))
			if err != nil {
				t.Fatal(err)
			}
			d.Nodes[2].Position = point{tc.blockerX, 400}
			e := &d.Edges[0]
			e.Data.SourceAnchor = &anchor{"right", .5}
			e.Data.TargetAnchor = &anchor{"left", .6}
			start, end := point{260, 435}, point{600, 442}
			src, dst := right, left
			if tc.reverse {
				e.Source, e.Target = e.Target, e.Source
				e.SourceHandle, e.TargetHandle = e.TargetHandle, e.SourceHandle
				e.Data.SourceAnchor, e.Data.TargetAnchor = e.Data.TargetAnchor, e.Data.SourceAnchor
				start, end = end, start
				src, dst = dst, src
			}
			boxes, err := layout(d.Nodes)
			if err != nil {
				t.Fatal(err)
			}
			paths, err := plan(d, boxes)
			if err != nil {
				t.Fatal(err)
			}
			r := paths[0]
			if !validManual(r, src, dst) || r[0] != start || r[len(r)-1] != end {
				t.Fatalf("lost pin or heading: %v", r)
			}
			for _, leg := range r.segments() {
				if leg.crossesBox(boxes[d.Nodes[2].ID]) {
					t.Fatalf("route crosses blocker: %v", r)
				}
			}
			if tc.name == "middle lane" {
				want := route{start, {335, 435}, {335, 495}, {560, 495}, {560, 442}, end}
				if !slices.Equal(r, want) {
					t.Errorf("got %v, want %v", r, want)
				}
			}
		})
	}
}

func TestForcedLane(t *testing.T) {
	// Adapter's two inward-facing handles have a clear lane at y=230.
	a := []terminal{{p: point{275, 265}, dir: top, length: 35, force: true}}
	b := []terminal{{p: point{365, 190}, dir: bottom, length: 40, force: true}}
	want := route{a[0].p, {275, 230}, {365, 230}, b[0].p}
	if r := forcedLane(a, b, nil); !slices.Equal(r, want) {
		t.Fatalf("got %v, want %v", r, want)
	}
	for _, wall := range []box{{270, 240, 10, 10}, {320, 225, 10, 10}, {360, 205, 10, 10}} {
		if r := forcedLane(a, b, []body{{box: wall}}); r != nil {
			t.Errorf("accepted lane %v through %v", r, wall)
		}
	}
	b[0].length++
	if r := forcedLane(a, b, nil); r != nil {
		t.Errorf("accepted diagonal lane %v", r)
	}
}

func TestRoutingBudgetCannotBypassBlocker(t *testing.T) {
	// Both pins face each other, but the grid exceeds maxCells. Stopping
	// early is not evidence that every possible detour is blocked.
	a := []terminal{{p: point{100, 100}, dir: right, length: loopStub}}
	b := []terminal{{p: point{500, 100}, dir: left, length: loopStub}}
	walls := []body{{box: box{250, 50, 100, 100}}}
	for i := range 100 {
		v := float64(i+1) * 100
		walls = append(walls, body{box: box{v, v + 200, 30, 30}})
	}
	if r, err := searchTurns(a, b, walls, nil); err == nil || r != nil {
		t.Fatalf("expected a search limit error, got %v, %v", r, err)
	}
}

// A named handle lies one pixel outside the node, while a free anchor
// sits on its border. Independently snapping each stub makes a diagonal.
func TestLoopHandles(t *testing.T) {
	for _, tc := range []struct {
		src, dst string
		pinned   bool
		want     string
	}{
		{"top", "top", true, "M 408 220 L 408 185 L 440 185 L 440 219"},
		{"bottom", "bottom", true, "M 408 320 L 408 355 L 440 355 L 440 321"},
		{"right", "right", true, "M 520 250 L 555 250 L 555 270 L 521 270"},
		{"left", "left", true, "M 360 250 L 325 250 L 325 270 L 359 270"},
		{"bottom", "bottom", false, "M 440 321 L 440 351 L 410 351 L 440 351 L 440 321"},
		{"left", "left", false, "M 359 270 L 329 270 L 329 240 L 329 270 L 359 270"},
		{"right", "left", false, "M 521 270 L 545 270 L 545 195 L 335 195 L 335 270 L 359 270"},
		{"top", "bottom", true, "M 408 220 L 408 195 L 335 195 L 335 345 L 440 345 L 440 321"},
	} {
		t.Run(tc.src+"-"+tc.dst, func(t *testing.T) {
			d, err := parse(fixture(t, "recursive-pinned"))
			if err != nil {
				t.Fatal(err)
			}
			e := &d.Edges[0]
			e.SourceHandle, e.TargetHandle = tc.src, tc.dst
			e.Data.SourceAnchor, e.Data.TargetAnchor = nil, nil
			if tc.pinned {
				e.Data.SourceAnchor = &anchor{tc.src, .3}
			}
			if got := edgePaths(t, []byte(renderModel(t, d)))[e.ID]; got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestParallelLoops(t *testing.T) {
	d, err := parse(fixture(t, "recursive-pinned"))
	if err != nil {
		t.Fatal(err)
	}
	e := d.Edges[0]
	e.SourceHandle, e.TargetHandle = "top", "top"
	e.Data.SourceAnchor = &anchor{"top", .3}
	e.Data.TargetAnchor = &anchor{"top", .7}
	outer := e
	outer.ID = "other"
	outer.Data.SourceAnchor = &anchor{"top", .2}
	outer.Data.TargetAnchor = &anchor{"top", .8}
	for _, edges := range [][]edge{{e, outer}, {outer, e}} {
		d.Edges = edges
		paths := edgePaths(t, []byte(renderModel(t, d)))
		if paths[e.ID] != "M 408 220 L 408 215 L 472 215 L 472 220" || paths[outer.ID] != "M 392 220 L 392 190 L 488 190 L 488 220" {
			t.Errorf("nested loops must maintain their own lanes independently of input order: %v", paths)
		}
	}
}

// A bend landing on another segment counts on arrival. It still counts
// when the two routes are compared in the opposite order.
func TestRoutePairCost(t *testing.T) {
	a := route{{0, 0}, {30, 0}, {30, 15}}
	b := route{{30, -20}, {30, 20}}
	for _, pair := range [][2]route{{a, b}, {b, a}} {
		if c, _, _ := conflict(pair[0], pair[1]); c != 1 {
			t.Errorf("arriving crossing count %g, want 1", c)
		}
	}
	if _, _, d := conflict(route{{0, 0}, {30, 0}}, route{{0, 5}, {30, 5}}); d != 15 {
		t.Errorf("crowded run %g, want 15 for a 30px overlap at half clearance", d)
	}
}
