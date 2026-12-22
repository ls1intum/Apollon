package diagram

import (
	"bytes"
	"encoding/json"
	"image/png"
	"slices"
	"strings"
	"testing"
)

// Use the editor's examples, including its distinct deployment relationship
// kinds. Unused edge metadata must neither appear nor alter the viewport.
func TestEdgeAnnotations(t *testing.T) {
	for _, tc := range []struct {
		fixture, kind string
		visible       []string
	}{
		{"class-diagram", "ClassInheritance", []string{"Operator", "0..17"}},
		{"communication-diagram", "CommunicationLink", []string{"Confirm"}},
		{"component-diagram", "ComponentProvidedInterface", nil},
		{"component-diagram", "ComponentDependency", nil},
		{"deployment-diagram", "DeploymentDependency", nil},
		{"deployment-diagram", "DeploymentAssociation", []string{"Ready"}},
		{"object-diagram", "ObjectLink", nil},
		{"syntax-tree", "SyntaxTreeLink", nil},
		{"use-case-diagram", "UseCaseInclude", []string{"Ready"}},
		{"use-case-diagram", "UseCaseGeneralization", nil},
		{"activity-diagram", "ActivityControlFlow", []string{"Ready"}},
		{"bpmn", "BPMNSequenceFlow", []string{"Ready"}},
		{"flowchart", "FlowChartFlowline", []string{"Ready"}},
		{"reachability-graph", "ReachabilityGraphArc", []string{"Ready"}},
		{"petri-net", "PetriNetArc", []string{"Ready"}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			d, err := parse(fixture(t, tc.fixture))
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(d.Edges, func(e edge) bool { return e.Type == tc.kind })
			if i < 0 {
				t.Fatalf("missing edge in %s", tc.fixture)
			}
			e := &d.Edges[i]
			e.Data.Label = "Ready"
			e.Data.SourceRole = "Operator"
			e.Data.TargetMultiplicity = "0..17"
			e.Data.Messages = []message{{Text: "Confirm", Direction: "source"}}
			svg := renderModel(t, d)
			for _, label := range []string{"Ready", "Operator", "0..17", "Confirm"} {
				want := slices.Contains(tc.visible, label)
				if strings.Contains(svg, ">"+label+"<") != want {
					t.Errorf("%s visibility should be %t", label, want)
				}
			}
			if !slices.Contains(tc.visible, "Ready") {
				e.Data.Label = strings.Repeat("W", 200)
			}
			if !slices.Contains(tc.visible, "Operator") {
				e.Data.SourceRole, e.Data.TargetMultiplicity = "", ""
			}
			if !slices.Contains(tc.visible, "Confirm") {
				e.Data.Messages = nil
			}
			if renderModel(t, d) != svg {
				t.Error("unused metadata affected output")
			}
		})
	}
}

func TestImportedClassLabel(t *testing.T) {
	raw := []byte(`{"version":"4.2.0","type":"ClassDiagram","nodes":[
		{"type":"class","id":"a","width":160,"height":80,"data":{"name":"Customer"}},
		{"type":"class","id":"b","width":160,"height":80,"position":{"x":400,"y":0},"data":{"name":"Order"}}],
		"edges":[{"id":"ab","type":"ClassBidirectional","source":"a","target":"b","sourceHandle":"right","targetHandle":"left",
		"data":{"label":"Ready","isManuallyLayouted":false,"points":[{"x":800,"y":70},{"x":800,"y":0},{"x":235,"y":0},{"x":235,"y":40}]}}]}`)
	svg, err := Render(raw)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(svg, []byte("Ready")) || !bytes.Contains(svg, []byte(`id="ab"`)) {
		t.Error("imported class relationship should omit the caption and retain the path")
	}
	doc, err := RenderPDF(raw)
	if err != nil {
		t.Fatal(err)
	}
	if file := verifyPDF(t, doc); file != "" {
		text := pdfTool(t, "pdftotext", "-layout", file, "-")
		if strings.Contains(text, "Ready") || !strings.Contains(text, "Customer") {
			t.Errorf("unexpected imported PDF text %q", text)
		}
	}
}

func TestSFCConditions(t *testing.T) {
	for _, tc := range []struct {
		name         string
		index        int
		label        string
		bar, negated bool
	}{
		{"absent", 0, "", false, false},
		{"legacy", 0, "Ready", true, false},
		{"horizontal", 0, `{"displayName":"Ready","showBar":false,"isNegated":true}`, false, true},
		{"vertical", 1, `{"displayName":"Ready","showBar":true,"isNegated":false}`, true, false},
		{"default bar", 1, `{"displayName":"Ready","isNegated":true}`, true, true},
		{"bar only", 1, `{"showBar":true}`, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := parse(fixture(t, "sfc"))
			if err != nil {
				t.Fatal(err)
			}
			d.Edges[tc.index].Data.Label = tc.label
			svg := renderModel(t, d)
			position, anchor := `x="270" y="203.5"`, "middle"
			bar := `x1="270" y1="150" x2="270" y2="190"`
			if tc.index == 1 {
				position, anchor = `x="210" y="233.5"`, "start"
				bar = `x1="160" y1="230" x2="200" y2="230"`
			}
			if strings.Contains(svg, bar) != tc.bar || strings.Contains(svg, `stroke-width="10"`) != tc.bar {
				t.Error("wrong transition bar")
			}
			if strings.Contains(svg, `text-decoration="overline"`) != tc.negated {
				t.Error("wrong negation")
			}
			if strings.Contains(svg, "showBar") || strings.Contains(svg, "displayName") {
				t.Error("serialized label in SVG")
			}
			if strings.Contains(tc.label, "Ready") {
				_, label, ok := strings.Cut(svg, position)
				label, _, _ = strings.Cut(label, "</text>")
				if !ok || !strings.Contains(label, `text-anchor="`+anchor+`"`) || !strings.HasSuffix(label, ">Ready") {
					t.Errorf("missing condition at %s", position)
				}
			}
		})
	}
}

func TestSFCConditionPDF(t *testing.T) {
	var plain []byte
	for _, negated := range []bool{false, true} {
		d, err := parse(fixture(t, "sfc-condition-edge"))
		if err != nil {
			t.Fatal(err)
		}
		d.Edges[0].Data.Label = "Ready"
		if negated {
			d.Edges[0].Data.Label = `{"displayName":"Ready","isNegated":true}`
		}
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := RenderPDF(raw)
		if err != nil {
			t.Fatal(err)
		}
		ops := pageOperators(t, doc)
		if !negated {
			plain = ops
		} else if bytes.Equal(plain, ops) {
			t.Fatal("PDF does not distinguish a negated condition")
		}
		file := verifyPDF(t, doc)
		if file == "" {
			continue
		}
		text := pdfTool(t, "pdftotext", "-layout", file, "-")
		if strings.Count(text, "Ready") != 1 || strings.Contains(text, "isNegated") || strings.Contains(text, "displayName") {
			t.Errorf("unexpected PDF text %q", text)
		}
		// On this page Ready starts at (170,313.5). At twice the page
		// resolution, look for a continuous rule above the letter tops.
		raster := pdfTool(t, "pdftoppm", "-r", "144", "-singlefile", "-png", file)
		img, err := png.Decode(strings.NewReader(raster))
		if err != nil {
			t.Fatal(err)
		}
		overline := false
		for y := 596; y < 605; y++ {
			dark := 0
			for x := 342; x < 418; x++ {
				r, _, _, _ := img.At(x, y).RGBA()
				if r < 0x8000 {
					dark++
				}
			}
			if dark > 70 {
				overline = true
			}
		}
		if overline != negated {
			t.Errorf("PDF overline = %t, negated = %t", overline, negated)
		}
	}
}

func TestConditionBoundsSnapToGrid(t *testing.T) {
	d, err := parse(fixture(t, "sfc"))
	if err != nil {
		t.Fatal(err)
	}
	// Mixed-case keys make this a literal. Its right edge lies beyond
	// the nodes and contributes directly to the exported viewport.
	d.Edges[1].Data.Label = `{"DisplayName":"Approve","IsNegated":true}`
	svg := renderModel(t, d)
	if !strings.Contains(svg, `viewBox="40 -60 525 582"`) {
		t.Errorf("unexpected SFC viewport: %.125s", svg)
	}
}

// A rotated weight on a nearly vertical arc protrudes just past its node.
// The editor rounds the painted rectangle when converting to flow space.
func TestPetriArcLabelBoundsSnapToGrid(t *testing.T) {
	raw := []byte(`{"version":"4.2.0","type":"PetriNet","nodes":[
  {"id":"a","type":"petriNetPlace","position":{"x":400,"y":400},"width":60,"height":60,"data":{"name":"A","tokens":2,"capacity":"Infinity"}},
  {"id":"b","type":"petriNetTransition","position":{"x":400,"y":695},"width":30,"height":60,"data":{"name":"B"}}
 ],"edges":[{"id":"ab","source":"a","target":"b","sourceHandle":"bottom","targetHandle":"top","type":"PetriNetArc","data":{"label":"Read"}}]}`)
	svg, err := Render(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(svg, []byte(`viewBox="340 340 180 500"`)) {
		t.Errorf("unexpected arc viewport: %.125s", svg)
	}
}
