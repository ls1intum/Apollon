package diagram

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// v3.4.6 BPMNPoolUpdate changed the task owner to the lane. ModelState
// still wrote absolute coordinates, including when the pool was moved.
func TestHistoricalPoolCoordinates(t *testing.T) {
	const raw = `{"type":"BPMN","version":"3.0.0","elements":{
 "pool":{"id":"pool","type":"BPMNPool","bounds":{"x":70,"y":90,"width":600,"height":240}},
 "lane":{"id":"lane","type":"BPMNSwimlane","owner":"pool","bounds":{"x":110,"y":210,"width":560,"height":120}},
 "a":{"id":"a","type":"BPMNTask","owner":"lane","bounds":{"x":160,"y":230,"width":120,"height":60}}
 },"relationships":{}}`
	const saved = `{"type":"BPMN","version":"4.2.0","nodes":[
 {"id":"a","type":"bpmnTask","parentId":"lane","position":{"x":50,"y":20},"width":120,"height":60},
 {"id":"lane","type":"bpmnswimlane","parentId":"pool","position":{"x":40,"y":120}},
 {"id":"pool","type":"bpmnPool","position":{"x":70,"y":90},"width":600,"height":240}]}`
	for _, input := range []string{raw, saved} {
		d, err := parse([]byte(input))
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(d.Nodes, func(n node) bool { return n.ID == "a" })
		if len(d.Nodes) != 2 || i < 0 || d.Nodes[i].ParentID != "pool" || d.Nodes[i].Position != (point{90, 140}) {
			t.Errorf("wrong pool or local position for task in %s", input)
		}
	}
}

func TestHistoricalSubsystemHeader(t *testing.T) {
	const raw = `{"version":"3.0.0","type":"ComponentDiagram","elements":{"a":{"id":"a","type":"Subsystem","name":"Payments",
 "displayStereotype":%t,"bounds":{"width":320,"height":240}}},"relationships":{}}`
	for _, shown := range []bool{false, true} {
		svg, err := Render(fmt.Appendf(nil, raw, shown))
		if err != nil || bytes.Contains(svg, []byte("«subsystem»")) != shown {
			t.Errorf("displayStereotype=%t: wrong header or render error %v", shown, err)
		}
	}
}

// v3 drew a bar only when displayName was nonempty. The default changed in v4.
func TestHistoricalTransitionBar(t *testing.T) {
	const raw = `{"type":"Sfc","version":"3.0.0","elements":{"a":{"id":"a","type":"SfcStep"},"b":{"id":"b","type":"SfcStep"}},
 "relationships":{"e":{"id":"e","type":"SfcTransition","source":{"element":"a"},"target":{"element":"b"},"name":%q}}}`
	const saved = `{"type":"Sfc","version":"4.2.0","nodes":[{"id":"a","type":"sfcStep"},{"id":"b","type":"sfcStep"}],
 "edges":[{"id":"e","type":"SfcTransition","source":"a","target":"b","data":{"label":%q}}]}`
	const cleared = `{"displayName":"","isNegated":false}`
	for _, tc := range []struct {
		model, label string
		want         bool
	}{
		{raw, cleared, false}, {saved, cleared, false}, {raw, `{"displayName":"","showBar":true}`, true},
		{saved, "ready", true}, {saved, `{"displayName":"ready","showBar":false}`, false},
		{strings.Replace(saved, "SfcTransition", "SfcDiagramEdge", 1), cleared, true},
	} {
		d, err := parse(fmt.Appendf(nil, tc.model, tc.label))
		if err != nil {
			t.Errorf("condition %q: %v", tc.label, err)
			continue
		}
		if len(d.Edges) != 1 || d.Edges[0].Type != edgeSfcDiagramEdge || d.Edges[0].condition.ShowBar != tc.want {
			t.Errorf("condition %q should show bar=%t for %s", tc.label, tc.want, tc.model)
		}
	}
}

func TestHistoricalSavedRowsAndLegend(t *testing.T) {
	const raw = `{"type":"Sfc","version":"4.2.0","nodes":[
 {"id":"later","type":"sfcactiontablerow","parentId":"table","position":{"y":30},"data":{"name":"raw"}},
 {"id":"key","type":"colorlegend","data":{"name":"Ready"}},
 {"id":"table","type":"sfcActionTable","data":{"actionRows":[{"id":"edited","name":"Edited"}]}},
 {"id":"edited","type":"sfcactiontablerow","parentId":"table","data":{"name":"Original"}},
 {"id":"first","type":"sfcactiontablerow","parentId":"table","data":{"name":"[\"N\",\"Start pump\"]","textColor":"#abcdef"}}]}`
	d, err := parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Nodes) != 2 || d.Nodes[0].Type != nodeColorDescription || d.Nodes[0].Data.Name != "Ready" {
		t.Fatal("missing legend or extraneous row nodes")
	}
	rows := d.Nodes[1].Data.ActionRows
	if len(rows) != 3 || rows[0].Name != "Edited" || rows[1].Identifier != "N" || rows[1].Name != "Start pump" || rows[1].TextColor != "#abcdef" || rows[2].Name != "raw" {
		t.Fatal(rows)
	}
	for _, bad := range []string{strings.Replace(raw, "sfcActionTable", "sfcStep", 1), strings.Replace(raw, `"id":"later"`, `"id":"first"`, 1)} {
		if _, err := parse([]byte(bad)); err == nil {
			t.Error("accepted invalid table owner or duplicate node ID")
		}
	}
}

func TestHistoricalMetadataAndMessages(t *testing.T) {
	const model = `{"version":"4.2.0","type":"CommunicationDiagram","nodes":[
 {"id":"a","type":"communicationObjectName"},{"id":"b","type":"communicationObjectName"}],
 "edges":[{"id":"e","type":"CommunicationLink","source":"a","target":"b","data":{%s}}]}`
	for _, extra := range []string{`"flowType":1`, `"flowType":{}`, `"messages":"broken"`, `"messages":false`, `"messages":7`} {
		d, err := parse(fmt.Appendf(nil, model, extra))
		if err != nil || len(d.Edges) != 1 || len(d.Edges[0].Data.Messages) != 0 {
			t.Errorf("inert data %s: %v", extra, err)
		}
	}
	for _, wrapped := range []string{equivalentClass, fmt.Sprintf("%q", equivalentClass)} {
		if _, err := parse([]byte(`{"version":2,"model":` + wrapped + `}`)); err != nil {
			t.Error(err)
		}
	}
	bad := strings.Replace(equivalentClass, `"4.2.0"`, "2", 1)
	if _, err := parse([]byte(`{"version":"4.2.0","model":` + bad + `}`)); err == nil {
		t.Error("accepted numeric model version")
	}
}
