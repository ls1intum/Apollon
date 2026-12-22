//go:build integration

package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

type textRun struct {
	Text string  `xml:",chardata"`
	Size string  `xml:"font-size,attr"`
	Y    float64 `xml:"y,attr"`
}

// The editor resolves relative sizes before converting central text positions
// to alphabetic baselines. Check the painted SVG after changing the default.
func TestGeneratedTypography(t *testing.T) {
	root := copyCheckout(t)
	file := filepath.Join(root, "library/lib/fontStack.ts")
	source, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`(?m)^(export const DEFAULT_FONT_SIZE\s*=\s*)` + decimal + `$`)
	for _, size := range []int{16, 20} {
		data := pattern.ReplaceAll(source, []byte(fmt.Sprintf("${1}%d", size)))
		if err := os.WriteFile(file, data, 0644); err != nil {
			t.Fatal(err)
		}
		render := buildRenderer(t, root)
		const read = `{"name":"Read"}`
		center16 := []textRun{{"Read", "16px", 50.6}}
		center20 := []textRun{{"Read", "20px", 52}}
		for _, tc := range []struct {
			diagram, kind, data string
			want16, want20      []textRun
		}{
			{"ActivityDiagram", "activityActionNode", read, center16, center20},
			{"BPMN", "bpmnTask", read, center16, center20},
			{"BPMN", "bpmnPool", read, center16, center20},
			{"Flowchart", "flowchartProcess", read, center16, center20},
			{"PetriNet", "petriNetTransition", read, []textRun{{"Read", "16px", 110.6}}, []textRun{{"Read", "20px", 112}}},
			{"Sfc", "sfcJump", read, []textRun{{"Read", "16px", 21.6}}, []textRun{{"Read", "20px", 23}}},
			{"ClassDiagram", "package", read, []textRun{{"Read", "16px", 27.6}}, []textRun{{"Read", "20px", 29}}},
			{"ComponentDiagram", "component", `{"name":"Read","isComponentHeaderShown":true}`,
				[]textRun{{"«component»", "12.8px", 37.98}, {"Read", "16px", 60.1}},
				[]textRun{{"«component»", "16px", 36.6}, {"Read", "20px", 61.5}}},
			{"DeploymentDiagram", "deploymentNode", `{"name":"Read","isComponentHeaderShown":true,"stereotype":"node"}`,
				[]textRun{{"«node»", "12.8px", 26.98}, {"Read", "16px", 46.6}},
				[]textRun{{"«node»", "16px", 28.1}, {"Read", "20px", 48}}},
			{"ClassDiagram", "class", `{"name":"Read","stereotype":"interface","attributes":[{"id":"a","name":"x"}]}`,
				[]textRun{{"«interface»", "13.6px", 20.76}, {"Read", "16px", 39.6}, {"x", "16px", 20.6}},
				[]textRun{{"«interface»", "17px", 21.95}, {"Read", "20px", 41}, {"x", "20px", 22}}},
		} {
			t.Run(fmt.Sprintf("%d/%s", size, tc.kind), func(t *testing.T) {
				raw := fmt.Sprintf(`{"version":"4.2.0","type":%q,"nodes":[{"id":"a","type":%q,"width":180,"height":90,"data":%s}]}`, tc.diagram, tc.kind, tc.data)
				want := tc.want16
				if size == 20 {
					want = tc.want20
				}
				same := func(a, b textRun) bool {
					return a.Text == b.Text && a.Size == b.Size && math.Abs(a.Y-b.Y) < 1e-9
				}
				if got := readTextRuns(t, render(t, raw)); !slices.EqualFunc(got, want, same) {
					t.Errorf("rendered text = %v, want %v", got, want)
				}
			})
		}
	}
}

// A positioned tspan may inherit its size from the enclosing text.
func readTextRuns(t *testing.T, svg []byte) []textRun {
	t.Helper()
	decoder := xml.NewDecoder(bytes.NewReader(svg))
	var runs []textRun
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return runs
		}
		if err != nil {
			t.Fatal(err)
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "text" {
			continue
		}
		var label struct {
			textRun
			Spans []textRun `xml:"tspan"`
		}
		if err := decoder.DecodeElement(&label, &start); err != nil {
			t.Fatal(err)
		}
		if len(label.Spans) == 0 {
			runs = append(runs, label.textRun)
		}
		for _, span := range label.Spans {
			if span.Size == "" {
				span.Size = label.Size
			}
			runs = append(runs, span)
		}
	}
}
