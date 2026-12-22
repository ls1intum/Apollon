package diagram

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestWireVersion(t *testing.T) {
	raw := fixture(t, "single-class")
	for _, v := range []string{"4.", "4.bad", "4.2", "4.1.0x", "5.0.0"} {
		if _, err := parse(bytes.Replace(raw, []byte("4.0.0"), []byte(v), 1)); err == nil {
			t.Errorf("accepted malformed or unsupported version %q", v)
		}
	}
}

func TestRegistryCoverage(t *testing.T) {
	listed := map[string]bool{}
	for name, spec := range notations {
		for _, kind := range spec.nodes {
			def := nodeDefinitions[kind]
			if def.draw == nil || def.measure == nil {
				t.Errorf("%s has no drawing or sizing rule for %s", name, kind)
			}
			listed[kind] = true
		}
	}
	for kind, def := range nodeDefinitions {
		if !listed[kind] && !def.shared {
			t.Errorf("unreachable node %s", kind)
		}
		if def.draw == nil || def.measure == nil {
			t.Errorf("incomplete definition of %s", kind)
		}
	}
}

func TestSFCConditionWireFormat(t *testing.T) {
	// Shared with the editor and condition popover.
	raw, err := os.ReadFile("testdata/sfc-conditions.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Label string
		Expected    transitionCondition
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			if got := parseCondition(tc.Label, false); got != tc.Expected {
				t.Errorf("parseCondition(%q) = %+v, want %+v", tc.Label, got, tc.Expected)
			}
		})
	}
}

func TestInertEdgeMetadata(t *testing.T) {
	raw := fixture(t, "sfc-condition-edge")
	for _, render := range []func([]byte) ([]byte, error){Render, RenderPDF} {
		want, err := render(raw)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{`"Approve"`, `{"en":"Approve"}`} {
			withName := bytes.Replace(raw, []byte(`"points":[]`), []byte(`"points":[],"name":`+name), 1)
			if bytes.Equal(raw, withName) {
				t.Fatal("fixture is missing edge data")
			}
			got, err := render(withName)
			if err != nil || !bytes.Equal(got, want) {
				t.Errorf("edge.data.name = %s affected rendering: %v", name, err)
			}
		}
	}
}

func TestInvalidEdgeData(t *testing.T) {
	raw := fixture(t, "sfc-condition-edge")
	for _, tc := range []struct{ field, value string }{
		{"sourceAnchor", `{"side":"left","ratio":-0.2}`},
		{"targetAnchor", `{"side":"bad","ratio":0.6}`},
		{"strokeColor", `"url(test)"`},
		{"textColor", `"#fff0"`},
		{"textColor", `false`},
		{"points", `[{"x":0,"y":0}]`},
		{"points", `[{"x":0,"y":0},{"x":1,"y":1}]`},
	} {
		in := bytes.Replace(raw, []byte(`"points":[]`), []byte(`"`+tc.field+`":`+tc.value), 1)
		_, err := parse(in)
		if err == nil || !strings.Contains(err.Error(), "sfcCondEdge") || !strings.Contains(err.Error(), "data."+tc.field) {
			t.Errorf("invalid %s %s: expected an error identifying the edge and field, got %v", tc.field, tc.value, err)
		}
	}
}
