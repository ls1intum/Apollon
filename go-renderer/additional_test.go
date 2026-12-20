package diagram

import (
	"bytes"
	"os"
	"regexp"
	"testing"
)

// Exercise the actual editor records. A new diagram family, node or edge in
// TypeScript should require both an implementation and a native fixture.
func TestEditorRegistryCoverage(t *testing.T) {
	diagrams, elements := map[string]bool{}, map[string]bool{}
	for _, name := range fixtures(t) {
		d, err := parse(fixture(t, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		diagrams[d.Type] = true
		for _, n := range d.Nodes {
			elements[n.Type] = true
		}
		for _, e := range d.Edges {
			elements[e.Type] = true
		}
	}
	for file, seen := range map[string]map[string]bool{"types/DiagramType.ts": diagrams, "modelElementTypes.ts": elements} {
		data, err := os.ReadFile("../library/lib/" + file)
		if err != nil {
			t.Fatal(err)
		}
		records := regexp.MustCompile(`:\s*"(\w+)"`).FindAllSubmatch(data, -1)
		if len(records) == 0 {
			t.Fatalf("no records found in %s", file)
		}
		for _, match := range records {
			if !seen[string(match[1])] {
				t.Errorf("%s: no fixture for %s", file, match[1])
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
