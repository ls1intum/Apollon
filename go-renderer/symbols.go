// Package diagram lays out actors, activity symbols and swimlanes with their labels.
package diagram

import (
	"fmt"
)

func drawSymbol(out *drawing, c node, b box, stroke, fill, ink string) {
	w, h, name := b.w, b.h, c.Data.Name
	switch c.Type {
	case nodeUseCaseActor:
		fmt.Fprintf(out, `<g transform="translate(%g, 0)" stroke-width="%g" stroke="%s"><circle cx="45" cy="25" r="15" fill="%s"/><line x1="45" y1="40" x2="45" y2="80"/><line x1="15" y1="55" x2="75" y2="55"/><line x1="45" y1="80" x2="15" y2="110"/><line x1="45" y1="80" x2="75" y2="110"/></g>`, max(0, (w-90)/2), nodeStroke, stroke, fill)
		c.metrics.rectLabel(name, w, max(2*nameLineHeight, h-118), "bold").draw(out, w/2, 127.5, ink, topLabel)
	case nodeActivityInitialNode, nodeActivityFinalNode:
		fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="%g" fill="#000000"/>`, w/2, h/2, w/2)
		if c.Type == nodeActivityFinalNode {
			fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="%g" fill="#000000" stroke="#ffffff" stroke-width="%g"/>`, w/2, h/2, w*.4, nodeStroke)
		}
	case nodeActivityForkNode, nodeActivityForkNodeHorizontal:
		fmt.Fprintf(out, `<rect x="0" y="0" width="%g" height="%g" fill="%s"/>`, w, h, paint(c.Data.FillColor, "#000000"))
	case nodeActivityMergeNode:
		fmt.Fprintf(out, `<polyline points="%g,0 %g,%g %g,%g 0,%g %g,0" fill="%s" stroke="%s" stroke-width="%g"/>`, w/2, w, h/2, w/2, h, h/2, w/2, fill, stroke, nodeStroke)
		c.metrics.measureLabel(c.metrics.diamondLines(name, b), "bold").draw(out, w/2, h/2, ink, middleLabel)
	default:
		curve := ""
		if c.Type == nodeActivity || c.Type == nodeActivityActionNode {
			curve = ` rx="10" ry="10"`
		}
		fmt.Fprintf(out, `<rect stroke="%s" fill="%s" stroke-width="%g" x="0" y="0" width="%g" height="%g"%s/>`, stroke, fill, nodeStroke, w, h, curve)
		switch c.Type {
		case nodeActivity, nodeUseCaseSystem:
			c.metrics.rectLabel(name, w-24, h-28, "600").draw(out, w/2, 22, ink, topLabel)
		case nodeActivitySwimlane:
			drawLanes(out, c, b, stroke, ink)
		default:
			c.metrics.rectLabel(name, w-16, h-16, "bold").draw(out, w/2, h/2, ink, middleLabel)
		}
	}
}

func drawLanes(out *drawing, c node, b box, stroke, ink string) {
	// Chromium reports a single, node-local SVGRect for all the lanes.
	// Its origin and size are single precision, then export adds the
	// node's offset in double precision. Keep this rounding local.
	lanes := drawing{metrics: out.metrics, maxX: b.w, maxY: b.h}
	paintLanes(&lanes, c, b, stroke, ink)
	out.Write(lanes.Bytes())
	x, y := float32(lanes.minX), float32(lanes.minY)
	w, h := float32(lanes.maxX)-x, float32(lanes.maxY)-y
	out.include(point{b.x + float64(x), b.y + float64(y)})
	out.include(point{b.x + float64(x) + float64(w), b.y + float64(y) + float64(h)})
}

func paintLanes(out *drawing, c node, b box, stroke, ink string) {
	vertical := c.Data.Orientation != "horizontal"
	primary, cross := b.w, b.h
	if !vertical {
		primary, cross = cross, primary
	}
	line := func(x, y, u, v float64) {
		if !vertical {
			x, y, u, v = y, x, v, u
		}
		fmt.Fprintf(out, `<line x1="%g" y1="%g" x2="%g" y2="%g" stroke="%s" stroke-width="%g"/>`, x, y, u, v, stroke, nodeStroke)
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
		label := c.metrics.rectLabel(l.Name, extents[i]-8, nameLineHeight, "400")
		if vertical {
			label.draw(out, center, 15, ink, middleLabel)
		} else {
			label.draw(out, 15, center, ink, rotatedLabel)
		}
	}
}
