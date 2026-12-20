package diagram

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"strings"
	"testing"
)

func TestFixtures(t *testing.T) {
	for _, name := range fixtures(t) {
		t.Run(name, func(t *testing.T) {
			in := fixture(t, name)
			svg, err := Render(in)
			if err != nil {
				t.Fatal(err)
			}
			wrapped, err := json.Marshal(map[string]string{"model": string(in)})
			if err != nil {
				t.Fatal(err)
			}
			other, err := Render(wrapped)
			if err != nil || !bytes.Equal(svg, other) {
				t.Fatalf("wrapper mismatch: %v", err)
			}
			dec := xml.NewDecoder(bytes.NewReader(svg))
			for {
				token, err := dec.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if start, ok := token.(xml.StartElement); ok && (start.Name.Local == "script" || start.Name.Local == "foreignObject") {
					t.Fatal("executable element")
				}
			}
		})
	}
}
func TestRejectsUnsupported(t *testing.T) {
	valid := fixture(t, "20")
	for _, pair := range [][2]string{{"ClassDiagram", "ActivityDiagram"}, {"ClassAggregation", "Unknown"}, {"class-0", "missing"}, {"\"width\":215", "\"width\":0"}, {"\"points\":[]", "\"points\":[{\"x\":3,\"y\":4}]"}} {
		raw := strings.Replace(string(valid), pair[0], pair[1], 1)
		if raw == string(valid) {
			t.Fatal("missing test target " + pair[0])
		}
		if _, err := Render([]byte(raw)); err == nil {
			t.Errorf("accepted %v", pair)
		}
	}
}
func TestEscaping(t *testing.T) {
	data := fixture(t, "20")
	b, err := Render(bytes.Replace(data, []byte("Customer"), []byte("<script>A&B</script>"), 1))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte("&lt;script&gt;A&amp;B")) {
		t.Fatal("label was not escaped")
	}
}

func TestRejectsUnrepresentableEdges(t *testing.T) {
	raw := fixture(t, "20")
	for _, attr := range []string{
		`"label":"submits"`, `"sourceAnchor":{"side":"left","ratio":-0.2}`,
		`"targetAnchor":{"side":"bad","ratio":0.6}`, `"strokeColor":"url(test)"`, `"name":"generic"`,
	} {
		in := bytes.Replace(raw, []byte(`"points":[]`), []byte(attr+`,"points":[]`), 1)
		if _, err := Render(in); err == nil {
			t.Errorf("accepted unsupported %s", attr)
		}
	}
}
func TestOldStereotypes(t *testing.T) {
	in := fixture(t, "single-class")
	for _, c := range []struct{ old, modern string }{{"Abstract", `"isAbstract":true`}, {"Enumeration", `"stereotype":"enumeration"`}, {"Interface", `"stereotype":"interface"`}} {
		with := func(field string) []byte {
			raw := bytes.Replace(in, []byte(`"name":`), []byte(field+`,"name":`), 1)
			out, err := Render(raw)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		if !bytes.Equal(with(`"stereotype":"`+c.old+`"`), with(c.modern)) {
			t.Errorf("did not normalize %s", c.old)
		}
	}
}

func TestInvalidParent(t *testing.T) {
	raw := fixture(t, "edge-diag-6")
	var model diagram
	if err := json.Unmarshal(raw, &model); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"missing", model.Nodes[0].ID, model.Nodes[1].ID} {
		model.Nodes[0].ParentID = id
		data, _ := json.Marshal(model)
		if svg, err := Render(data); err == nil || len(svg) != 0 {
			t.Errorf("accepted missing, invalid or cyclic parent %s", id)
		}
	}
}

func TestLineJump(t *testing.T) {
	in := fixture(t, "line-jump-cross")
	b, err := Render(in)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte("M 200 320 L 292 320 Q 300 310 308 320 L 600 320")) {
		t.Fatal("missing jump on horizontal connector")
	}
}

func BenchmarkRender(b *testing.B) {
	for _, name := range []string{"20", "35", "50", "perf-routing-30-nodes", "usecase-20", "usecase-35", "usecase-50", "activity-20", "activity-35", "activity-50"} {
		b.Run(name, func(b *testing.B) {
			raw, err := os.ReadFile(fixturePath(name))
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := Render(raw); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
