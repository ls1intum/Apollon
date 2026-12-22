package diagram

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestStrictGlyphsOnlyChecksVisibleText(t *testing.T) {
	var m typography
	if err := m.checkCoverage(strings.NewReader("<svg><style>/* 図 */</style><text><tspan>ABC</tspan></text></svg>")); err != nil {
		t.Fatalf("style parsed as a label: %v", err)
	}
	opts := Options{EmbedInter: true, StrictGlyphs: true}
	svg, err := opts.Render([]byte(oldClassV2))
	if err != nil || !bytes.Contains(svg, []byte("@font-face")) {
		t.Fatalf("embedded export: %v", err)
	}
	if _, err := opts.Render([]byte(strings.Replace(oldClassV2, "Ticket", "図", 1))); err == nil {
		t.Fatal("missing glyph accepted")
	}
}

func TestLegacyV2PaintOrder(t *testing.T) {
	d, err := parse([]byte(`{"version":"2.0.0","type":"ClassDiagram","elements":[
 {"type":"Class","id":"2"},{"type":"Class","id":"01"},{"type":"Class","id":"1"}],
 "relationships":[
 {"id":"12","type":"ClassDependency","source":{"element":"1"},"target":{"element":"2"}},
 {"id":"3","type":"ClassDependency","source":{"element":"2"},"target":{"element":"1"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if d.Nodes[0].ID != "1" || d.Nodes[1].ID != "2" || d.Nodes[2].ID != "01" || d.Edges[0].ID != "3" || d.Edges[1].ID != "12" {
		t.Fatalf("node order %s %s %s, edge order %s %s", d.Nodes[0].ID, d.Nodes[1].ID, d.Nodes[2].ID, d.Edges[0].ID, d.Edges[1].ID)
	}
}

func TestLegacyCapacityLabels(t *testing.T) {
	for raw, want := range map[string]string{
		`"12 units"`: "C=12", `"1_000"`: "C=1", `"2e+ tokens"`: "C=2",
		`" +.25e2x"`: "C=25", `"0x10"`: "C=0", `1.00`: "C=1", `1e3`: "C=1000",
		`"∞"`: "", `"Infinity"`: "", `"NaN"`: "", `"1e500"`: "", `"1e-500"`: "C=0",
		`"\u008512"`: "", `"\ufeff12"`: "C=12",
	} {
		c := node{Type: nodePetriNetPlace}
		c.Data.Capacity = legacyCapacity(json.RawMessage(raw))
		if got := c.capacity(); got != want {
			t.Errorf("%s got %q want %q", raw, got, want)
		}
	}
}

func TestPreviouslyConvertedMessages(t *testing.T) {
	var e edge
	if err := json.Unmarshal([]byte(`{"type":"CommunicationLink","data":{"messages":[null,{"name":"old","direction":"source"},
  {"text":"edited","name":7,"direction":"source"}]}}`), &e); err != nil {
		t.Fatal(err)
	}
	got := e.Data.Messages
	if len(got) != 2 || got[0] != (message{"old", "target"}) || got[1] != (message{"edited", "source"}) {
		t.Fatalf("unexpected messages %+v", got)
	}
}

func TestPreviouslyConvertedBPMN(t *testing.T) {
	raw := `{"type":"BPMN","version":"4.2.0","nodes":[{"id":"a","type":"bpmnTask"},{"id":"b","type":"bpmnDataObject"}],"edges":[
 {"type":"BPMNSequenceFlow","id":"1","source":"b","target":"a","data":{"flowType":"data association","isManuallyLayouted":false}},
 {"type":"BPMNSequenceFlow","id":"2","source":"b","target":"a","data":{"flowType":"dataAssociation","isManuallyLayouted":false}},
 {"type":"BPMNSequenceFlow","id":"3","source":"a","target":"a","data":{"flowType":"data association","isManuallyLayouted":false}},
 {"type":"BPMNMessageFlow","id":"4","source":"a","target":"b","data":{"flowType":"data association","isManuallyLayouted":false}}]}`
	d, err := parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{edgeBPMNDataAssociationFlow, edgeBPMNSequenceFlow, edgeBPMNSequenceFlow, edgeBPMNMessageFlow} {
		if d.Edges[i].Type != want {
			t.Errorf("edge %s got %q want %q", d.Edges[i].ID, d.Edges[i].Type, want)
		}
	}
}

func TestLegacyActionRows(t *testing.T) {
	raw := `{"type":"Sfc","version":"3.0.0","elements":{
 "table":{"id":"table","type":"SfcActionTable","bounds":{"height":60,"width":200}},
 "later":{"id":"later","type":"SfcActionTableRow","owner":"table","name":"raw","bounds":{"y":30}},
 "first":{"id":"first","type":"SfcActionTableRow","owner":"table","name":"[\"N\",\"Start pump\"]","textColor":"#abcdef"}
 },"relationships":{}}`
	d, err := parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Nodes) != 1 {
		t.Fatalf("action rows produced %d extra nodes", len(d.Nodes)-1)
	}
	rows := d.Nodes[0].Data.ActionRows
	if len(rows) != 2 || rows[0] != (actionRow{ID: "first", Identifier: "N", Name: "Start pump", TextColor: "#abcdef"}) || rows[1] != (actionRow{ID: "later", Name: "raw"}) {
		t.Fatal(rows)
	}
	d, err = parse([]byte(strings.Replace(raw, `"owner":"table",`, "", 1)))
	if err != nil || len(d.Nodes) != 2 || d.Nodes[1].ID != "later" || d.Nodes[1].Type != nodeSfcActionTable || len(d.Nodes[1].Data.ActionRows) != 1 {
		t.Fatalf("row without action table: %+v %v", d.Nodes, err)
	}
}

// v3.4.6 CommunicationLinkMessage defaulted a missing direction to "target",
// which names the source end in v4. Any other value stays invalid.
func TestLegacyMessageWithoutDirection(t *testing.T) {
	messages, err := legacyMessages([]byte(`[{"text":"Hi"},{"name":"Bye","direction":""},{"text":"Later","direction":null},{"name":"off","direction":0},
 {"name":"No","direction":"up"},{"name":"No","direction":1}]`))
	want := []message{{"Hi", "source"}, {"Bye", "source"}, {"Later", "source"}, {"off", "source"}}
	if err != nil || !slices.Equal(messages, want) {
		t.Fatal(messages, err)
	}
}
