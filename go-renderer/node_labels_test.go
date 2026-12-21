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

// Compare the outer viewport, including overflowing captions, with Chromium.
// A valid SVG can still have the wrong bounds and scale in a PDF.
func TestNodeInkExtents(t *testing.T) {
	for _, tc := range []struct {
		diagram, kind string
		width, height int
		data, viewBox string
	}{
		{"BPMN", "bpmnAnnotation", 150, 75, `{"name":"Pending approval"}`, "-25 -5 274 205"},
		{"Sfc", "sfcActionTable", 160, 60, `{"actionRows":[{"identifier":"N","name":"Verify   incoming    data"},{"identifier":"S","name":"Action B"}]}`, "-20 0 296.34375 180"},
		{"UseCaseDiagram", "useCaseActor", 100, 160, `{"name":"Approve & ship"}`, "-12.46875 10 204.9375 266.5"},
		{"UseCaseDiagram", "useCaseActor", 100, 160, `{"name":" Confirm order "}`, "-3.734375 10 187.46875 266.5"},
		{"ActivityDiagram", "activitySwimlane", 220, 170, `{"orientation":"horizontal","lanes":[{"name":"Approve"},{"name":"Back office"},{"name":"Delivery"}]}`, "-35.234375 -1.572916030883789 355.234375 293.4739685058594"},
		{"ActivityDiagram", "activitySwimlane", 220, 170, `{"orientation":"vertical","lanes":[{"name":"Release","size":17},{"name":"Release test","size":150},{"name":"QA"},{"name":"Testing and approval"}]}`, "-25.170608043670654 0 345.5143585205078 290"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			raw := fmt.Sprintf(`{"version":"4.2.0","type":"%s","nodes":[{"id":"a","type":"%s","position":{"x":40,"y":60},"width":%d,"height":%d,"data":%s}],"edges":[]}`, tc.diagram, tc.kind, tc.width, tc.height, tc.data)
			svg, err := Render([]byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			var root struct {
				ViewBox string `xml:"viewBox,attr"`
			}
			if err := xml.Unmarshal(svg, &root); err != nil {
				t.Fatal(err)
			}
			if root.ViewBox != tc.viewBox {
				t.Errorf("viewBox = %q, want %q", root.ViewBox, tc.viewBox)
			}
		})
	}
}

func TestDescriptionRequiresOneFullLine(t *testing.T) {
	for _, height := range []int{50, 79, 80} {
		raw := fmt.Sprintf(`{"version":"4.2.0","type":"ClassDiagram","nodes":[{"id":"a","type":"titleAndDesctiption","width":220,"height":%d,"data":{"title":"Title","description":"Description"}}],"edges":[]}`, height)
		svg, err := Render([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(svg), ">Title<") || strings.Contains(string(svg), ">Description<") != (height >= 80) {
			t.Errorf("unexpected text at height %d: %s", height, svg)
		}
	}
}

// getBBox() on central text with the editor's Inter at the given CSS sizes.
func TestCentralTextBounds(t *testing.T) {
	for _, tc := range []struct{ size, height float64 }{{12, 15}, {13.6, 16}, {14, 17}, {16, 20}, {18, 21}, {20, 24}} {
		var d drawing
		d.includeTextBox(0, 0, -1, 1, tc.size, 0)
		if d.minY != -tc.height/2 || d.maxY != tc.height/2 {
			t.Errorf("Inter %gpx spans [%g,%g], want ±%g", tc.size, d.minY, d.maxY, tc.height/2)
		}
	}
}

// A positioned span can lose leading or trailing whitespace only at the
// outer edges of <text> or when an adjacent span already owns the space.
func TestPositionedSpanWhitespace(t *testing.T) {
	fonts, err := interFonts()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		first, second   string
		firstX, secondX float64
	}{
		{"Approve & ", "ship", 7.53125, 33.328125},
		{"Approve &", " ship", 9.4296875, 31.4296875},
		{" Approve &   ", " ship  ", 7.53125, 33.328125},
		{"Approve &", "ship", 9.4296875, 33.328125},
	} {
		t.Run(test.first+"/"+test.second, func(t *testing.T) {
			m := typography{fonts: fonts}
			label := m.measureLabel([]string{test.first, test.second}, "bold")
			p := pdfPage{typography: typography{fonts: fonts}, fonts: make([]*pdfFont, len(fonts.sources))}
			svg := fmt.Sprintf(`<svg viewBox="0 0 100 80"><text font-weight="bold" font-size="16" text-anchor="middle"><tspan x="50" y="20">%s</tspan><tspan x="50" y="40">%s</tspan></text></svg>`, esc(test.first), esc(test.second))
			if err := p.convert([]byte(svg)); err != nil {
				t.Fatal(err)
			}
			for i, x := range []float64{test.firstX, test.secondX} {
				if got := 50 + label.lines[i].left; got != x {
					t.Errorf("span %d starts at %g, want %g", i, got, x)
				}
				var pos pdfPage
				pos.numbers("Tm", 1, 0, 0, -1, x, float64(20*(i+1)))
				if !strings.Contains(p.String(), pos.String()) {
					t.Errorf("PDF span %d should start at %g, got %s", i, x, p.String())
				}
			}
		})
	}
}
