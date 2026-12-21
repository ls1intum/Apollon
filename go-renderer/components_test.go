package diagram

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func componentModel(diagram, kind, name string, width, height int, header bool) []byte {
	headerField := "isComponentHeaderShown"
	if kind == "componentSubsystem" {
		headerField = "isComponentSubsystemHeaderShown"
	}
	return []byte(fmt.Sprintf(`{"version":"4.2.0","type":%q,"nodes":[{"id":"a","type":%q,"width":%d,"height":%d,
		"data":{"name":%q,%q:%t}}]}`, diagram, kind, width, height, name, headerField, header))
}

// Paired sizes straddle the editor's last fitting row or word. A stereotype
// changes the vertical budget for centered components only.
func TestComponentLabelLayout(t *testing.T) {
	const profile = "Verify customer profile"
	const payment = "Verify payment"
	for _, tc := range []struct {
		diagram, kind, name string
		width, height       int
		header              bool
		want                []string
		firstY              float64
	}{
		{"ComponentDiagram", "component", profile, 150, 64, true, []string{"Verify customer…"}, 47.1},
		{"ComponentDiagram", "component", profile, 150, 65, true, []string{"Verify customer ", "profile"}, 38.1},
		{"DeploymentDiagram", "deploymentComponent", profile, 150, 70, true, []string{"Verify customer ", "profile"}, 40.6},
		{"ComponentDiagram", "component", profile, 150, 53, false, []string{"Verify customer…"}, 32.1},
		{"ComponentDiagram", "component", profile, 150, 54, false, []string{"Verify customer ", "profile"}, 23.1},
		{"ComponentDiagram", "componentSubsystem", payment, 168, 86, true, []string{"Verify…"}, 46.6},
		{"ComponentDiagram", "componentSubsystem", payment, 168, 87, true, []string{"Verify ", "payment"}, 46.6},
		{"ComponentDiagram", "componentSubsystem", payment, 169, 87, true, []string{payment}, 46.6},
		{"ComponentDiagram", "componentSubsystem", payment, 169, 87, false, []string{payment}, 35.6},
		{"DeploymentDiagram", "deploymentArtifact", payment, 180, 90, false, []string{"Verify ", "payment"}, 30.6},
	} {
		t.Run(fmt.Sprintf("%s/%dx%d/header=%t", tc.kind, tc.width, tc.height, tc.header), func(t *testing.T) {
			svg, err := Render(componentModel(tc.diagram, tc.kind, tc.name, tc.width, tc.height, tc.header))
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				Spans []struct {
					Text string  `xml:",chardata"`
					Y    float64 `xml:"y,attr"`
				} `xml:"g>g>svg>text>tspan"`
			}
			if err := xml.Unmarshal(svg, &result); err != nil {
				t.Fatal(err)
			}
			var lines []string
			for i, span := range result.Spans {
				lines = append(lines, span.Text)
				if want := tc.firstY + float64(i*19); span.Y != want {
					t.Errorf("baseline %d = %g, want %g", i, span.Y, want)
				}
			}
			if !slices.Equal(lines, tc.want) {
				t.Errorf("got %q, want %q", lines, tc.want)
			}
		})
	}
}

func TestDeploymentNameUnderline(t *testing.T) {
	// In the editor's compatibility SVG the widest row (including a space
	// before a following tspan) sets the width, the last sets the baseline.
	for _, tc := range []struct {
		name      string
		height    int
		x1, x2, y float64
	}{
		{"Verify customer profile", 100, 10.25, 139.75, 58.6},
		{"Order processing for international clients", 110, 16.3828125, 133.6171875, 77.6},
		{"Pending approval", 100, 40.9140625, 109.0859375, 58.6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svg, err := Render(componentModel("DeploymentDiagram", "deploymentNode", tc.name, 150, tc.height, false))
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				Lines []struct {
					X1 float64 `xml:"x1,attr"`
					X2 float64 `xml:"x2,attr"`
					Y1 float64 `xml:"y1,attr"`
					Y2 float64 `xml:"y2,attr"`
				} `xml:"g>g>svg>line"`
			}
			if err := xml.Unmarshal(svg, &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Lines) != 1 {
				t.Fatalf("want one underline per name, got %v", result.Lines)
			}
			line := result.Lines[0]
			if line.X1 != tc.x1 || line.X2 != tc.x2 || line.Y1 != tc.y || line.Y2 != tc.y {
				t.Errorf("got %+v, want [%g, %g] at y=%g", line, tc.x1, tc.x2, tc.y)
			}
		})
	}
}

func TestComponentPDFName(t *testing.T) {
	for _, tc := range []struct{ diagram, kind string }{
		{"ComponentDiagram", "component"},
		{"DeploymentDiagram", "deploymentComponent"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			doc, err := RenderPDF(componentModel(tc.diagram, tc.kind, "Verify customer profile", 150, 70, true))
			if err != nil {
				t.Fatal(err)
			}
			ops := pageOperators(t, doc)
			for _, baseline := range []string{"18.48", "40.6", "59.6"} {
				if !bytes.Contains(ops, []byte(" "+baseline+" Tm")) {
					t.Errorf("missing PDF text at baseline %s", baseline)
				}
			}
			if file := verifyPDF(t, doc); file != "" {
				got := strings.Join(strings.Fields(pdfTool(t, "pdftotext", "-layout", file, "-")), " ")
				if got != "«component» Verify customer profile" {
					t.Errorf("extracted text = %q", got)
				}
			}
		})
	}
}
