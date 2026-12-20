// Package diagram shapes Unicode text and writes positioned PDF text operators.
package diagram

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/norm"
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

func (p *pdfPage) label(s svgStyle, x, y float64, text string) error {
	// SVG's default whitespace handling collapses spaces and newlines.
	text = strings.Trim(text, " \t\r\n")
	if strings.Contains(text, "  ") || strings.ContainsAny(text, "\n\r\t") {
		text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }), " ")
	}
	if text == "" || s.fill == "none" {
		return nil
	}
	p.line = p.line[:0]
	p.actualText = false
	var advance float64
	var err error
	if !s.italic && simpleLabel(text) {
		advance, err = p.latin(text, s.bold)
	} else {
		advance, err = p.shape(text, s.face())
	}
	if err != nil {
		return err
	}
	if s.hanging {
		y += 0.8 * s.size
	}
	scale := s.size / 1000
	if s.anchor == "middle" {
		x -= advance * scale / 2
	} else if s.anchor == "end" {
		x -= advance * scale
	}
	p.color(s.fill, "rg")
	// One cluster can paint several glyphs, or different source strings
	// can select the same glyph. Preserve the logical label for copying.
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

// Identifiers and simple member declarations need only the generated Inter
// advances and pair adjustments. Keep contextual punctuation (e.g. arrows,
// numeric colons, parentheses around capitals) on the full shaping path.
func simpleLabel(s string) bool {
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

func (p *pdfPage) latin(text string, bold bool) (float64, error) {
	index, widths, kern := 0, &advancesRegular, kernRegular
	if bold {
		index, widths, kern = 1, &advancesBold, kernBold
	}
	f, err := p.useFont(index)
	if err != nil {
		return 0, err
	}
	const unit = 1000. / 2048
	pen := 0
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if i > 0 {
			pen += int(kern[uint16(text[i-1])<<8|uint16(ch)])
		}
		gid := f.source.GlyphIndex(rune(ch))
		cid := f.cid(gid, text[i:i+1])
		p.line = append(p.line, pdfGlyph{index, cid, f.width(gid), float64(pen) * unit, 0})
		pen += int(widths[ch-32])
	}
	return float64(pen) * unit, nil
}

func (p *pdfPage) shape(text, style string) (float64, error) {
	m := &p.typography
	m.selectStyle(style)
	runes := []rune(norm.NFC.String(text))
	const em = 2048
	const unit = 1000. / (em * 64)
	input := shaping.Input{Text: runes, RunEnd: len(runes), Direction: di.DirectionLTR, Size: fixed.I(em)}
	pen := 0.
	for _, run := range m.split.Split(input, m) {
		index := slices.Index(m.faces, run.Face)
		f, err := p.useFont(index)
		if err != nil {
			return 0, err
		}
		output := m.shaper.ShapeNoExtents(run)
		for _, g := range output.Glyphs {
			from, to := g.TextIndex(), g.TextIndex()+g.RunesCount()
			if g.GlyphID == 0 || g.GlyphID > 65535 {
				return 0, fmt.Errorf("no PDF glyph for %U", runes[from])
			}
			gid := uint16(g.GlyphID)
			cluster := string(runes[from:min(to, from+32)])
			cid := f.cid(gid, cluster)
			if g.GlyphsCount() > 1 || g.RunesCount() > 1 || f.text[cid] != cluster {
				p.actualText = true
			}
			p.line = append(p.line, pdfGlyph{index, cid, f.width(gid), pen + float64(g.XOffset)*unit, float64(g.YOffset) * unit})
			pen += float64(g.Advance) * unit
		}
	}
	return pen, nil
}
