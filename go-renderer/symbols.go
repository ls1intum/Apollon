// Package diagram lays out actors, activity symbols and swimlanes with their labels.
package diagram

import (
	"fmt"
	"math"
	"strings"
)

func label(out *drawing, lines []string, x, y float64, weight, ink string, first bool) {
	rotatedLabel(out, lines, x, y, weight, ink, first, 0)
}
func rotatedLabel(out *drawing, lines []string, x, y float64, weight, ink string, first bool, angle float64) {
	fmt.Fprintf(out, `<text x="%g" y="%g" text-anchor="middle" font-size="%dpx" font-weight="%s" %s fill="%s">`, x, y, fontSize, weight, font, ink)
	if !first {
		y -= float64(len(lines)-1) * lineHeight / 2
	}
	style := "bold"
	if weight == "400" {
		style = "normal"
	}
	for i, s := range lines {
		out.textBounds(strings.TrimSpace(s), x, y+float64(i*lineHeight), fontSize, "middle", style, angle)
		fmt.Fprintf(out, `<tspan x="%g" y="%g">%s</tspan>`, x, y+5.6+float64(i*lineHeight), esc(s))
	}
	out.WriteString("</text>")
}
func (m *typography) actorLines(b box, name string) []string {
	return m.linesFor(name, b.w, max(2, int((b.h-118)/lineHeight)))
}
func (m *typography) actorBounds(b box, name string) box {
	lines := m.actorLines(b, name)
	left, right := -30., 30.
	for _, line := range lines {
		l, r := m.centeredBounds(strings.TrimSpace(line), "bold")
		left, right = min(left, l), max(right, r)
	}
	return box{b.x + b.w/2 + left, b.y + 10, right - left, 127.5 + float64(len(lines)-1)*lineHeight}
}
func drawSymbol(out *drawing, c node, b box, stroke, fill, ink string) {
	w, h, name := b.w, b.h, c.Data.Name
	switch c.Type {
	case "useCaseActor":
		fmt.Fprintf(out, `<g transform="translate(%g, 0)" stroke-width="2" stroke="%s"><circle cx="45" cy="25" r="15" fill="%s"/><line x1="45" y1="40" x2="45" y2="80"/><line x1="15" y1="55" x2="75" y2="55"/><line x1="45" y1="80" x2="15" y2="110"/><line x1="45" y1="80" x2="75" y2="110"/></g>`, max(0, (w-90)/2), stroke, fill)
		label(out, c.metrics.actorLines(b, name), w/2, 127.5, "bold", ink, true)
	case "activityInitialNode", "activityFinalNode":
		fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="%g" fill="#000000"/>`, w/2, h/2, w/2)
		if c.Type == "activityFinalNode" {
			fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="%g" fill="#000000" stroke="#ffffff" stroke-width="2"/>`, w/2, h/2, w*.4)
		}
	case "activityForkNode", "activityForkNodeHorizontal":
		fmt.Fprintf(out, `<rect x="0" y="0" width="%g" height="%g" fill="%s"/>`, w, h, paint(c.Data.FillColor, "#000000"))
	case "activityMergeNode":
		fmt.Fprintf(out, `<polyline points="%g,0 %g,%g %g,%g 0,%g %g,0" fill="%s" stroke="%s" stroke-width="2"/>`, w/2, w, h/2, w/2, h, h/2, w/2, fill, stroke)
		label(out, c.metrics.linesFor(name, (w-16)*math.Max(.4, 1-19/h), max(1, int((h-12)/lineHeight))), w/2, h/2, "bold", ink, false)
	default:
		curve := ""
		if c.Type == "activity" || c.Type == "activityActionNode" {
			curve = ` rx="10" ry="10"`
		}
		fmt.Fprintf(out, `<rect stroke="%s" fill="%s" stroke-width="2" x="0" y="0" width="%g" height="%g"%s/>`, stroke, fill, w, h, curve)
		switch c.Type {
		case "activity", "useCaseSystem":
			label(out, c.metrics.linesFor(name, w-24, max(1, int((h-12)/lineHeight))), w/2, 22, "600", ink, true)
		case "activitySwimlane":
			drawLanes(out, c, b, stroke, ink)
		default:
			label(out, c.metrics.linesFor(name, w-16, max(1, int((h-10)/lineHeight))), w/2, h/2, "bold", ink, false)
		}
	}
}

func drawLanes(out *drawing, c node, b box, stroke, ink string) {
	vertical := c.Data.Orientation != "horizontal"
	primary, cross := b.w, b.h
	if !vertical {
		primary, cross = cross, primary
	}
	line := func(x, y, u, v float64) {
		if !vertical {
			x, y, u, v = y, x, v, u
		}
		fmt.Fprintf(out, `<line x1="%g" y1="%g" x2="%g" y2="%g" stroke="%s" stroke-width="2"/>`, x, y, u, v, stroke)
	}
	line(0, 30, primary, 30)
	values := c.Data.Lanes
	n := len(values)
	if n == 0 {
		return
	}
	extents := make([]float64, n)
	sum := 0.
	sized := false
	for i, l := range values {
		size := l.Size
		if size <= 0 {
			size = primary / float64(n)
		} else {
			sized = true
		}
		extents[i] = size
		if i < n-1 {
			sum += size
		}
	}
	if sized {
		if sum > primary-40 && sum > 0 {
			for i := range n - 1 {
				extents[i] *= max(0, primary-40) / sum
			}
			sum = primary - 40
		}
		extents[n-1] = max(40, primary-sum)
	}
	offset := 0.
	for i, l := range values {
		if i > 0 {
			line(offset, 0, offset, cross)
		}
		center := offset + extents[i]/2
		offset += extents[i]
		x, y := center, 15.
		angle := 0.
		if !vertical {
			x, y = y, x
			angle = -90
			fmt.Fprintf(out, `<g transform="rotate(-90, %g, %g)">`, x, y)
		}
		rotatedLabel(out, c.metrics.linesFor(l.Name, extents[i]-8, 1), x, y, "400", ink, false, angle)
		if !vertical {
			out.WriteString("</g>")
		}
	}
}
