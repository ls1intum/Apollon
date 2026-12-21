package diagram

import "fmt"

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
	if weight == "400" {
		return "normal"
	}
	return "bold"
}

func (m *typography) measureLabel(lines []string, weight string) labelLayout {
	l := labelLayout{weight: weight, lines: make([]labelRow, len(lines))}
	for i, text := range lines {
		left, right := m.centeredBounds(text, labelStyle(weight))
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
		if line.text != "" {
			out.includeTextBox(x, y, line.left, line.right, fontSize, 0)
		}
		if anchor == rotatedLabel {
			out.includeTextBox(x, y, line.left, line.right, fontSize, -90)
		}
		fmt.Fprintf(out, `<tspan x="%g" y="%g">%s</tspan>`, x, y+5.6, esc(line.text))
		y += nameLineHeight
	}
	out.WriteString("</text>")
	if anchor == rotatedLabel {
		out.WriteString("</g>")
	}
}
