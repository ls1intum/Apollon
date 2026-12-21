// Package diagram shapes Unicode text and writes positioned PDF text operators.
package diagram

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/go-text/typesetting/shaping"
)

func (s svgStyle) face() string {
	if s.bold && s.italic {
		return "bold-italic"
	}
	if s.bold {
		return "bold"
	}
	if s.italic {
		return "italic"
	}
	return "normal"
}

// Positions are in thousandths of an em, as used by PDF's TJ operator.
type pdfGlyph struct {
	index   int
	cid     uint16
	width   int
	x, rise float64
}

// Internal SVG text consists of either one text node or positioned tspans.
// Keep a single text block until its final span is known, then reuse the
// buffers for the next label. Direct text never needs to be buffered.
type pdfSpans struct {
	lines     []string
	positions []spanPosition
}

type spanPosition struct {
	svgStyle
	x, y float64
}

func (s *pdfSpans) add(e *svgElement, text string) {
	s.lines = append(s.lines, text)
	s.positions = append(s.positions, spanPosition{e.svgStyle, e.x, e.y})
}

func (s *pdfSpans) paint(p *pdfPage) error {
	for i, text := range svgSpans(s.lines) {
		at := s.positions[i]
		if err := p.label(at.svgStyle, at.x, at.y, text); err != nil {
			return err
		}
	}
	s.lines = s.lines[:0]
	s.positions = s.positions[:0]
	return nil
}

func (p *pdfPage) label(s svgStyle, x, y float64, text string) error {
	if text == "" || s.fill == "none" {
		return nil
	}
	p.line = p.line[:0]
	p.actualText = false
	var advance float64
	var err error
	style := s.face()
	if simpleLabel(text, style) {
		advance, err = p.latin(text, style)
	} else {
		advance, err = p.shape(text, style)
	}
	if err != nil {
		return err
	}
	if s.hanging {
		y += 0.8 * s.size
	}
	scale := s.size / 1000
	if s.anchor == "middle" {
		x -= svgAdvance(advance*scale) / 2
	} else if s.anchor == "end" {
		x -= svgAdvance(advance * scale)
	}
	p.color(s.fill, "rg")
	// Use a filled rule in the text colour. Its width follows the shaped
	// advance and is independent of the preceding path's dash and cap.
	if s.overline {
		p.numbers("re", x, y-s.size, advance*scale, s.size/14)
		p.WriteString("f\n")
	}
	// Preserve the logical label for copying across multi-glyph and
	// multi-rune clusters, including mixed-direction text.
	if p.actualText {
		p.WriteString("/Span << /ActualText <FEFF")
		writeUTF16(&p.Buffer, text)
		p.WriteString("> >> BDC\n")
	}
	p.WriteString("BT\n")
	current := -1
	position, rise := 0., 0.
	for _, g := range p.line {
		if current != g.index || rise != g.rise {
			if current != -1 {
				p.WriteString(">] TJ\n")
			}
			if current != g.index {
				fmt.Fprintf(p, "/F%d ", g.index)
				p.numbers("Tf", s.size)
				p.numbers("Tm", 1, 0, 0, -1, x+g.x*scale, y)
				position = g.x
				current = g.index
			}
			if rise != g.rise {
				p.numbers("Ts", g.rise*scale)
				rise = g.rise
			}
			p.WriteString("[<")
		}
		// Track the rounded PDF position to avoid cumulative drift.
		adjust := int(math.Round(position - g.x))
		if adjust != 0 {
			p.WriteByte('>')
			p.Write(strconv.AppendInt(p.AvailableBuffer(), int64(adjust), 10))
			p.WriteByte('<')
		}
		writeHex(&p.Buffer, g.cid)
		position += float64(g.width - adjust)
	}
	if current != -1 {
		p.WriteString(">] TJ\n")
	}
	if rise != 0 {
		p.WriteString("0 Ts\n")
	}
	p.WriteString("ET\n")
	if p.actualText {
		p.WriteString("EMC\n")
	}
	return nil
}

func (p *pdfPage) latin(text, style string) (float64, error) {
	index := 0
	switch style {
	case "bold":
		index = 1
	case "italic":
		index = 2
	}
	f, err := p.useFont(index)
	if err != nil {
		return 0, err
	}
	advance := widthOf(text, style, func(i int, x float64) {
		gid := f.source.GlyphIndex(rune(text[i]))
		cid := f.cid(gid, text[i:i+1])
		p.line = append(p.line, pdfGlyph{index, cid, f.width(gid), x * 1000, 0})
	})
	return advance * 1000, nil
}

func (p *pdfPage) shape(text, style string) (float64, error) {
	m := &p.typography
	m.selectStyle(style)
	runes := labelRunes(text)
	const unit = 1000. / shapingEm
	pen := 0.
	for output := range m.shapeRuns(runes, 0, len(runes), false) {
		index := slices.Index(m.faces, output.Face)
		f, err := p.useFont(index)
		if err != nil {
			return 0, err
		}
		textAt := 0
		for i, g := range output.Glyphs {
			from, to := g.TextIndex(), g.TextIndex()+g.RunesCount()
			if g.GlyphID == 0 || g.GlyphID > 65535 {
				return 0, fmt.Errorf("no PDF glyph for %U", runes[from])
			}
			gid := uint16(g.GlyphID)
			if i == 0 || output.Glyphs[i-1].TextIndex() != from {
				textAt = i + clusterBase(output.Glyphs[i:])
			}
			var cluster string
			if i == textAt {
				cluster = string(runes[from:min(to, from+32)])
			}
			cid := f.cid(gid, cluster)
			if g.GlyphsCount() > 1 || g.RunesCount() > 1 {
				p.actualText = true
			}
			p.line = append(p.line, pdfGlyph{index, cid, f.width(gid), pen + float64(g.XOffset)*unit, float64(g.YOffset) * unit})
			pen += float64(g.Advance) * unit
		}
	}
	return pen, nil
}

// Some readers use the font's ToUnicode map instead of the label's
// ActualText. Give a cluster's text to its widest glyph only. A combining
// mark can precede its base and be shared across different letters.
func clusterBase(glyphs []shaping.Glyph) int {
	best := 0
	for i := 1; i < len(glyphs) && glyphs[i].TextIndex() == glyphs[0].TextIndex(); i++ {
		if glyphs[i].Advance > glyphs[best].Advance {
			best = i
		}
	}
	return best
}
