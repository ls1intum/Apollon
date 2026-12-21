package diagram

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

func TestUnicodeLabelLayout(t *testing.T) {
	for _, s := range []string{"e\u0301", "🏳️‍🌈", "👩🏽‍💻", "🇩🇪", "क्ष", "أ"} {
		if n := len(clusters(s)); n != 1 {
			t.Errorf("%s split into %d clusters", s, n)
		}
	}
	m := &typography{}
	if m.width("café", "normal") != m.width("cafe\u0301", "normal") {
		t.Error("composed and decomposed accents differ")
	}
	if got := m.linesFor("東京大学情報", 35, 4); len(got) != 3 || strings.Join(got, "") != "東京大学情報" {
		t.Errorf("CJK wrapping: %q", got)
	}
	// Each unsupported emoji occupies one em, including repeated clusters.
	const emoji = "👩🏽‍💻"
	for _, width := range []int{24, 40} {
		got := m.linesFor(strings.Repeat(emoji, 8), float64(width), 1)
		if len(got) != 1 || got[0] != strings.Repeat(emoji, width/fontSize)+"…" {
			t.Errorf("split emoji at %dpx: %q", width, got)
		}
	}
}
func TestOpenTypeRuns(t *testing.T) {
	fonts, err := LoadFonts("../standalone/server/assets/fonts/Inter-Regular.ttf", "../standalone/server/assets/fonts/Inter-Bold.ttf")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m := &typography{fonts: fonts}
			// Native hb-shape at 2048 units per em gives 147.1796875 px.
			if n := m.width("Москва Петербург", "normal"); n != 147.1796875 {
				t.Errorf("Cyrillic width %f", n)
			}
			if m.width("Ελληνικά", "bold") == m.width("Ελληνικά", "normal") {
				t.Error("style ignored")
			}
		}()
	}
	wg.Wait()
}

func TestStrictGlyphs(t *testing.T) {
	for _, name := range []string{"single-class", "petri-net", "activity-sequence"} {
		t.Run(name, func(t *testing.T) {
			d, err := parse(fixture(t, name))
			if err != nil {
				t.Fatal(err)
			}
			if name == "activity-sequence" {
				d.Edges[0].Data.Label = "図"
			} else {
				d.Nodes[0].Data.Name = "図"
			}
			raw, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = (Options{StrictGlyphs: true}).Render(raw); err == nil {
				t.Error("expected missing glyph error")
			}
			if svg, err := Render(raw); err != nil || !strings.Contains(string(svg), "図") {
				t.Errorf("fallback lost the original label: %v", err)
			}
		})
	}
}

func TestPixelAlignedInk(t *testing.T) {
	fonts, err := LoadFonts("../standalone/server/assets/fonts/Inter-Regular.ttf", "../standalone/server/assets/fonts/Inter-Bold.ttf")
	if err != nil {
		t.Fatal(err)
	}
	// Chromium on Linux rounds painted glyph edges outwards, including
	// the rightmost r in Member and the zero after Type.
	for _, c := range []struct{ name, fragment string }{
		{"usecase-roles", `width="503.9375"`},
		{"object-diagram", `x1="27.328125" x2="153.15625"`},
	} {
		got, err := (Options{Fonts: fonts, PixelAlignedInk: true}).Render(fixture(t, c.name))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(got), c.fragment) {
			t.Errorf("%s missing %s", c.name, c.fragment)
		}
	}
}

func TestAccentedKerning(t *testing.T) {
	d, err := parse(fixture(t, "single-class"))
	if err != nil {
		t.Fatal(err)
	}
	n := d.Nodes[0]
	n.Data.Attributes, n.Data.Methods = nil, nil
	m := &typography{}
	for _, pair := range []string{"AV", "ÄV", "A\u0308V"} {
		text := strings.Repeat(pair, 8)
		// Native hb-shape on Inter Regular gives fifteen 1273-unit
		// advances and a final 1413-unit V.
		if got, want := m.width(text, "normal"), (15*1273+1413)*fontSize/2048.; got != want {
			t.Errorf("%q advance = %g, want %g", pair, got, want)
		}
		n.Data.Name = text
		b, err := n.bounds()
		if err != nil || b.w != 190 {
			t.Errorf("%q class width = %g, want 190 (err %v)", pair, b.w, err)
		}
	}
}

func TestLabelAdvances(t *testing.T) {
	fonts, err := interFonts()
	if err != nil {
		t.Fatal(err)
	}
	p := pdfPage{typography: typography{fonts: fonts}, fonts: make([]*pdfFont, len(fonts.sources))}
	m := &typography{}
	for _, style := range []string{"normal", "italic", "bold", "bold-italic"} {
		for _, text := range []string{"AVATAR", "ÄV", "A\u0308V", "11:10", "(AB)", "A -> B", "EIST: Course", "Москва"} {
			advance, err := p.shape(text, style)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := m.width(text, style), advance*fontSize/1000; got != want {
				t.Errorf("%s %q layout advance = %g, PDF shapes to %g", style, text, got, want)
			}
		}
	}
}

func TestLabelWhitespace(t *testing.T) {
	const text = " \tA\u00a0  B\r\nC "
	if got := svgText(text); got != "A\u00a0 B C" {
		t.Errorf("collapsed span = %q", got)
	}
	m := &typography{}
	if m.width("A\tB\nC", "normal") != m.width("A B C", "normal") || m.missing != 0 {
		t.Error("layout whitespace should measure as spaces without requiring control glyphs")
	}
}
