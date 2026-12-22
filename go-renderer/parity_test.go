package diagram

import (
	"bytes"
	"encoding/xml"
	"io"

	"testing"
)

func edgePaths(t *testing.T, data []byte) map[string]string {
	t.Helper()
	paths, _ := svgPaths(t, data)
	return paths
}

func svgPaths(t *testing.T, data []byte) (map[string]string, []string) {
	t.Helper()
	var markers []string
	svgDepth := 0
	d := xml.NewDecoder(bytes.NewReader(data))
	paths := map[string]string{}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if end, ok := tok.(xml.EndElement); ok && end.Name.Local == "svg" {
			svgDepth--
		}
		start, ok := tok.(xml.StartElement)
		if ok && start.Name.Local == "svg" {
			svgDepth++
		}
		// Nested SVGs hold the nodes, which may use equivalent H/V or
		// L commands. Compare only connector and marker commands here.
		if !ok || start.Name.Local != "path" || svgDepth != 1 {
			continue
		}
		var id, path string
		for _, a := range start.Attr {
			switch a.Name.Local {
			case "id":
				id = a.Value
			case "d":
				path = a.Value
			}
		}
		if id != "" {
			if _, ok := paths[id]; ok {
				t.Fatalf("duplicated path %s", id)
			}
			paths[id] = path
		} else {
			markers = append(markers, path)
		}
	}
	return paths, markers
}
