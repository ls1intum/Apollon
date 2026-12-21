package diagram

import (
	"bytes"
	"fmt"
	"image/png"
	"strings"
	"testing"
)

func TestMemberColors(t *testing.T) {
	for _, tc := range []struct{ diagram, kind string }{
		{"ClassDiagram", "class"}, {"ObjectDiagram", "objectName"}, {"CommunicationDiagram", "communicationObjectName"},
	} {
		t.Run(tc.diagram, func(t *testing.T) {
			raw := []byte(fmt.Sprintf(`{"version":"4.2.0","type":"%s","nodes":[
   {"id":"a","type":"%s","width":160,"height":100,"data":{"name":"A",
    "attributes":[{"id":"f","name":"field","fillColor":"#ff0000","textColor":"#0000ff"}],
    "methods":[{"id":"m","name":"method","fillColor":"#0000ff","textColor":"#ff0000"}]}}],"edges":[]}`, tc.diagram, tc.kind))
			svg, err := Render(raw)
			if err != nil {
				t.Fatal(err)
			}
			for _, color := range []string{"#ff0000", "#0000ff"} {
				if bytes.Count(svg, []byte(`fill="`+color+`"`)) != 2 {
					t.Errorf("missing row or text color %s", color)
				}
				if _, err := Render(bytes.ReplaceAll(raw, []byte(color), []byte("url(#external)"))); err == nil {
					t.Error("accepted invalid member color")
				}
			}
			pdf, err := RenderPDF(raw)
			if err != nil {
				t.Fatal(err)
			}
			if file := verifyPDF(t, pdf); file != "" {
				data := pdfTool(t, "pdftoppm", "-r", "72", "-singlefile", "-png", file)
				img, err := png.Decode(strings.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				// Sample the clear right side of the two rows in the exported document.
				for i, expected := range [][3]uint32{{65535, 0, 0}, {0, 0, 65535}} {
					r, g, b, _ := img.At(190, 115+30*i).RGBA()
					if [3]uint32{r, g, b} != expected {
						t.Errorf("row %d RGB = %d, %d, %d", i, r, g, b)
					}
				}
			}
		})
	}
}
