package diagram

import (
	"bytes"
	"encoding/base64"
	"fmt"
)

func writeInterCSS(out *bytes.Buffer) error {
	out.WriteString("<style>")
	for _, face := range []struct {
		name, style string
		weight      int
	}{
		{"Regular", "normal", 400}, {"Italic", "italic", 400},
		{"Bold", "normal", 700}, {"BoldItalic", "italic", 700},
	} {
		data, err := fontFiles.ReadFile("fonts/Inter-" + face.name + ".ttf")
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "@font-face{font-family:'Apollon Inter';font-weight:%d;font-style:%s;src:url(data:font/ttf;base64,", face.weight, face.style)
		encoder := base64.NewEncoder(base64.StdEncoding, out)
		if _, err := encoder.Write(data); err != nil {
			return err
		}
		if err := encoder.Close(); err != nil {
			return err
		}
		out.WriteString(") format('truetype')}")
	}
	out.WriteString("</style>")
	return nil
}
