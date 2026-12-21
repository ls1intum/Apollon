package diagram

import (
	"fmt"
	"strings"
)

// exportUtils resolves dominant-baseline="central" after font-size inheritance.
const nameBaselineShift = centralBaselineShiftEm * fontSize

// These labels use the same baseline correction as compat-mode SVG exports.
func (out *drawing) text(value string, x, y, size float64, weight, align, ink string) {
	if value == "" {
		return
	}
	out.textBounds(value, x, y, size, align, labelStyle(weight), 0)
	fmt.Fprintf(out, `<text x="%g" y="%g" font-size="%gpx" font-weight="%s" text-anchor="%s" fill="%s" %s>%s</text>`, x, y+centralBaselineShiftEm*size, size, weight, align, ink, font, esc(value))
}

// All multiline node labels use the same fitted rows for ink bounds and
// painting. The SVG weight selects the metric face before fitting.
type labelLayout struct {
	lines  []labelRow
	weight string
}

type labelRow struct {
	text        string
	left, right float64 // relative to the center of the span
}

type labelAnchor int

const (
	middleLabel labelAnchor = iota
	topLabel
	rotatedLabel // single-row horizontal swimlane header
)

func labelStyle(weight string) string {
	switch weight {
	case "600", "700", "bold":
		return "bold"
	default:
		return "normal"
	}
}

func (m *typography) measureLabel(lines []string, weight string) labelLayout {
	return m.measureLabelAt(lines, weight, fontSize)
}

func (m *typography) measureLabelAt(lines []string, weight string, size float64) labelLayout {
	l := labelLayout{weight: weight, lines: make([]labelRow, len(lines))}
	// All tspans share one SVG text element. Collapse internal whitespace,
	// preserving one trailing space only when more text follows.
	moreText := false
	for i := len(lines) - 1; i >= 0; i-- {
		text := lines[i]
		painted := svgText(text)
		if painted != "" {
			if moreText && len(strings.TrimRight(text, " \t\r\n")) < len(text) {
				painted += " "
			}
			moreText = true
		}
		left, right := m.inkBounds(painted, labelStyle(weight), size)
		l.lines[i] = labelRow{text, left, right}
	}
	return l
}

func (m *typography) rectLabel(text string, width, height float64, weight string) labelLayout {
	lines := m.wrap(text, width, max(1, int(height/nameLineHeight)), labelStyle(weight))
	return m.measureLabel(lines, weight)
}

func (l labelLayout) draw(out *drawing, x, y float64, ink string, anchor labelAnchor) {
	if len(l.lines) == 0 {
		return
	}
	if anchor == rotatedLabel {
		fmt.Fprintf(out, `<g transform="rotate(-90, %g, %g)">`, x, y)
	}
	fmt.Fprintf(out, `<text x="%g" y="%g" text-anchor="middle" font-size="%dpx" font-weight="%s" %s fill="%s">`, x, y, fontSize, l.weight, font, ink)
	if anchor == middleLabel {
		y -= float64(len(l.lines)-1) * nameLineHeight / 2
	}
	for _, line := range l.lines {
		// The editor includes the text's local box and, for horizontal
		// swimlanes, its rotated ink. Both use the truncated span.
		// SVG stores the positioned span coordinates as floats.
		bx, by := float64(float32(x)), float64(float32(y))
		if line.text != "" {
			out.includeTextBox(bx, by, line.left, line.right, fontSize, 0)
		}
		if anchor == rotatedLabel {
			out.includeTextBox(bx, by, line.left, line.right, fontSize, -90)
		}
		fmt.Fprintf(out, `<tspan x="%g" y="%g">%s</tspan>`, x, y+nameBaselineShift, esc(line.text))
		y += nameLineHeight
	}
	out.WriteString("</text>")
	if anchor == rotatedLabel {
		out.WriteString("</g>")
	}
}
