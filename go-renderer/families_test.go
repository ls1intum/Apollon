package diagram

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestNotation(t *testing.T) {
	for _, c := range []struct{ name, part string }{
		{"use-case-diagram", `cx="45" cy="25" r="15"`}, {"usecase-access", "&lt;&lt;include&gt;&gt;"}, {"usecase-refund", "&lt;&lt;extend&gt;&gt;"},
		{"usecase-roles", "M410,151"}, {"usecase-styled", "#ead5ff"}, {"usecase-ticket", ">issues</text>"},
		{"activity-diagram", `stroke="#ffffff"`}, {"activity-diagram", "<polyline"}, {"activity-fork", `width="20" height="230" fill="#000000"`},
		{"activity-decision", ">[yes]</text>"}, {"activity-rows", "rotate(-90"}, {"activity-resize", `x1="240"`}, {"activity-nested", "Registration"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, err := Render(fixture(t, c.name))
			if err != nil || !strings.Contains(string(b), c.part) {
				t.Errorf("want %s, error %v", c.part, err)
			}
		})
	}
}

func TestWaypointVersions(t *testing.T) {
	var m diagram
	if err := json.Unmarshal(fixture(t, "usecase-bends"), &m); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"4.1.0", "4.2.0"} {
		m.Version = version
		raw, _ := json.Marshal(m)
		svg, err := Render(raw)
		if err != nil || strings.Contains(string(svg), "220 25") != (version == "4.2.0") {
			t.Fatalf("waypoints for %s: %v", version, err)
		}
	}
}

// Compare the complete browser handle rings at two different levels of
// subdivision. Ellipses have only 20 of the 36 rectangular handles.
func TestBrowserHandles(t *testing.T) {
	f, err := os.Open("testdata/handles.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) != 37 {
		t.Fatalf("handle cases %d: %v", len(rows), err)
	}
	for _, row := range rows[1:] {
		for i, kind := range []string{"useCaseActor", "useCase"} {
			t.Run(kind+"/"+row[1], func(t *testing.T) {
				m, err := parse(fixture(t, "usecase-ticket"))
				if err != nil {
					t.Fatal(err)
				}
				m.Nodes[0].Width = 250
				if kind == "useCaseActor" {
					m.Nodes[1].Type, m.Nodes[1].Width, m.Nodes[1].Height = kind, 210, 160
				}
				e := &m.Edges[0]
				e.SourceHandle, e.TargetHandle, e.Data.Label = row[0], row[1], ""
				raw, err := json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				svg, err := Render(raw)
				want := row[2+i]
				if want == "" {
					if err == nil {
						t.Fatal("invalid ellipse handle accepted")
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if got := edgePaths(t, svg)[e.ID]; got != want {
					t.Errorf("want %s, got %s", want, got)
				}
			})
		}
	}
}

func TestCoincidentUseCaseLink(t *testing.T) {
	m, err := parse(fixture(t, "usecase-access"))
	if err != nil {
		t.Fatal(err)
	}
	e := &m.Edges[0]
	e.Type = "UseCaseInclude"
	e.Target = e.Source
	e.TargetHandle = e.SourceHandle
	e.Data.TargetAnchor = e.Data.SourceAnchor
	e.Data.Points = nil
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Render(raw); err == nil || !strings.Contains(err.Error(), "collapses") {
		t.Errorf("expected an error for a zero-length include, got %v", err)
	}
}
