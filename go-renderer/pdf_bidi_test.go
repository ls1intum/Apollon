package diagram

import (
	"image/png"
	"strings"
	"testing"
)

func TestBidiLabelOrder(t *testing.T) {
	fonts, err := LoadFonts("testdata/fonts/notosansarabic.ttf", "testdata/fonts/notosanshebrew.ttf")
	if err != nil {
		t.Fatal(err)
	}
	m := typography{fonts: fonts}
	// Read runs from left to right on the page, keeping the logical
	// spelling within each word. HarfBuzz orders glyphs within a run.
	for _, tc := range []struct{ label, visual string }{
		{"שלום עולם", "עולם שלום"},
		{"مرحبا بالعالم", "بالعالم مرحبا"},
		{"العربية 2026 UML", "2026 العربية UML"},
		{"שלום 2026 עולם", "עולם 2026 שלום"},
		{"abc مرحبا שלום xyz", "abc שלום مرحبا xyz"},
		{"Customer 123 مرحبا 2026 بالعالم", "Customer 123 بالعالم 2026 مرحبا"},
		{"UML שלום 123 עולם 456 שלום", "UML שלום 456 עולם 123 שלום"},
		// The Latin and Greek runs share an even level inside an RTL isolate.
		{"A \u2067שלום B Δ עולם\u2069 C", "A \u2067עולם B Δ שלום\u2069 C"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			m.selectStyle("normal")
			runes := labelRunes(tc.label)
			var order strings.Builder
			for run := range m.shapeRuns(runes, 0, len(runes), true) {
				start := run.Runes.Offset
				order.WriteString(string(runes[start : start+run.Runes.Count]))
			}
			if got := order.String(); got != tc.visual {
				t.Errorf("visual order %q, want %q", got, tc.visual)
			}
			p := pdfPage{typography: typography{fonts: fonts}, fonts: make([]*pdfFont, len(fonts.sources))}
			advance, err := p.shape(tc.label, "normal")
			if err != nil {
				t.Fatal(err)
			}
			if got, want := advance*fontSize/1000, m.width(tc.label, "normal"); got != want {
				t.Errorf("PDF advance %g, SVG width %g", got, want)
			}
		})
	}
}

func TestPDFBidiNumberPosition(t *testing.T) {
	fonts, err := LoadFonts("testdata/fonts/notosansarabic.ttf")
	if err != nil {
		t.Fatal(err)
	}
	// In the SVG's left-to-right context, the year paints first.
	// Repeat it on the next line as a reference using the same rasterizer.
	const label = "العربية 2026 UML"
	p := pdfPage{typography: typography{fonts: fonts}, fonts: make([]*pdfFont, len(fonts.sources))}
	err = p.convert([]byte(`<svg viewBox="0 0 320 128" font-size="32px">
		<text x="10" y="40">` + label + `</text>
		<text x="10" y="104">2026</text>
	</svg>`))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := p.finish()
	if err != nil {
		t.Fatal(err)
	}
	file := verifyPDF(t, doc)
	if file == "" {
		return
	}
	// -bbox exposes the logical ActualText without adding bidi controls.
	if got := pdfTool(t, "pdftotext", "-bbox", file, "-"); !strings.Contains(got, label) {
		t.Errorf("missing logical label in extracted text %q", got)
	}
	data := pdfTool(t, "pdftoppm", "-r", "72", "-singlefile", "-png", file)
	img, err := png.Decode(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	ink := false
	end := 10 + int(32*widthOf("2026", "normal", nil))
	for x := 10; x < end; x++ {
		for y := range 64 {
			got, _, _, _ := img.At(x, y).RGBA()
			want, _, _, _ := img.At(x, y+64).RGBA()
			if got != want {
				t.Fatalf("expected 2026 at the left of the mixed label, first difference at (%d,%d)", x, y)
			}
			ink = ink || want < 0x8000
		}
	}
	if !ink {
		t.Fatal("reference number was not painted")
	}
}

// Readers such as PDFKit can use ToUnicode even when ActualText is present.
// Each cluster must contribute its text once, including when a mark is
// painted before its base or two letters share the same mark glyph.
func TestPDFClusterMapping(t *testing.T) {
	for _, tc := range []struct {
		font, label, painted string
	}{
		{"arabic", "العربية", "ةيبرعلا"},
		{"devanagari", "हिन्दी परीक्षण", "हिन्दी परीक्षण"},
		{"devanagari", "बैंक खाता", "बैंक खाता"},
		{"thai", "สวัสดีค่ะ", "สวัสดีค่ะ"},
		{"devanagari", "बैंक ब खाता ख", "बैंक ब खाता ख"},
		{"thai", "ว ค ด สวัสดีค่ะ", "ว ค ด สวัสดีค่ะ"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			fonts, err := LoadFonts("testdata/fonts/notosans" + tc.font + ".ttf")
			if err != nil {
				t.Fatal(err)
			}
			p := pdfPage{typography: typography{fonts: fonts}, fonts: make([]*pdfFont, len(fonts.sources))}
			if err := p.convert([]byte(`<svg viewBox="0 0 360 64"><text x="12" y="32">` + tc.label + `</text></svg>`)); err != nil {
				t.Fatal(err)
			}
			var mapped strings.Builder
			for _, g := range p.line {
				mapped.WriteString(p.fonts[g.index].text[g.cid])
			}
			if got := mapped.String(); got != tc.painted {
				t.Errorf("glyph text in paint order %q, want %q", got, tc.painted)
			}
			doc, err := p.finish()
			if err != nil {
				t.Fatal(err)
			}
			if file := verifyPDF(t, doc); file != "" {
				if got := pdfTool(t, "pdftotext", "-bbox", file, "-"); !strings.Contains(got, tc.label) {
					t.Errorf("missing logical label in extracted text %q", got)
				}
			}
		})
	}
}

func TestPDFGlyphMeanings(t *testing.T) {
	f := pdfFont{cids: make(map[uint16]uint16), ids: []uint16{0}, text: []string{""}}
	base, marked, accent := f.cid(12, "क"), f.cid(12, "कि"), f.cid(13, "")
	if base == marked || f.cid(12, "क") != base || f.cid(12, "कि") != marked || f.cid(13, "") != accent {
		t.Fatal("expected stable, distinct mappings for the same outline")
	}
	cmap := string(f.cmap())
	if !strings.Contains(cmap, "2 beginbfchar\n<0001> <0915>\n<0002> <0915093F>\nendbfchar") || strings.Contains(cmap, "<0003>") {
		t.Errorf("unexpected ToUnicode map %s", cmap)
	}
	f.ids = make([]uint16, 65535)
	if f.cid(12, "की") != 0 {
		t.Fatal("expected CID limit")
	}
	if _, err := f.embed(&pdfFile{}); err == nil {
		t.Fatal("expected font embedding to reject CID overflow")
	}
}
