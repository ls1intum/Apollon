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
	"slices"
	"strings"
	"unicode"

	"github.com/go-text/typesetting/bidi"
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
const svgWhitespace = " \t\r\n"

func svgText(text string) string {
	text = strings.Trim(text, svgWhitespace)
	if strings.Contains(text, "  ") || strings.ContainsAny(text, "\n\r\t") {
		text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }), " ")
	}
	return text
}

// Whitespace collapses across the positioned tspans in one SVG text
// element. The span containing the first space keeps its advance when
// more text follows. Bounds and PDF placement must agree on that span.
func svgSpans(lines []string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		last := len(lines) - 1
		for last >= 0 && strings.Trim(lines[last], svgWhitespace) == "" {
			last--
		}
		skipSpace := true
		for i, raw := range lines {
			text := svgText(raw)
			if i <= last && !skipSpace && strings.TrimLeft(raw, svgWhitespace) != raw {
				text = " " + text
			}
			if text != "" {
				skipSpace = strings.TrimRight(raw, svgWhitespace) != raw
				if skipSpace && i < last && text != " " {
					text += " "
				}
			}
			if !yield(i, text) {
				return
			}
		}
	}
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
		space := m.ResolveFace(' ')
		runs := m.split.Split(input, m)
		visualOrder(runs)
		for _, run := range runs {
			if run.Face == space {
				if !yield(shape(run)) {
					return
				}
				continue
			}
			for _, part := range splitFallbackSpaces(run, space) {
				if !yield(shape(part)) {
					return
				}
			}
		}
	}
}

// visualOrder applies Unicode bidi rule L2 to the segmenter's scratch slice.
// Reverse whole runs, leaving their logical text ranges intact for HarfBuzz
// and PDF selection. Each run has one level, so any later space splits only
// need the direction of their own run.
func visualOrder(runs []shaping.Input) {
	if len(runs) < 2 {
		return
	}
	highest, lowestOdd := bidi.Level(0), bidi.Level(math.MaxInt8)
	for i := range runs {
		level := runs[i].Level
		highest = max(highest, level)
		if level%2 != 0 {
			lowestOdd = min(lowestOdd, level)
		}
	}
	// Include intermediate levels, even if no run has that exact level.
	for level := highest; level >= lowestOdd; level-- {
		start := 0
		for i := range runs {
			if runs[i].Level < level {
				slices.Reverse(runs[start:i])
				start = i + 1
			}
		}
		slices.Reverse(runs[start:])
	}
}

// The segmenter lets a fallback face absorb adjacent spaces. A space in
// an emoji font can be as wide as the emoji. Match the SVG font stack by
// keeping ordinary spaces in Inter, preserving the visual order of RTL runs.
func splitFallbackSpaces(run shaping.Input, space *ot.Face) []shaping.Input {
	var parts []shaping.Input
	for start := run.RunStart; start < run.RunEnd; {
		blank := run.Text[start] == ' '
		end := start + 1
		for end < run.RunEnd && (run.Text[end] == ' ') == blank {
			end++
		}
		part := run
		part.RunStart, part.RunEnd = start, end
		if blank {
			part.Face = space
		}
		parts = append(parts, part)
		start = end
	}
	if run.Direction == di.DirectionRTL {
		slices.Reverse(parts)
	}
	return parts
}

// SVG positions each text anchor using a multiple of 1/64 CSS pixel.
func svgAdvance(advance float64) float64 { return math.Ceil(advance*64) / 64 }

// centeredBounds returns the horizontal SVG text box relative to its anchor.
// The advance positions the text. Glyph ink can extend past that advance when
// the rasterizer rounds the individual glyph bounds to whole device pixels.
func (m *typography) centeredBounds(s, style string) (float64, float64) {
	return m.boundsAt(s, style, fontSize)
}
func (m *typography) boundsAt(s, style string, size float64) (float64, float64) {
	return m.inkBounds(svgText(s), style, size)
}

// inkBounds takes text after SVG whitespace processing. A space between
// neighboring spans may survive even at the end of one span.
func (m *typography) inkBounds(s, style string, size float64) (float64, float64) {
	advance := m.width(s, style) * size / fontSize
	w := svgAdvance(advance)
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

// Some strings, such as control-flow labels and Petri net captions, don't
// affect layout. Check all emitted text when the caller requests coverage.
func (m *typography) checkCoverage(svg io.Reader) error {
	dec := xml.NewDecoder(svg)
	inText := false
	for {
		token, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := token.(type) {
		case xml.StartElement:
			if t.Name.Local == "text" {
				inText = true
			}
		case xml.EndElement:
			if t.Name.Local == "text" {
				inText = false
			}
		case xml.CharData:
			if !inText {
				continue
			}
			m.width(string(t), "normal")
			if m.missing != 0 {
				return fmt.Errorf("no font for %U", m.missing)
			}
		}
	}
}
