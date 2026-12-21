package diagram

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const oldClass = `{"id":"c","type":"AbstractClass","name":"Ticket","bounds":{"x":25,"y":50,"width":200,"height":120}}`
const oldAttribute = `{"id":"a","owner":"c","type":"ClassAttribute","name":"- id","bounds":{"y":90}}`
const oldMethod = `{"id":"m","owner":"c","type":"ClassMethod","name":"+ buy()","bounds":{"y":130}}`
const oldClassV2 = `{"type":"ClassDiagram","version":"2.0.0","elements":[` + oldClass + `,` + oldMethod + `,` + oldAttribute + `],"relationships":[]}`
const oldClassV3 = `{"type":"ClassDiagram","version":"3.0.0","elements":{"a":` + oldAttribute + `,"c":` + oldClass + `,"m":` + oldMethod + `},"relationships":{}}`
const equivalentClass = `{"type":"ClassDiagram","version":"4.2.0","nodes":[{"id":"c","type":"class","position":{"x":25,"y":50},"width":200,"height":120,"data":{"name":"Ticket","isAbstract":true,"attributes":[{"id":"a","name":"- id"}],"methods":[{"id":"m","name":"+ buy()"}]}}],"edges":[]}`

func TestLegacyExports(t *testing.T) {
	wrapped := `{"model":` + oldClassV3 + `}`
	for _, raw := range []string{oldClassV2, oldClassV3, wrapped} {
		for _, render := range []func([]byte) ([]byte, error){Render, RenderPDF} {
			reference, err := render([]byte(equivalentClass))
			if err != nil {
				t.Fatal(err)
			}
			for _, input := range []string{raw, fmt.Sprintf(`{"model":%q}`, raw)} {
				result, err := render([]byte(input))
				if err != nil || !bytes.Equal(reference, result) {
					t.Fatalf("export differs for %s: %v", input, err)
				}
			}
		}
	}
}

func TestLegacyOwnership(t *testing.T) {
	raw := strings.Replace(oldClassV2, `"id":"c"`, `"id":"c","owner":"package"`, 1)
	raw = strings.Replace(raw, `"elements":[`, `"elements":[{"id":"package","type":"Package","bounds":{"x":10,"y":25,"width":400,"height":300}},`, 1)
	raw = strings.Replace(raw, oldAttribute, oldAttribute+`,{"id":"earlier","owner":"c","type":"ClassAttribute","bounds":{"y":70},"name":"first","textColor":"#abcdef"}`, 1)
	d, err := parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	n := d.Nodes[1]
	a := n.Data.Attributes
	if n.ParentID != "package" || n.Position != (point{15, 25}) || len(a) != 2 || a[0].ID != "earlier" || a[0].TextColor != "#abcdef" || a[1].ID != "a" {
		t.Fatal(n)
	}
}

func TestLegacyCommunication(t *testing.T) {
	for _, raw := range []string{
		`[{"name":"Call","direction":"source"},{"name":"Answer","direction":"target"},{"text":"Done","direction":"target"}]`,
		`{"m":{"id":"m","name":"Call","direction":"source"},"b":{"name":"Answer","direction":"target"},"a":{"name":"Done","direction":"source"}}`,
	} {
		messages, err := legacyMessages([]byte(raw))
		if err != nil || !slices.Equal(messages, []message{{"Call", "target"}, {"Answer", "source"}, {"Done", "target"}}) {
			t.Fatal(messages, err)
		}
	}
}

func TestLegacyPointsAndFlowType(t *testing.T) {
	r := legacyRelationship{Type: "BPMNFlow", FlowType: "data association", Name: "reference", Source: legacyEndpoint{Element: "a", Direction: "RightTop", Role: "from"}, Target: legacyEndpoint{Element: "b", Direction: "Bottomleft", Multiplicity: "1"}, Path: []point{{10, 20}, {0, 0}}, Bounds: legacyBounds{X: 5, Y: -1}}
	e, err := r.toEdge(false)
	if err != nil || e.Type != edgeBPMNDataAssociationFlow || e.SourceHandle != "top-right" || e.TargetHandle != "bottom-left" || e.Data.SourceRole != "from" || e.Data.TargetMultiplicity != "1" || !slices.Equal(e.Data.Points, []point{{15, 19}, {5, -1}}) {
		t.Fatal(e, err)
	}
	r.Type = "UseCaseAssociation"
	e, err = r.toEdge(true)
	if err != nil || len(e.Data.Points) > 0 {
		t.Fatal(e, err)
	}
}

func TestLegacyCollections(t *testing.T) {
	result, err := legacyValues[string]([]byte(`{"x":"x","12":"12","4":"4","01":"01","0":"0","4294967295":"last"}`), '{', 6)
	if err != nil || !slices.Equal(result, []string{"0", "4", "12", "x", "01", "last"}) {
		t.Fatal(result, err)
	}
	for _, raw := range []string{`{"x":0,"x":1}`, `{"x":0,"y":1,"z":2}`, `{"x":"foo"}`} {
		if _, err := legacyValues[int]([]byte(raw), '{', 2); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestMalformedLegacyModels(t *testing.T) {
	for _, raw := range []string{
		strings.Replace(oldClassV2, "2.0.0", "2.invalid", 1),
		strings.Replace(oldClassV2, "2.0.0", "3.0.0", 1),
		strings.Replace(oldClassV2, "2.0.0", "1.0.0", 1),
		strings.Replace(oldClassV2, "ClassDiagram", "Unknown", 1),
		strings.Replace(oldClassV2, "AbstractClass", "Unknown", 1),
		strings.Replace(oldClassV2, `"id":"m"`, `"id":"a"`, 1),
		strings.Replace(oldClassV2, `"owner":"c"`, `"owner":"missing"`, 1),
		strings.Replace(oldClassV3, `"relationships":{}`, `"relationships":{"a":{"id":"x","type":"ClassAggregation"}}`, 1),
		`{"model":{"model":{"model":` + oldClassV3 + `}}}`,
	} {
		if _, err := Render([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func FuzzLegacyImport(f *testing.F) {
	f.Add(oldClassV2)
	f.Add(oldClassV3)
	f.Fuzz(func(t *testing.T, raw string) {
		if len(raw) < 1<<16 {
			_, _ = parse([]byte(raw))
		}
	})
}

func TestEmbedInter(t *testing.T) {
	raw := []byte(oldClassV2)
	plain, err := Render(raw)
	if err != nil || bytes.Contains(plain, []byte("@font-face")) {
		t.Fatal(err)
	}
	opts := Options{EmbedInter: true}
	embedded, err := opts.Render(raw)
	if err != nil || bytes.Count(embedded, []byte("data:font/ttf;base64,AAEAAA")) != 4 {
		t.Fatalf("missing Inter faces: %v", err)
	}
	pdf, err := opts.RenderPDF(raw)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := RenderPDF(raw)
	if err != nil || !bytes.Equal(pdf, ref) {
		t.Fatalf("SVG font option changed PDF: %v", err)
	}
}
