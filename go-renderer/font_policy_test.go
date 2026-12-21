package diagram

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
)

// Switching from the simple path to shaping must not switch font families.
func TestInterBeforeSuppliedFonts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Go-Mono.ttf")
	if err := os.WriteFile(path, gomono.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	fonts, err := LoadFonts(path)
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{Fonts: fonts, StrictGlyphs: true}
	d, err := parse(fixture(t, "single-class"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"iiiiiiiiiiiiiiiiiiiiiiiiiiiiiiii", "iiiiiiiiiiiiiiiiiiiiiiiiiiiiiiii!", "ÄVÄVÄVÄVÄVÄVÄVÄVÄV"} {
		d.Nodes[0].Data.Name = name
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		expected, err := Render(raw)
		if err != nil {
			t.Fatal(err)
		}
		got, err := opts.Render(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(got, []byte(`font-family="&quot;Apollon Inter&quot;, Inter, &quot;Go Mono&quot;,`)) {
			t.Errorf("%q should prefer bundled Inter in the SVG", name)
		}
		if !bytes.Equal(bytes.ReplaceAll(got, []byte(`&quot;Go Mono&quot;, `), nil), expected) {
			t.Errorf("fallback changed SVG geometry for %q", name)
		}
		ref, err := RenderPDF(raw)
		if err != nil {
			t.Fatal(err)
		}
		pdf, err := opts.RenderPDF(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(pageOperators(t, ref), pageOperators(t, pdf)) {
			t.Errorf("fallback changed PDF operators for %q", name)
		}
	}
}

func TestInterSpacesNextToFallbackGlyphs(t *testing.T) {
	fonts, err := LoadFonts("testdata/fonts/notoemoji.ttf")
	if err != nil {
		t.Fatal(err)
	}
	for _, style := range []string{"normal", "bold", "italic"} {
		const icon = "👩🏽‍💻"
		m := typography{fonts: fonts}
		want := m.width(icon, style) + m.width(" Developer team", style)
		if got := m.width(icon+" Developer team", style); got != want {
			t.Errorf("%s width %g, want %g with an Inter space", style, got, want)
		}
		page := pdfPage{typography: typography{fonts: fonts}, fonts: make([]*pdfFont, len(fonts.sources))}
		advance, err := page.shape(icon+" Developer team", style)
		if err != nil || advance*fontSize/1000 != want {
			t.Errorf("%s PDF advance %g, want %g (%v)", style, advance*fontSize/1000, want, err)
		}
	}
}
