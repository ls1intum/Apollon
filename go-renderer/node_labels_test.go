package diagram

import (
	"encoding/xml"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Text and bounds from the editor's compatibility SVG with bundled Inter.
func TestNodeLabelLayout(t *testing.T) {
	const review = "Review payment processing for international clients"
	const accented = "ÅVÄVÅVÄVÅVÄVÅVÄV"
	for _, test := range []struct {
		diagram, kind string
		width, height int
		name          string
		lines         []string
		firstY        float64
	}{
		// Adjacent widths on either side of the editor's one-line threshold.
		{"ClassDiagram", "package", 144, 100, "Verify payment", []string{"Verify ", "payment"}, 27.6},
		{"ClassDiagram", "package", 145, 100, "Verify payment", []string{"Verify payment"}, 27.6},
		{"Flowchart", "flowchartProcess", 188, 100, accented, []string{"ÅVÄVÅVÄVÅVÄVÅV", "ÄV"}, 46.1},
		{"Flowchart", "flowchartProcess", 189, 100, accented, []string{accented}, 55.6},
		{"UseCaseDiagram", "useCase", 176, 100, "Check-in/check-out", []string{"Check-in/check-", "out"}, 46.1},
		{"UseCaseDiagram", "useCase", 177, 100, "Check-in/check-out", []string{"Check-in/check-out"}, 55.6},
		{"Flowchart", "flowchartDecision", 248, 100, "Cancel/modify booking", []string{"Cancel/modify ", "booking"}, 46.1},
		{"Flowchart", "flowchartDecision", 249, 100, "Cancel/modify booking", []string{"Cancel/modify booking"}, 55.6},
		{"ClassDiagram", "package", 140, 100, review, []string{"Review ", "payment ", "processing for…"}, 27.6},
		{"ClassDiagram", "colorDescription", 140, 100, review, []string{"Review ", "payment ", "processing for ", "international…"}, 27.1},
		{"Flowchart", "flowchartProcess", 160, 70, accented, []string{"ÅVÄVÅVÄVÅVÄV", "ÅVÄV"}, 31.1},
		{"UseCaseDiagram", "useCase", 160, 100, accented, []string{"ÅVÄVÅVÄVÅV", "ÄVÅVÄV"}, 46.1},
		{"UseCaseDiagram", "useCase", 160, 100, "Check-in/check-out", []string{"Check-", "in/check-out"}, 46.1},
		{"Flowchart", "flowchartDecision", 160, 70, "👩🏽‍💻 Developer team", []string{"👩🏽‍💻", " Developer ", "t…"}, 21.6},
		{"Flowchart", "flowchartDecision", 160, 70, "Cancel/modify booking", []string{"C", "ancel/modif", "y…"}, 21.6},
		{"Flowchart", "flowchartDecision", 160, 70, "Check-in/check-out", []string{"C", "heck-", "i…"}, 21.6},
	} {
		t.Run(fmt.Sprintf("%s/%s/%dx%d", test.kind, test.name, test.width, test.height), func(t *testing.T) {
			raw := fmt.Sprintf(`{"version":"4.2.0","type":"%s","nodes":[{"id":"a","type":"%s","width":%d,"height":%d,"data":{"name":%q}}],"edges":[]}`, test.diagram, test.kind, test.width, test.height, test.name)
			svg, err := Render([]byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				Width float64 `xml:"width,attr"`
				Spans []struct {
					Text string  `xml:",chardata"`
					Y    float64 `xml:"y,attr"`
				} `xml:"g>g>svg>text>tspan"`
			}
			if err := xml.Unmarshal(svg, &result); err != nil {
				t.Fatal(err)
			}
			if result.Width != float64(test.width+120) {
				t.Errorf("viewport width = %g, want %d", result.Width, test.width+120)
			}
			var got []string
			for i, span := range result.Spans {
				got = append(got, span.Text)
				if want := test.firstY + float64(19*i); span.Y != want {
					t.Errorf("line %d baseline = %g, want %g", i, span.Y, want)
				}
			}
			if !slices.Equal(got, test.lines) {
				t.Errorf("got %q, want %q", got, test.lines)
			}
		})
	}
}

func TestAbstractMemberWidths(t *testing.T) {
	for _, test := range []struct {
		member, name string
		width        int
	}{
		{"attributes", "Manage customer profile", 210},
		{"attributes", "Save changes to database", 220},
		{"attributes", "Verify\u00a0payment details", 190},
		{"methods", "Manage customer profile", 220},
	} {
		raw := fmt.Sprintf(`{"version":"4.2.0","type":"ClassDiagram","nodes":[{"id":"a","type":"class","width":160,"height":100,"data":{"name":"Class","%s":[{"id":"m","name":%q,"isAbstract":true}]}}],"edges":[]}`, test.member, test.name)
		svg, err := Render([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(svg), fmt.Sprintf(`<svg width="%d"`, test.width)) || !strings.Contains(string(svg), `font-style="italic"`) {
			t.Errorf("%s %q: want width %d and italic member, got %s", test.member, test.name, test.width, svg)
		}
	}
}

func TestSwimlaneLabelBounds(t *testing.T) {
	for _, test := range []struct {
		orientation, viewBox string
	}{
		{"horizontal", "506.734375 39.234375 323.265625 196.53125"},
		{"vertical", "529.234375 40 196.53125 300"},
	} {
		w, h := 180, 75
		if test.orientation == "vertical" {
			w, h = h, w
		}
		raw := fmt.Sprintf(`{"version":"4.2.0","type":"ActivityDiagram","nodes":[{"id":"a","type":"activitySwimlane","position":{"x":590,"y":100},"width":%d,"height":%d,"data":{"orientation":%q,"lanes":[{"id":"l","name":"WWWWWWWWW"}]}}],"edges":[]}`, w, h, test.orientation)
		svg, err := Render([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(svg), `viewBox="`+test.viewBox+`"`) || !strings.Contains(string(svg), ">WWWW…</tspan>") {
			t.Errorf("%s: wrong fitted label or bounds: %s", test.orientation, svg)
		}
	}
}
