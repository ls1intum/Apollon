// Package diagram measures text using Inter metrics and shapes mixed scripts with OpenType fonts.
package diagram

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"iter"
	"math"
	"os"
	"strings"
	"unicode"

	"github.com/go-text/typesetting/di"
	ot "github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/segmenter"
	"github.com/go-text/typesetting/shaping"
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
	pdf   *fontProgram
}

// LoadFonts reads TTF, OTF or collection files as fallbacks after Inter.
// List families in the order they should be used in both SVG and PDF.
func LoadFonts(paths ...string) (*Fonts, error) {
	set := &Fonts{}
	if len(paths) == 0 {
		return set, nil
	}
	inter, err := interFonts()
	if err != nil {
		return nil, err
	}
	// Copy the slice before appending. The shared Inter set is immutable.
	set.sources = append(set.sources, inter.sources...)
	seen := map[string]bool{"Inter": true, "Apollon Inter": true}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if err := set.addFont(data, path, seen); err != nil {
			return nil, err
		}
	}
	return set, nil
}

func (set *Fonts) addFont(data []byte, path string, seen map[string]bool) error {
	faces, err := ot.ParseTTC(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("read font %s: %w", path, err)
	}
	for index, face := range faces {
		desc := face.Describe()
		style := "normal"
		if desc.Aspect.Style == ot.StyleItalic {
			style = "italic"
			if desc.Aspect.Weight >= ot.WeightBold {
				style = "bold-italic"
			}
		} else if desc.Aspect.Weight >= ot.WeightBold {
			style = "bold"
		}
		if !seen[desc.Family] {
			seen[desc.Family] = true
			set.families = append(set.families, "&quot;"+esc(strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(desc.Family))+"&quot;")
		}
		set.sources = append(set.sources, fontSource{face.Font, style, newFontProgram(data, index)})
	}
	return nil
}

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
		if m.fonts == nil || len(m.fonts.sources) == 0 {
			// The built-in files are part of the binary. Their validity and
			// agreement with the TypeScript server are checked at build time.
			var err error
			m.fonts, err = interFonts()
			if err != nil {
				panic(err)
			}
		}
		for _, src := range m.fonts.sources {
			m.faces = append(m.faces, ot.NewFace(src.font))
		}
	}
	m.style = style
}

// Hanging captions can have ink below the nominal line box (e.g. g).
func (m *typography) descent(s string, size, minimum float64) float64 {
	m.selectStyle("normal")
	for _, r := range s {
		f := m.ResolveFace(r)
		gid, ok := f.NominalGlyph(r)
		if !ok {
			continue
		}
		if bounds, ok := f.GlyphExtents(gid); ok {
			depth := -float64(bounds.YBearing+bounds.Height) * size / float64(f.Upem())
			if m.pixelAlignedInk {
				depth = math.Ceil(depth)
			}
			minimum = max(minimum, depth)
		}
	}
	return minimum
}

// SVG's default whitespace handling collapses spaces and newlines.
func svgText(text string) string {
	text = strings.Trim(text, " \t\r\n")
	if strings.Contains(text, "  ") || strings.ContainsAny(text, "\n\r\t") {
		text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }), " ")
	}
	return text
}

// Identifiers and simple member declarations need only the generated Inter
// advances and pair adjustments. Keep contextual punctuation (e.g. arrows,
// numeric colons, parentheses around capitals) on the full shaping path.
func simpleLabel(s, style string) bool {
	// No generated advances for Inter Bold Italic.
	if style == "bold-italic" {
		return false
	}
	// Use case stereotypes such as <<include>> have literal chevrons.
	if len(s) >= 4 && strings.HasPrefix(s, "<<") && strings.HasSuffix(s, ">>") {
		s = s[2 : len(s)-2]
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == ' ', c == '_':
		case (c == '+' || c == '-') && i == 0 && strings.HasPrefix(s[1:], " "):
		case c == ':' && i > 0 && (s[i-1] == ')' || s[i-1] >= 'a' && s[i-1] <= 'z') && i+1 < len(s) && s[i+1] == ' ':
		case c == '(' && i+1 < len(s) && s[i+1] == ')':
			i++
		default:
			return false
		}
	}
	return true
}

// widthOf measures a simple label in ems. PDF also needs the pen position
// before each glyph, after applying the previous pair's adjustment.
func widthOf(s, style string, emit func(i int, x float64)) float64 {
	widths, kern := &advancesRegular, kernRegular
	switch style {
	case "italic":
		widths, kern = &advancesItalic, kernItalic
	case "bold":
		widths, kern = &advancesBold, kernBold
	}
	pen := 0
	for i := 0; i < len(s); i++ {
		if i > 0 {
			pen += int(kern[uint16(s[i-1])<<8|uint16(s[i])])
		}
		if emit != nil {
			emit(i, float64(pen)/2048)
		}
		pen += int(widths[s[i]-32])
	}
	return float64(pen) / 2048
}

// Shape at Inter's native scale. go-text returns 26.6 fixed-point values.
const shapingEm = 2048 * 64

func labelRunes(text string) []rune {
	// Canvas measurement replaces control whitespace with spaces. A painted
	// SVG span also collapses consecutive spaces in svgText.
	runes := []rune(norm.NFC.String(text))
	for i, r := range runes {
		if r == '\n' || r == '\r' || r == '\t' {
			runes[i] = ' '
		}
	}
	return runes
}

func (m *typography) shapeRuns(text []rune, start, end int, ink bool) iter.Seq[shaping.Output] {
	return func(yield func(shaping.Output) bool) {
		input := shaping.Input{Text: text, RunStart: start, RunEnd: end, Direction: di.DirectionLTR, Size: fixed.Int26_6(shapingEm)}
		shape := m.shaper.ShapeNoExtents
		if ink {
			shape = m.shaper.Shape
		}
		for _, run := range m.split.Split(input, m) {
			if !yield(shape(run)) {
				return
			}
		}
	}
}

// centeredBounds returns the horizontal SVG text box relative to its anchor.
// The advance positions the text. Glyph ink can extend past that advance when
// the rasterizer rounds the individual glyph bounds to whole device pixels.
func (m *typography) centeredBounds(s, style string) (float64, float64) {
	return m.boundsAt(s, style, fontSize)
}
func (m *typography) boundsAt(s, style string, size float64) (float64, float64) {
	s = svgText(s)
	advance := m.width(s, style) * size / fontSize
	w := math.Ceil(advance*64) / 64
	left, right := -w/2, -w/2
	if !m.pixelAlignedInk || s == "" {
		return left, w / 2
	}
	m.selectStyle(style)
	runes := labelRunes(s)
	pen := left
	units := shapingEm / size
	for out := range m.shapeRuns(runes, 0, len(runes), true) {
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
	if simpleLabel(s, style) {
		return widthOf(s, style, nil) * fontSize
	}
	m.selectStyle(style)
	// Keep full context within a script run. A missing grapheme uses a single
	// em, never one em for every combining mark or joined emoji component.
	var total float64
	runes := labelRunes(s)
	shape := func(lo, hi int) {
		if hi <= lo {
			return
		}
		for output := range m.shapeRuns(runes, lo, hi, false) {
			// A full run can overflow the shaper's fixed-point advance.
			for _, g := range output.Glyphs {
				total += float64(g.Advance) * fontSize / shapingEm
			}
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
	return m.wrap(text, w, limit, "bold")
}

func (m *typography) wrap(text string, w float64, limit int, style string) []string {
	// The editor fits lines first, then appends the ellipsis to the last
	// visible row. Reserving its width early loses an extra grapheme.
	w = max(1, w)
	var lines []string
	appendLine := func(line string) bool {
		if len(lines) == limit {
			lines[limit-1] = strings.TrimRight(lines[limit-1], " \t") + "…"
			return false
		}
		lines = append(lines, line)
		return true
	}
	for _, paragraph := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := ""
		for _, word := range breakWords(paragraph) {
			if line != "" && m.width(strings.TrimRight(line+word, " "), style) > w {
				if !appendLine(line) {
					return lines
				}
				line = ""
			}
			if m.width(strings.TrimRight(word, " "), style) > w {
				for _, g := range clusters(word) {
					if line != "" && g != " " && m.width(line+g, style) > w {
						if !appendLine(line) {
							return lines
						}
						line = ""
					}
					line += g
				}
			} else {
				line += word
			}
		}
		if !appendLine(strings.TrimRight(line, " ")) {
			return lines
		}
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

func (m *typography) ellipseLines(text string, b box) []string {
	return m.shapeLines(text, b, func(ratio float64) float64 { return math.Sqrt(1 - ratio*ratio) })
}

func (m *typography) diamondLines(text string, b box) []string {
	return m.shapeLines(text, b, func(ratio float64) float64 { return 1 - ratio })
}

// shapeLines tries progressively taller centered blocks, measuring the
// narrowest point of each row. This mirrors the editor's layoutTextInShape
// with 8px horizontal and 6px vertical padding and a limit of 32 rows.
func (m *typography) shapeLines(text string, b box, fraction func(float64) float64) []string {
	if text == "" {
		return nil
	}
	width, height := b.w-16, b.h-12
	var words []string
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if i > 0 {
			words = append(words, "\n")
		}
		words = append(words, breakWords(line)...)
	}
	var best []string
	for count := 1; count <= 32 && float64(count*nameLineHeight) < height; count++ {
		lines := make([]string, 0, count)
		pending := words
		rest := ""
		for row := 0; row < count && (len(pending) > 0 || rest != ""); row++ {
			edge := float64(max(count-2*row, 2*row-count+2)) * nameLineHeight
			available := width * fraction(edge/height)
			line := ""
			for len(pending) > 0 || rest != "" {
				if rest == "" {
					rest, pending = pending[0], pending[1:]
				}
				if rest == "\n" {
					rest = ""
					break
				}
				candidate := line + rest
				if m.width(strings.TrimRight(candidate, " "), "bold") <= available {
					line, rest = candidate, ""
					continue
				}
				if line == "" {
					// A single unbreakable word can span several rows. Split at
					// grapheme boundaries, always consuming at least one cluster.
					for _, part := range clusters(rest) {
						if line != "" && m.width(line+part, "bold") > available {
							break
						}
						line += part
					}
					rest = rest[len(line):]
				}
				break
			}
			lines = append(lines, line)
		}
		if len(pending) == 0 && rest == "" {
			return lines
		}
		best = lines
	}
	if len(best) == 0 {
		return m.linesFor(text, width, 1)
	}
	last := len(best) - 1
	best[last] = strings.TrimRight(best[last], " ") + "…"
	return best
}
