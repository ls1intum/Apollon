package diagram

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"testing"
)

const upstream = "../standalone/webapp/tests/fixtures"

func fixturePath(name string) string {
	local := "testdata/models/" + name + ".json"
	if _, err := os.Stat(local); err == nil {
		return local
	}
	return upstream + "/" + name + ".json"
}
func fixture(t testing.TB, name string) []byte {
	t.Helper()
	r, err := os.ReadFile(fixturePath(name))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = json.Compact(&out, r); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
func fixtures(t *testing.T) []string {
	t.Helper()
	var names []string
	for _, dir := range []string{upstream, "testdata/models"} {
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			name := strings.TrimSuffix(f.Name(), ".json")
			var info struct{ Type string }
			if err := json.Unmarshal(fixture(t, name), &info); err != nil {
				t.Fatal(err)
			}
			if _, ok := notations[info.Type]; ok {
				names = append(names, name)
			}
		}
	}
	if len(names) < 100 {
		t.Fatal("missing fixtures")
	}
	return names
}

func TestExtendedFeatures(t *testing.T) {
	for _, c := range []struct{ name, part string }{
		{"package-edge", `width="40" height="10"`},
		{"edge-diag-6", "translate(565, 355)"},
		{"edge-manual-bends-multi-corner", "L 655 124 L 655 -160 L 650 -160"},
		{"short-edge-pinned-jog", "M 595 390 L 595 410 L 600 410 L 600 425"},
		{"edge-diag-16", "M 495 310 L 495 165 L 335 165 L 335 190"},
		{"routing-case-47", "M 890 385 L 890 270 L 495 270"},
		{"line-jump-complex", "Q 690 210 698 220"},
		{"font-arrival", `<svg width="550"`},
		{"class-diagram", "Legend"},
		{"styled-horizontal", `>items</text>`}, {"styled-vertical", `>0..*</text>`},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, err := Render(fixture(t, c.name))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(b), c.part) {
				t.Errorf("missing geometry %q", c.part)
			}
		})
	}
}
func TestPaint(t *testing.T) {
	raw := fixture(t, "20")
	for _, colour := range []string{"#317abc", "#ccc"} {
		input := bytes.Replace(raw, []byte(`"name":"Customer"`), []byte(fmt.Sprintf(`"name":"Customer","fillColor":"%s"`, colour)), 1)
		input = bytes.Replace(input, []byte(`"points":[]`), []byte(fmt.Sprintf(`"points":[],"strokeColor":"%s"`, colour)), 1)
		out, err := Render(input)
		if err != nil || !strings.Contains(string(out), "fill=\""+colour+"\"") || !strings.Contains(string(out), "stroke=\""+colour+"\"") {
			t.Fatal("missing node or connector color", err)
		}
	}
}
func TestEveryConnector(t *testing.T) {
	for _, name := range fixtures(t) {
		t.Run(name, func(t *testing.T) {
			raw := fixture(t, name)
			var m diagram
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatal(err)
			}
			b, err := Render(raw)
			if err != nil {
				t.Fatal(err)
			}
			d := xml.NewDecoder(bytes.NewReader(b))
			found := map[string]int{}
			for {
				tok, err := d.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if st, ok := tok.(xml.StartElement); ok && st.Name.Local == "path" {
					var id, path string
					for _, a := range st.Attr {
						switch a.Name.Local {
						case "id":
							id = a.Value
						case "d":
							path = a.Value
						}
					}
					if id != "" && strings.HasPrefix(path, "M ") && strings.Contains(path, " L ") {
						found[id]++
					}
				}
			}
			for _, e := range m.Edges {
				if found[e.ID] != 1 {
					t.Errorf("%s emitted %d times", e.ID, found[e.ID])
				}
			}
		})
	}
}

func TestBlockedRoute(t *testing.T) {
	raw := fixture(t, "edge-obstacle-drag")
	var d diagram
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	d.Nodes[2].Position = point{365, 400}
	e := &d.Edges[0]
	e.Data.SourceAnchor = &anchor{"right", .5}
	e.Data.TargetAnchor = &anchor{"left", .5}
	boxes, err := layout(d.Nodes)
	if err != nil {
		t.Fatal(err)
	}
	paths, err := plan(d, boxes)
	if err != nil {
		t.Fatal(err)
	}
	p := paths[0]
	if len(p) < 6 || p[0] != (point{260, 435}) || p[len(p)-1] != (point{600, 435}) {
		t.Errorf("detour lost pinned endpoints: %v", p)
	}
}

func TestRoutingInvariants(t *testing.T) {
	for _, name := range fixtures(t) {
		t.Run(name, func(t *testing.T) {
			raw := fixture(t, name)
			d, err := parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			boxes, err := layout(d.Nodes)
			if err != nil {
				t.Fatal(err)
			}
			paths, err := plan(d, boxes)
			if err != nil {
				t.Fatal(err)
			}
			if len(paths) != len(d.Edges) {
				t.Fatal("missing route")
			}
			for i, p := range paths {
				e := d.Edges[i]
				if len(p) < 2 {
					t.Fatal("empty path")
				}
				for _, end := range []bool{false, true} {
					b, a, v := boxes[e.Source], e.Data.SourceAnchor, p[0]
					if end {
						b, a, v = boxes[e.Target], e.Data.TargetAnchor, p[len(p)-1]
					}
					checkedShape := false
					node := e.Source
					if end {
						node = e.Target
					}
					for _, n := range d.Nodes {
						if n.ID == node {
							b = b.surface(n.Type)
							if n.Type == "flowchartInputOutput" && (v.X > b.x+1 && v.X < b.x+b.w-1) && v.Y > b.y && v.Y < b.y+b.h {
								offset := 20 * (v.Y - b.y) / b.h
								if min(math.Abs(v.X-b.x-20+offset), math.Abs(v.X-b.x-b.w+offset)) > 1 {
									t.Errorf("point off slanted edge: %v", v)
								}
								checkedShape = true
								break
							}
							if n.Type == "useCase" && a != nil {
								if math.Abs(math.Hypot((v.X-b.center().X)/(b.w/2), (v.Y-b.center().Y)/(b.h/2))-1) > .04 {
									t.Errorf("pinned point off ellipse: %v", v)
								}
								checkedShape = true
								break
							}
						}
					}
					if checkedShape {
						continue
					}
					if a != nil {
						s, err := named(a.Side)
						if err != nil || v != b.port(s, a.Ratio).round() {
							t.Errorf("wrong pinned port on %s: %v", e.ID, v)
						}
					}
					if v.X < b.x-1 || v.Y < b.y-1 || v.X > b.x+b.w+1 || v.Y > b.y+b.h+1 || v.X > b.x+1 && v.Y > b.y+1 && v.X < b.x+b.w-1 && v.Y < b.y+b.h-1 {
						t.Errorf("disconnected endpoint %s %v", e.ID, v)
					}
				}
				for j := 1; j < len(p); j++ {
					a, b := p[j-1], p[j]
					if a == b || !notations[d.Type].straight && a.X != b.X && a.Y != b.Y {
						t.Fatalf("invalid segment %v", p)
					}
					if notations[d.Type].straight {
						continue
					} // Straight associations may cross a third node.
					for _, n := range d.Nodes {
						if frame(n.Type) || n.ID == e.Source || n.ID == e.Target {
							continue
						}
						r := boxes[n.ID]
						if min(a.X, b.X) < r.x+r.w && max(a.X, b.X) > r.x && min(a.Y, b.Y) < r.y+r.h && max(a.Y, b.Y) > r.y {
							t.Fatalf("edge %s enters node %s: %v", e.ID, n.ID, p)
						}
					}
				}
			}
		})
	}
}

func TestStaggeredAndTightCorners(t *testing.T) {
	for _, item := range []struct{ file, part string }{
		{"edge-diag-6", "M 640 455 L 640 705 L 765 705"},
		{"edge-diag-7", "M 630 465 L 630 760 L 680 760"},
		{"edge-diag-17", "M 700 585 L 725 585 L 725 495 L 560 495 L 560 420"},
		{"routing-case-61", "M 290 485 L 290 425 L 380 425"},
		{"routing-case-62", "M -20 445 L -20 295 L 70 295"},
		{"readme-hero", "M 485 380 L 535 380 L 535 185"},
	} {
		t.Run(item.file, func(t *testing.T) {
			b, err := Render(fixture(t, item.file))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(b, []byte(item.part)) {
				t.Errorf("want %s", item.part)
			}
		})
	}
}
func TestDensePorts(t *testing.T) {
	for _, name := range []string{"perf-routing-30-nodes", "routing-case-71"} {
		d, err := parse(fixture(t, name))
		if err != nil {
			t.Fatal(err)
		}
		boxes, err := layout(d.Nodes)
		if err != nil {
			t.Fatal(err)
		}
		paths, err := plan(d, boxes)
		if err != nil {
			t.Fatal(err)
		}
		points := map[point]bool{}
		reused := 0
		for _, p := range paths {
			for _, v := range []point{p[0], p[len(p)-1]} {
				if points[v] {
					reused++
				}
				points[v] = true
			}
		}
		if reused > 0 {
			t.Errorf("%s reuses %d endpoints", name, reused)
		}
	}
}

func TestSeparateBranches(t *testing.T) {
	for _, c := range []struct{ name, part string }{
		{"routing-case-60", "M 210 535 L 120 535 L 120 460"},
		{"routing-case-63", "M -170 390 L 110 390 L 110 450"},
		{"readme-hero", "M 685 330 L 685 175 L 650 175"},
	} {
		b, err := Render(fixture(t, c.name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(b, []byte(c.part)) {
			t.Errorf("%s missing %s", c.name, c.part)
		}
	}
}
func TestRejectInvalidManualRoute(t *testing.T) {
	d, err := parse(fixture(t, "edge-manual-bends-multi-corner"))
	if err != nil {
		t.Fatal(err)
	}
	d.Edges[0].Data.Points[0].X += 300
	d.Edges[0].Data.Points[1].X += 300
	bad, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if svg, err := Render(bad); err == nil || len(svg) > 0 {
		t.Fatal("manual route disconnected from node")
	}
}
