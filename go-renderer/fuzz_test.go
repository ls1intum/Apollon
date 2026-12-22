package diagram

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

// Exercise valid layouts, including pin pairs that previously skipped
// obstacle avoidance. The blocker leaves room for detours on both sides.
func FuzzPinnedRoute(f *testing.F) {
	f.Add(uint8(50), uint8(60), uint8(60), uint8(50))
	f.Add(uint8(90), uint8(10), uint8(20), uint8(45))
	f.Fuzz(func(t *testing.T, src, dst, x, y uint8) {
		ratio := func(v uint8) float64 { return float64(10+int(v)%81) / 100 }
		a, b := ratio(src), ratio(dst)
		e := edge{ID: "ab", Source: "a", Target: "b", Type: "ClassDependency", SourceHandle: "right", TargetHandle: "left"}
		e.Data.SourceAnchor = &anchor{"right", a}
		e.Data.TargetAnchor = &anchor{"left", b}
		d := diagram{Type: "ClassDiagram", Nodes: []node{{ID: "a", Type: "class"}, {ID: "b", Type: "class"}, {ID: "c", Type: "class"}}, Edges: []edge{e}}
		boxes := map[string]box{"a": {100, 400, 160, 100}, "b": {600, 400, 160, 100}, "c": {300 + float64(x%121), 350 + float64(y%101), 140, 100}}
		paths, err := plan(d, boxes)
		if err != nil {
			t.Fatal(err)
		}
		r := paths[0]
		if !validManual(r, right, left) || r[0] != boxes["a"].port(right, a).round() || r[len(r)-1] != boxes["b"].port(left, b).round() {
			t.Fatalf("detached or invalid path %v", r)
		}
		for _, leg := range r.segments() {
			if leg.crossesBox(boxes["c"]) {
				t.Fatalf("path %v crosses %v", r, boxes["c"])
			}
		}
	})
}

// Mutate a label inside a valid model so random input reaches wrapping,
// XML escaping, and PDF shaping even when the input contains invalid UTF-8.
func FuzzLabel(f *testing.F) {
	for _, s := range []string{"ÄVÄV", "a<&b", "Cafe\u0301", "A\nB", "مرحبا", "👩🏽‍💻"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 256 {
			t.Skip()
		}
		n := node{ID: "n", Type: "activityActionNode", Width: 160, Height: 70}
		n.Data.Name = s
		raw, err := json.Marshal(diagram{Type: "ActivityDiagram", Version: "4.2.0", Nodes: []node{n}})
		if err != nil {
			t.Fatal(err)
		}
		svg, err := Render(raw)
		if err != nil {
			t.Fatal(err)
		}
		dec := xml.NewDecoder(bytes.NewReader(svg))
		for {
			_, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		doc, err := RenderPDF(raw)
		if err != nil {
			if !strings.Contains(err.Error(), "no PDF glyph") {
				t.Fatal(err)
			}
			return
		}
		if !bytes.HasSuffix(doc, []byte("%%EOF\n")) {
			t.Error("incomplete PDF")
		}
	})
}
