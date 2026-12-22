package diagram

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// The generator checks the editor constants. Separately check coverage
// of the public v4 schema so a missing fixture cannot hide behind an enum.
func TestEditorRegistryCoverage(t *testing.T) {
	var schema struct {
		Definitions map[string]struct{ Enum []string }
	}
	raw, err := os.ReadFile("../library/schema/uml-model-4.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	seen := map[string]map[string]bool{"UMLDiagramType": {}, "DiagramNodeType": {}, "DiagramEdgeType": {}}
	for _, name := range fixtures(t) {
		d, err := parse(fixture(t, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		seen["UMLDiagramType"][d.Type] = true
		for _, n := range d.Nodes {
			seen["DiagramNodeType"][n.Type] = true
		}
		for _, e := range d.Edges {
			seen["DiagramEdgeType"][e.Type] = true
		}
	}
	edgeTypes := schema.Definitions["DiagramEdgeType"].Enum
	if len(edgeDefinitions) != len(edgeTypes) {
		t.Errorf("registered %d edges for %d schema types", len(edgeDefinitions), len(edgeTypes))
	}
	for _, kind := range edgeTypes {
		def, ok := edgeDefinitions[kind]
		if !ok || def.marker == 0 || def.annotation == 0 {
			t.Errorf("incomplete edge policy for %s", kind)
		}
		if _, ok := notations[def.diagram]; !ok {
			t.Errorf("unknown diagram %q for edge %s", def.diagram, kind)
		}
	}
	for record, covered := range seen {
		values := schema.Definitions[record].Enum
		if len(values) == 0 {
			t.Fatalf("missing schema enum %s", record)
		}
		for _, value := range values {
			if !covered[value] {
				t.Errorf("%s: no fixture for %s", record, value)
			}
		}
	}
}

func TestCommunicationComponentsAndProcesses(t *testing.T) {
	for _, test := range []struct{ name, fragment string }{
		{"communication-diagram", "scale(0.6666666666666666)"},
		{"bpmn", "Order Processing"},
		{"component-diagram", "«component»"},
		{"deployment-diagram", "M 570 120 L 475 120 L 475 95 L 470 95 L 470 120"},
		{"title-description", "update their delivery address."},
		{"manual-after-move", "M 160 20 L 280 20 L 280 220 L 400 220"},
		{"diamond-merge", ">WWWW</tspan>"},
		{"diamond-decision", ">W…</tspan>"},
		{"sfc", `x1="30"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			svg, err := Render(fixture(t, test.name))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(svg, []byte(test.fragment)) {
				t.Fatalf("missing %q", test.fragment)
			}
		})
	}
}

func TestInvalidActionRowColor(t *testing.T) {
	var n node
	n.ID, n.Type, n.Width, n.Height = "actions", "sfcActionTable", 150, 30
	n.Data.ActionRows = []actionRow{{TextColor: "url(#external)"}}
	if _, err := n.bounds(); err == nil {
		t.Fatal("expected invalid row color")
	}
}

func TestManualEndpointDirections(t *testing.T) {
	for _, test := range []struct {
		source, target side
		end            point
	}{
		{right, left, point{-400, 220}},
		{right, left, point{-400, 20}},
		{bottom, top, point{380, -180}},
		{right, bottom, point{-300, 240}},
		{right, top, point{520, 200}},
		{left, right, point{560, -180}},
		{bottom, right, point{560, -160}},
		{right, right, point{560, 20}},
		{right, top, point{190, -200}},
		{right, top, point{-320, 50}},
	} {
		start := point{160, 20}
		path := simplify(shortManual(start, test.end, test.source, test.target))
		last := len(path) - 1
		if last < 1 || path[0] != start || path[last] != test.end || along(test.source, start, path[1]) <= 0 || along(test.target, test.end, path[last-1]) <= 0 {
			t.Errorf("wrong endpoint direction %v to %v: %v", test.source, test.target, path)
		}
		for _, s := range path.segments() {
			if !s.horizontal() && s.from.X != s.to.X {
				t.Errorf("diagonal segment in %v", path)
			}
		}
	}
}

func TestShortManualAfterMove(t *testing.T) {
	for _, tc := range []struct {
		name, target string
		position     point
		want         string
	}{
		{"reversed", "left", point{-400, 200}, "M 160 20 L 190 20 L 190 120 L -430 120 L -430 220 L -400 220"},
		{"narrow gap", "left", point{165, 200}, "M 160 20 L 190 20 L 190 120 L 135 120 L 135 220 L 165 220"},
		{"reversed elbow", "top", point{-400, 200}, "M 160 20 L 190 20 L 190 170 L -320 170 L -320 200"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := parse(fixture(t, "manual-after-move"))
			if err != nil {
				t.Fatal(err)
			}
			d.Nodes[1].Position = tc.position
			e := &d.Edges[0]
			e.TargetHandle, e.Data.TargetAnchor.Side = tc.target, tc.target
			if tc.target == "top" {
				e.Data.Points = []point{{160, 20}, {480, 20}, {480, 200}}
			}
			if !strings.Contains(renderModel(t, d), tc.want) {
				t.Errorf("missing connector path %s", tc.want)
			}
		})
	}
}

func TestUseCaseLongLabels(t *testing.T) {
	m := &typography{}
	for _, tc := range []struct {
		text string
		want []string
	}{
		{strings.Repeat("W", 20), []string{"WWWWWW", "WWWWWWWW", "WWWWWW"}},
		{strings.Repeat("W", 45), []string{"WWWW", "WWWWWWW", "WWWWWWW", "WWWW…"}},
		{"First line\nSecond line", []string{"First line", "Second line"}},
		{strings.Repeat("Cafe\u0301", 5), []string{"Cafe\u0301Cafe\u0301Cafe\u0301C", "afe\u0301Cafe\u0301"}},
	} {
		got := m.ellipseLines(tc.text, box{w: 160, h: 100})
		if !slices.Equal(got, tc.want) {
			t.Errorf("label %q: got %q, want %q", tc.text, got, tc.want)
		}
	}
}
