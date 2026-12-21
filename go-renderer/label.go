// Package diagram avoids obstacles when placing labels on stepped edges.
package diagram

import (
	"fmt"
	"math"
	"slices"
)

// Try both sides of each arm. Prefer clear placements, then a fitting arm,
// proximity to the path midpoint and the default side, in that order.
func flowLabel(out *drawing, path route, name, ink string, all []segment) {
	_, middle := midSegment(path)
	const gap, height = labelGap, float64(labelLineHeight)
	width := out.metrics.width(name, "bold") * 12 / fontSize
	var best []int
	var x, y float64
	var align string
	for _, s := range path.segments() {
		along, target := height, middle.Y
		if s.horizontal() {
			along, target = width, middle.X
		}
		lo, hi := s.span()
		lo, hi = lo+along/2, hi-along/2
		at := []float64{(lo + hi) / 2}
		if lo <= hi {
			at = []float64{clamp(target, lo, hi), lo, hi}
			for v := lo; v <= hi; v += max(height, along/2, (hi-lo)/maxArmSamples) {
				at = append(at, v)
			}
		}
		for _, v := range at {
			for side := 0; side < 2; side++ {
				p := point{s.from.X, v}
				if s.horizontal() {
					p = point{v, s.from.Y}
				}
				xx, yy, anchor := p.X, p.Y, "middle"
				b := box{p.X - width/2, p.Y - height/2, width, height}
				switch {
				case s.horizontal() && side == 0:
					b.y = p.Y - gap - height
					yy -= gap
				case s.horizontal():
					b.y = p.Y + gap
					yy += gap + 9
				case side == 0:
					b.x = p.X + gap
					xx += gap
					yy += 3
					anchor = "start"
				default:
					b.x = p.X - gap - width
					xx -= gap
					yy += 3
					anchor = "end"
				}
				b = box{b.x - labelClearance, b.y - labelClearance, b.w + 2*labelClearance, b.h + 2*labelClearance}
				cost := []int{0, 0, btoi(lo > hi), int(rounded(math.Hypot(p.X-middle.X, p.Y-middle.Y))), side}
				for _, node := range out.obstacles {
					if node.x < b.x+b.w && node.x+node.w > b.x && node.y < b.y+b.h && node.y+node.h > b.y {
						cost[0]++
					}
				}
				for _, seg := range all {
					if seg != s && min(seg.from.X, seg.to.X) <= b.x+b.w && max(seg.from.X, seg.to.X) >= b.x && min(seg.from.Y, seg.to.Y) <= b.y+b.h && max(seg.from.Y, seg.to.Y) >= b.y {
						cost[1]++
					}
				}
				if best == nil || slices.Compare(cost, best) < 0 {
					best, x, y, align = cost, xx, yy, anchor
				}
			}
		}
	}
	out.snapText = true
	out.textBounds(name, x, y-4.2, 12, align, "bold", 0)
	out.snapText = false
	fmt.Fprintf(out, `<text x="%g" y="%g" text-anchor="%s" font-size="12px" font-weight="700" %s fill="%s">%s</text>`, x, y, align, font, ink, esc(name))
}
