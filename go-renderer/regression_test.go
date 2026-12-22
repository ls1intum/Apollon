package diagram

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestRectangularLabels(t *testing.T) {
	m := &typography{}
	for _, test := range []struct {
		label string
		width float64
		rows  int
		want  []string
	}{
		{"Review payment", 74, 1, []string{"Review…"}},
		{"Approve\r\nrequest", 144, 1, []string{"Approve…"}},
		{"Approve\nrequest", 144, 2, []string{"Approve", "request"}},
		{strings.Repeat("W", 20), 144, 2, []string{"WWWWWWWW", "WWWWWWWW…"}},
		{strings.Repeat("W", 20), 144, 3, []string{"WWWWWWWW", "WWWWWWWW", "WWWW"}},
		{"Order processing for international clients", 144, 2, []string{"Order processing ", "for international…"}},
	} {
		if got := m.linesFor(test.label, test.width, test.rows); !slices.Equal(got, test.want) {
			t.Errorf("%q at width %g, %d lines: got %q, want %q", test.label, test.width, test.rows, got, test.want)
		}
	}
	left, right := m.centeredBounds("Approve\nrequest", "bold")
	if right-left != 130.453125 {
		t.Errorf("SVG newline width = %g", right-left)
	}
	// Measured with hb-shape on the bundled Inter Bold.
	if got := m.width("EIST: Course", "bold"); got != 100.3671875 {
		t.Errorf("contextual colon width = %g", got)
	}
	if got := m.descent("Signal End", 14, 3); got != 3.021484375 {
		t.Errorf("caption descent = %g", got)
	}
}

func TestMigratedComponentRoute(t *testing.T) {
	// The importer stores a full old route, including a diagonal middle
	// segment, even when isManuallyLayouted is false.
	raw := []byte(`{"version":"4.2.0","type":"ComponentDiagram","nodes":[
		{"id":"ball","type":"componentInterface","position":{"x":35,"y":135},"width":30,"height":30,"data":{"name":"API"}},
		{"id":"owner","type":"component","position":{"x":0,"y":0},"width":180,"height":80,"data":{"name":"Owner"}},
		{"id":"child","type":"component","parentId":"owner","position":{"x":10,"y":10},"width":80,"height":40,"data":{"name":"Child"}}
	],"edges":[{"id":"provided","source":"ball","target":"owner","type":"ComponentProvidedInterface","sourceHandle":"top","targetHandle":"bottom","data":{
		"isManuallyLayouted":false,"points":[{"x":50,"y":140},{"x":50,"y":100},{"x":90,"y":120},{"x":90,"y":80}]
	}}]}`)
	svg, err := Render(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(svg, []byte(`id="provided" d="M 50 134 L 50 101 L 90 101 L 90 81"`)) {
		t.Error("wrong migrated handle projection")
	}
	for _, bad := range [][]byte{
		bytes.Replace(raw, []byte(`"isManuallyLayouted":false,`), nil, 1),
		bytes.Replace(raw, []byte("4.2.0"), []byte("3.0.0"), 1),
		bytes.Replace(raw, []byte(`"parentId":"owner"`), []byte(`"parentId":"ball"`), 1),
	} {
		if _, err := Render(bad); err == nil {
			t.Error("accepted invalid connector, version or parent")
		}
	}
}

func TestTouchingSFC(t *testing.T) {
	raw := []byte(`{"version":"4.2.0","type":"Sfc","nodes":[
		{"id":"a","type":"sfcStep","position":{"x":0,"y":0},"width":160,"height":80,"data":{"name":"Execute"}},
		{"id":"b","type":"sfcTransitionBranch","position":{"x":65,"y":80},"width":30,"height":30,"data":{"name":"Hidden","showHint":false}}
	],"edges":[{"id":"touch","source":"a","target":"b","type":"SfcDiagramEdge","sourceHandle":"bottom","targetHandle":"top","data":{"points":[]}}]}`)
	svg, err := Render(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(svg, []byte(`id="touch" d="M 80 80"`)) || bytes.Contains(svg, []byte("Hidden")) {
		t.Errorf("unexpected SFC export: %s", svg)
	}
	if _, err := RenderPDF(raw); err != nil {
		t.Fatal(err)
	}
}

func TestMigratedPoolMetadata(t *testing.T) {
	raw := []byte(`{"version":"4.2.0","type":"BPMN","nodes":[
		{"id":"pool","type":"bpmnPool","width":340,"height":100,"data":{"name":"Orders"}},
		{"id":"lane","type":"bpmnswimlane","parentId":"pool","position":{"x":40,"y":0},"width":300,"height":100,"data":{"name":"Sales"}},
		{"id":"task","type":"bpmnTask","position":{"x":500,"y":20},"width":120,"height":60}
	],"edges":[]}`)
	for _, input := range [][]byte{
		raw,
		bytes.Replace(raw, []byte(`"parentId":"pool",`), nil, 1),
		bytes.Replace(raw, []byte(`"edges":[]`), []byte(`"edges":[{"type":"BPMNSequenceFlow","id":"e","source":"task","target":"lane","sourceHandle":"left","data":{}}]`), 1),
	} {
		if svg, err := Render(input); err != nil || !bytes.Contains(svg, []byte(">Orders<")) || !bytes.Contains(svg, []byte(">Sales<")) {
			t.Errorf("missing pool or lane: %v", err)
		}
	}
	if _, err := Render(bytes.Replace(raw, []byte("bpmnPool"), []byte("bpmnGateway"), 1)); err == nil {
		t.Error("accepted a lane inside a gateway")
	}
}
