// Package diagram measures text using Inter metrics and shapes mixed scripts with OpenType fonts.
package diagram

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/di"
	ot "github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/segmenter"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/norm"
)

// Fonts holds parsed OpenType data. Share it across concurrent exports.
// Mutable faces, script segmentation and shaping buffers belong to one render.
type Fonts struct {
	sources  []fontSource
	families []string
}
type fontSource struct {
	font  *ot.Font
	style string
}

// LoadFonts reads TTF, OTF or collection files in preference order. Provide
// Inter first and the same fallback families available in the SVG viewer.
func LoadFonts(paths ...string) (*Fonts, error) {
	set := &Fonts{}
	seen := map[string]bool{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		faces, err := ot.ParseTTC(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("read font %s: %w", path, err)
		}
		for _, face := range faces {
			desc := face.Describe()
			style := "normal"
			if desc.Aspect.Style == ot.StyleItalic {
				style = "italic"
			} else if desc.Aspect.Weight >= ot.WeightBold {
				style = "bold"
			}
			if !seen[desc.Family] {
				seen[desc.Family] = true
				set.families = append(set.families, "&quot;"+esc(strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(desc.Family))+"&quot;")
			}
			set.sources = append(set.sources, fontSource{face.Font, style})
		}
	}
	return set, nil
}

var fallback = sync.OnceValue(func() *ot.Font {
	f, err := ot.ParseTTF(bytes.NewReader(goregular.TTF))
	if err != nil {
		panic(err)
	}
	return f.Font
})

type typography struct {
	pixelAlignedInk bool
	fonts           *Fonts
	faces           []*ot.Face
	split           shaping.Segmenter
	shaper          shaping.HarfbuzzShaper
	style           string
	missing         rune
}

func (m *typography) ResolveFace(r rune) *ot.Face {
	var alternative *ot.Face
	for i, f := range m.faces {
		if _, ok := f.NominalGlyph(r); !ok {
			continue
		}
		if m.fonts != nil && i < len(m.fonts.sources) && m.fonts.sources[i].style == m.style {
			return f
		}
		if alternative == nil {
			alternative = f
		}
	}
	if alternative != nil {
		return alternative
	}
	return m.faces[0]
}

func clusters(s string) []string {
	var seg segmenter.Segmenter
	seg.Init([]rune(s))
	var out []string
	it := seg.GraphemeIterator()
	for it.Next() {
		out = append(out, string(it.Grapheme().Text))
	}
	return out
}

func (m *typography) selectStyle(style string) {
	if m.faces == nil {
		if m.fonts != nil {
			for _, src := range m.fonts.sources {
				m.faces = append(m.faces, ot.NewFace(src.font))
			}
		}
		if len(m.faces) == 0 {
			m.faces = append(m.faces, ot.NewFace(fallback()))
		}
	}
	m.style = style
}

// centeredBounds returns the horizontal SVG text box relative to its anchor.
// The advance positions the text. Glyph ink can extend past that advance when
// the rasterizer rounds the individual glyph bounds to whole device pixels.
func (m *typography) centeredBounds(s, style string) (float64, float64) {
	advance := m.width(s, style)
	w := math.Ceil(advance*64) / 64
	left, right := -w/2, -w/2
	if !m.pixelAlignedInk || s == "" {
		return left, w / 2
	}
	m.selectStyle(style)
	runes := []rune(norm.NFC.String(s))
	input := shaping.Input{Text: runes, RunEnd: len(runes), Direction: di.DirectionLTR, Size: fixed.I(4 * fontSize)}
	pen := left
	const units = 4 * 64.0
	for _, run := range m.split.Split(input, m) {
		out := m.shaper.Shape(run)
		for _, g := range out.Glyphs {
			if g.GlyphID == 0 {
				return -w / 2, w / 2
			}
			x := pen + float64(g.XOffset)/units
			left = min(left, x+math.Floor(float64(g.XBearing)/units))
			right = max(right, x+math.Ceil(float64(g.XBearing+g.Width)/units))
			pen += float64(g.Advance) / units
		}
	}
	// Use the measured advance for positioning. The shaper supplies the ink
	// overhang relative to the run, independent of pair-kerning precision.
	return left, max(w/2, advance-w/2+(right-pen))
}

func (m *typography) width(s, style string) float64 {
	if isASCII(s) {
		return widthOf(s, style)
	}
	s = norm.NFC.String(s)
	if strings.IndexFunc(s, func(r rune) bool { return r > 255 }) < 0 {
		return widthOf(s, style)
	}
	m.selectStyle(style)
	// Keep full context within a script run. A missing grapheme uses a single
	// em, never one em for every combining mark or joined emoji component.
	var total float64
	runes := []rune(s)
	shape := func(lo, hi int) {
		if hi <= lo {
			return
		}
		input := shaping.Input{Text: runes, RunStart: lo, RunEnd: hi, Direction: di.DirectionLTR, Size: fixed.I(4 * fontSize)}
		for _, run := range m.split.Split(input, m) {
			output := m.shaper.ShapeNoExtents(run)
			// Shape at 4x size to keep subpixel precision in 26.6 fixed point.
			total += float64(output.Advance) / (4 * 64)
		}
	}
	var seg segmenter.Segmenter
	seg.Init(runes)
	from := 0
	it := seg.GraphemeIterator()
	for it.Next() {
		g := it.Grapheme()
		for _, r := range g.Text {
			if unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Variation_Selector, r) {
				continue
			}
			if _, ok := m.ResolveFace(r).NominalGlyph(r); !ok {
				if m.missing == 0 {
					m.missing = r
				}
				shape(from, g.Offset)
				total += fontSize
				from = g.Offset + len(g.Text)
				break
			}
		}
	}
	shape(from, len(runes))
	return total
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// Wrap at Unicode line-break opportunities. Grapheme boundaries are used
// separately when shortening a single token that cannot fit on a line.
func breakWords(s string) []string {
	var seg segmenter.Segmenter
	seg.Init([]rune(s))
	it := seg.LineIterator()
	var parts []string
	for it.Next() {
		parts = append(parts, string(it.Line().Text))
	}
	return parts
}

func (m *typography) linesFor(text string, w float64, limit int) []string {
	var lines []string
	for _, s := range strings.Split(text, "\n") {
		var line string
		for _, word := range breakWords(s) {
			if line != "" && m.width(strings.TrimRight(line+word, " "), "bold") > w {
				lines = append(lines, line)
				line = ""
			}
			line += word
		}
		lines = append(lines, strings.TrimRight(line, " "))
	}
	extra := len(lines) > limit
	if extra {
		lines = lines[:limit]
	}
	for i, line := range lines {
		if !(extra && i == limit-1) && m.width(line, "bold") <= w {
			continue
		}
		parts := clusters(strings.TrimRight(line, " "))
		lo, hi := 0, len(parts)
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if m.width(strings.Join(parts[:mid], "")+"…", "bold") <= w {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		lines[i] = strings.Join(parts[:lo], "") + "…"
	}
	return lines
}

// Some strings, such as control-flow labels and Petri net captions, don't
// affect layout. Check all emitted text when the caller requests coverage.
func (m *typography) checkCoverage(svg []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(svg))
	for {
		token, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if chars, ok := token.(xml.CharData); ok {
			m.width(string(chars), "normal")
			if m.missing != 0 {
				return fmt.Errorf("no font for %U", m.missing)
			}
		}
	}
}
