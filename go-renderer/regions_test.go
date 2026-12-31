package diagram

import (
	"bytes"
	"encoding/json"
	"testing"
)

func view(t *testing.T, name string) *View {
	t.Helper()
	v, err := Options{}.RenderView(fixture(t, name), false)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Every element a grader can refer to must have a region inside the page.
func TestRegionsCoverAllElements(t *testing.T) {
	for _, name := range fixtures(t) {
		raw := fixture(t, name)
		d, err := parse(raw)
		if err != nil {
			continue
		}
		if _, err := Render(raw); err != nil {
			continue
		}
		t.Run(name, func(t *testing.T) {
			v := view(t, name)
			found := map[string]bool{}
			for _, r := range v.Regions {
				found[r.ID] = true
				if r.Rect != nil && (r.Rect.X < 0 || r.Rect.Y < 0 || r.Rect.X+r.Rect.W > v.Width || r.Rect.Y+r.Rect.H > v.Height) {
					t.Errorf("%s %q is outside the page: %+v", r.Kind, r.ID, *r.Rect)
				}
				for _, p := range r.Points {
					if p.X < 0 || p.Y < 0 || p.X > v.Width || p.Y > v.Height {
						t.Errorf("edge %q is outside the page: %+v", r.ID, p)
					}
				}
			}
			for _, n := range d.Nodes {
				if !found[n.ID] {
					t.Errorf("missing node %q (%s)", n.ID, n.Type)
				}
				for _, m := range append(n.Data.Attributes, n.Data.Methods...) {
					if m.ID != "" && !found[m.ID] {
						t.Errorf("missing member %q", m.ID)
					}
				}
			}
			for _, e := range d.Edges {
				if !found[e.ID] {
					t.Errorf("missing edge %q", e.ID)
				}
			}
		})
	}
}

// Recording must not alter the drawing used by the conversion service.
func TestViewMatchesPDF(t *testing.T) {
	for _, name := range []string{"class-diagram", "bpmn", "sfc", "50"} {
		want, err := RenderPDF(fixture(t, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(want, view(t, name).PDF) {
			t.Errorf("%s: the view differs from the PDF export", name)
		}
	}
}

func TestDarkViewKeepsGeometry(t *testing.T) {
	light := view(t, "class-diagram")
	dark, err := Options{}.RenderView(fixture(t, "class-diagram"), true)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(light.Regions)
	b, _ := json.Marshal(dark.Regions)
	if !bytes.Equal(a, b) || bytes.Equal(light.PDF, dark.PDF) {
		t.Error("dark mode must change the colors only")
	}
}

func TestHitTest(t *testing.T) {
	v := &View{Regions: []Region{
		{ID: "package", Kind: NodeRegion, Rect: &Rect{0, 0, 400, 400}, container: true},
		{ID: "class", Kind: NodeRegion, Rect: &Rect{50, 50, 100, 100}},
		{ID: "attribute", Kind: MemberRegion, Rect: &Rect{50, 90, 100, 30}},
		{ID: "other", Kind: NodeRegion, Rect: &Rect{250, 50, 100, 100}},
		{ID: "front", Kind: NodeRegion, Rect: &Rect{120, 90, 20, 30}},
		{ID: "empty package", Kind: NodeRegion, Rect: &Rect{500, 0, 100, 100}, container: true},
		{ID: "large class", Kind: NodeRegion, Rect: &Rect{700, 0, 100, 100}},
		{ID: "small class", Kind: NodeRegion, Rect: &Rect{710, 10, 10, 10}},
		{ID: "edge", Kind: EdgeRegion, Points: []Point{{150, 100}, {250, 100}}},
		{ID: "crossing edge", Kind: EdgeRegion, Points: []Point{{450, 50}, {800, 50}}},
	}}
	for _, tc := range []struct {
		name            string
		x, y, tolerance float64
		want            string
	}{
		{"member before class", 100, 100, 10, "attribute"},
		{"class header", 100, 60, 10, "class"},
		{"edge inside a package", 200, 106, 10, "edge"},
		{"class next to an edge", 148, 80, 30, "class"},
		{"package background", 200, 300, 10, "package"},
		{"class in front of a member", 130, 100, 10, "front"},
		{"edge across an empty package", 550, 52, 10, "crossing edge"},
		{"class around another class", 750, 52, 10, "large class"},
		{"outside", 500, 500, 10, ""},
	} {
		if got := v.HitTest(tc.x, tc.y, tc.tolerance); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRegionsKnowContainers(t *testing.T) {
	var found recorder
	for _, kind := range []string{nodePackage, nodeActivitySwimlane, nodeClass} {
		out := drawing{regions: &found}
		drawNode(&out, node{ID: kind, Type: kind}, box{0, 0, 100, 100})
	}
	if r := found.regions; len(r) != 3 || !r[0].container || !r[1].container || r[2].container {
		t.Errorf("got %+v", r)
	}
}

func TestDarkColorsIgnoreCase(t *testing.T) {
	for _, hex := range []string{"#ffffff", "#FFFFFF", "#FfFfFf", "#fff", "#FFF"} {
		got, want := pdfPage{colors: darkColors}, pdfPage{}
		got.color(hex, "rg")
		want.color("#13161c", "rg")
		if got.String() != want.String() {
			t.Errorf("%s: got %q, want %q", hex, got.String(), want.String())
		}
	}
}
