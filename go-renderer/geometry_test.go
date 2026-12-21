package diagram

import (
	"encoding/json"
	"encoding/xml"
	"strings"
	"testing"
)

func renderModel(t *testing.T, model diagram) string {
	t.Helper()
	raw, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	svg, err := Render(raw)
	if err != nil {
		t.Fatal(err)
	}
	return string(svg)
}

func TestParentPaintOrder(t *testing.T) {
	d, err := parse(fixture(t, "usecase-nested"))
	if err != nil {
		t.Fatal(err)
	}
	d.Nodes = append(d.Nodes[1:], d.Nodes[0])
	svg := renderModel(t, d)
	a, b, c := strings.Index(svg, ">Courses<"), strings.Index(svg, ">Review<"), strings.Index(svg, ">Grade<")
	if a < 0 || a >= b || b >= c {
		t.Fatal("expected system behind its children in sibling order")
	}
}

func TestNestedExports(t *testing.T) {
	for _, tc := range []struct{ model, child string }{
		{"bpmn-transaction-nested", "Check order"},
		{"bpmn-call-activity-nested", "Process order"},
		{"deployment-component-nested", "config.xml"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			raw := fixture(t, tc.model)
			svg, err := Render(raw)
			if err != nil {
				t.Fatal(err)
			}
			// Child (80, 155) is relative to the parent at (80, 40).
			_, child, ok := strings.Cut(string(svg), "translate(160, 195)")
			if !ok || !strings.Contains(child, ">"+tc.child+"<") {
				t.Fatalf("missing child %q at absolute position", tc.child)
			}
			doc, err := RenderPDF(raw)
			if err != nil {
				t.Fatal(err)
			}
			if file := verifyPDF(t, doc); file != "" {
				if !strings.Contains(pdfTool(t, "pdftotext", "-layout", file, "-"), tc.child) {
					t.Errorf("missing PDF label %q", tc.child)
				}
			}
		})
	}
}

func TestLabelBounds(t *testing.T) {
	for _, name := range []string{"caption", "rotated", "role", "flow"} {
		t.Run(name, func(t *testing.T) {
			d := diagram{Type: "PetriNet", Version: "4.2.0", Nodes: []node{{ID: "a", Type: "petriNetPlace", Width: 60, Height: 60}, {ID: "b", Type: "petriNetPlace", Position: point{0, 220}, Width: 60, Height: 60}}, Edges: []edge{{ID: "ab", Source: "a", Target: "b", SourceHandle: "bottom", TargetHandle: "top", Type: "PetriNetArc"}}}
			value := strings.Repeat("W", 80)
			switch name {
			case "caption":
				d.Nodes[0].Data.Name = value
			case "rotated":
				d.Edges[0].Data.Label = value
			case "flow":
				d.Type = "Flowchart"
				d.Edges[0].Type = "FlowChartFlowline"
				d.Edges[0].Data.Label = value
				for i := range d.Nodes {
					d.Nodes[i].Type = "flowchartProcess"
				}
			case "role":
				d.Type = "ClassDiagram"
				d.Edges[0].Type = "ClassBidirectional"
				d.Edges[0].Data.SourceRole = value
				for i := range d.Nodes {
					d.Nodes[i].Type = "class"
				}
			}
			var dim struct {
				Width  float64 `xml:"width,attr"`
				Height float64 `xml:"height,attr"`
			}
			if err := xml.Unmarshal([]byte(renderModel(t, d)), &dim); err != nil {
				t.Fatal(err)
			}
			extent := dim.Width
			if name == "rotated" {
				extent = dim.Height
			}
			if extent < 900 {
				t.Errorf("%s clipped, viewport %+v", name, dim)
			}
		})
	}
}

func TestOutlineAnchors(t *testing.T) {
	for _, c := range []struct {
		name, kind, side string
		ratio            float64
		want             point
	}{
		{"slanted", "flowchartInputOutput", "left", .5, point{110, 140}},
		{"package tab", "package", "top", .5, point{170, 110}},
		{"diamond", "flowchartDecision", "bottom", .15, point{170, 180}},
		{"circle", "activityFinalNode", "right", .2, point{240, 140}},
	} {
		for _, mode := range []string{"manual", "loop", "automatic"} {
			t.Run(c.name+"/"+mode, func(t *testing.T) {
				d := diagram{Type: "Flowchart", Nodes: []node{{ID: "a", Type: c.kind}, {ID: "b", Type: "flowchartProcess"}}, Edges: []edge{{ID: "ab", Source: "a", Target: "b", SourceHandle: c.side, TargetHandle: "right", Type: "FlowChartFlowline"}}}
				e := &d.Edges[0]
				e.Data.SourceAnchor = &anchor{c.side, c.ratio}
				switch mode {
				case "loop":
					e.Target = "a"
					e.TargetHandle = "bottom"
					if c.side == "bottom" {
						e.TargetHandle = "top"
					}
				case "manual":
					e.Data.Points = []point{{100, 140}, {30, 140}, {30, 340}, {-60, 340}}
				}
				sc, err := prepare(d, map[string]box{"a": {100, 100, 140, 80}, "b": {-200, 300, 140, 80}})
				if err != nil {
					t.Fatal(err)
				}
				var got point
				if mode == "automatic" {
					got = sc.jobs[0].a.candidates()[0].p
				} else {
					paths, err := sc.pass(sc.jobs, sc.paths, 0, nil)
					if err != nil {
						t.Fatal(err)
					}
					got = paths[0][0]
				}
				if got != c.want {
					t.Errorf("got %v, want %v", got, c.want)
				}
			})
		}
	}
}
