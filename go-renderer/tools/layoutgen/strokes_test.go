//go:build integration

package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// Exercise the real generator and renderer together. A drift check alone can't
// detect consumers that still paint with the old literal after regeneration.
func copyCheckout(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"library/lib", "standalone/server/assets/fonts", "go-renderer"} {
		if err := os.CopyFS(filepath.Join(root, dir), os.DirFS("../../../"+dir)); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func buildRenderer(t *testing.T, root string) func(*testing.T, string) []byte {
	t.Helper()
	run := func(t *testing.T, name string, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = filepath.Join(root, "go-renderer")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", cmd, err, out)
		}
		return out
	}
	run(t, "go", "generate", ".")
	render := filepath.Join(root, "render")
	run(t, "go", "build", "-o", render, "./cmd/render")
	return func(t *testing.T, raw string) []byte {
		t.Helper()
		model := filepath.Join(root, "model.json")
		if err := os.WriteFile(model, []byte(raw), 0644); err != nil {
			t.Fatal(err)
		}
		return run(t, render, model)
	}
}

func TestGeneratedStrokes(t *testing.T) {
	root := copyCheckout(t)
	file := filepath.Join(root, "library/lib/constants.ts")
	source, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []float64{2, 4, 3.5} {
		// Keep edge, marker and icon widths distinct to catch swapped tokens.
		data := source
		for key, value := range map[string]string{
			"LINE_WIDTH": fmt.Sprint(width), "LINE_WIDTH_EDGE": "3",
			"ICON_LINE_WIDTH": "1.75", "arrow": "2.5", "semicircle": "1.25",
		} {
			pattern := regexp.MustCompile(`(?m)^([ \t]*` + key + `:\s*)` + decimal + `,`)
			data = pattern.ReplaceAll(data, []byte("${1}"+value+","))
		}
		if err := os.WriteFile(file, data, 0644); err != nil {
			t.Fatal(err)
		}
		render := buildRenderer(t, root)
		geometry := func(t *testing.T, raw string) ([]float64, [][4]float64) {
			t.Helper()
			return readGeometry(t, render(t, raw))
		}
		t.Run(fmt.Sprintf("%g/socket", width), func(t *testing.T) {
			widths, _ := geometry(t, `{"version":"4.2.0","type":"ComponentDiagram","nodes":[
                {"id":"a","type":"component","width":120,"height":80},
                {"id":"b","type":"componentInterface","position":{"x":200,"y":25},"width":30,"height":30}
            ],"edges":[{"id":"e","source":"a","target":"b","sourceHandle":"right","targetHandle":"left","type":"ComponentRequiredInterface"}]}`)
			if want := []float64{width, 1.75, 3, 3, 1.25}; !slices.Equal(widths, want) {
				t.Errorf("got strokes %v, want %v", widths, want)
			}
		})
		for _, test := range []struct {
			diagram, node, data string
			strokes             []float64
		}{
			{"ClassDiagram", "class", `{"attributes":[{"id":"a","name":"x"}]}`, []float64{width, width, width}},
			{"ActivityDiagram", "activityFinalNode", `{}`, []float64{width}},
			{"ComponentDiagram", "componentInterface", `{}`, []float64{3}},
			{"DeploymentDiagram", "deploymentArtifact", `{}`, []float64{width, 1.75}},
			{"Sfc", "sfcStart", `{}`, []float64{width, width}},
			{"PetriNet", "petriNetPlace", `{}`, []float64{width}},
			{"UseCaseDiagram", "useCase", `{}`, []float64{width}},
			{"Flowchart", "flowchartFunctionCall", `{}`, []float64{width, width, width}},
			{"BPMN", "bpmnGateway", `{}`, []float64{width, width, width}},
			{"BPMN", "bpmnCallActivity", `{}`, []float64{3 * width}},
			{"BPMN", "bpmnEndEvent", `{"eventType":"terminate"}`, []float64{2 * width, 1.75}},
			{"ReachabilityGraph", "reachabilityGraphMarking", `{"isInitialMarking":true}`, []float64{width, 3, 2.5}},
		} {
			t.Run(fmt.Sprintf("%g/%s", width, test.node), func(t *testing.T) {
				raw := fmt.Sprintf(`{"version":"4.2.0","type":%q,"nodes":[{"id":"n","type":%q,"width":120,"height":80,"data":%s}]}`, test.diagram, test.node, test.data)
				widths, insets := geometry(t, raw)
				if !slices.Equal(widths, test.strokes) {
					t.Errorf("got strokes %v, want %v", widths, test.strokes)
				}
				if test.node == "class" {
					half := width / 2
					want := [][4]float64{{half, half, 120 - width, 40 - half}, {half, half, 120 - width, 30 - width}}
					if !slices.Equal(insets, want) {
						t.Errorf("got class insets %v, want %v", insets, want)
					}
				}
			})
		}
	}
}

func readGeometry(t *testing.T, data []byte) (widths []float64, insets [][4]float64) {
	t.Helper()
	decoder := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return widths, insets
		}
		if err != nil {
			t.Fatal(err)
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		attrs := map[string]string{}
		for _, a := range start.Attr {
			attrs[a.Name.Local] = a.Value
		}
		if value, ok := attrs["stroke-width"]; ok {
			var w float64
			if _, err := fmt.Sscan(value, &w); err != nil {
				t.Fatal(err)
			}
			widths = append(widths, w)
		} else if start.Name.Local == "rect" {
			var box [4]float64
			for i, key := range []string{"x", "y", "width", "height"} {
				if _, err := fmt.Sscan(attrs[key], &box[i]); err != nil {
					t.Fatal(err)
				}
			}
			insets = append(insets, box)
		}
	}
}
