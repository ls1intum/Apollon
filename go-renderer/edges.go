// Package diagram marks line crossings on horizontal segments and positions labels relative to each endpoint.
package diagram

import (
	"fmt"
	"math"
	"slices"
)

func drawEdges(out *drawing, d diagram, paths []route) error {
	// exportUtils converts every edge label's screen rectangle back to
	// flow coordinates with grid snapping. Node labels use local SVG bounds.
	out.snapText = true
	defer func() { out.snapText = false }()
	edges := d.Edges
	straight := notations[d.Type].straight
	var all []segment
	for i, path := range paths {
		for j := range path {
			path[j] = path[j].round()
		}
		for j := 1; j < len(path); j++ {
			if path[j] == path[j-1] && !(len(path) == 2 && edgeDefinitions[edges[i].Type].allowTouching) {
				return fmt.Errorf("edge collapses at pixel resolution")
			}
		}
		all = append(all, path.segments()...)
	}
	for i, e := range edges {
		path := paths[i]
		if out.regions != nil {
			out.regions.addEdge(e, path)
		}
		stroke := paint(e.Data.StrokeColor, "#000000")
		def := edgeDefinitions[e.Type]
		if straight {
			drawStraightLink(out, e, path, stroke, def)
			continue
		}
		fmt.Fprintf(out, `<path id="%s" d="M %g %g`, esc(e.ID), path[0].X, path[0].Y)
		for j := 1; j < len(path); j++ {
			if path[j] != path[j-1] {
				drawLine(out, segment{path[j-1], path[j]}, all)
			}
		}
		finishEdgePath(out, stroke, def)
		last := len(path) - 1
		tip := segment{path[last-1], path[last]}
		if def.marker == interfaceSocket {
			drawSocket(out, tip, e, stroke)
		} else {
			drawMarker(out, def, tip, stroke)
		}
		if def.sourceCircle {
			p, q := path[0], path[1]
			const radius = bpmnMarkerSize / 2.0
			f := rounded(radius+circleStroke/2) / dist(p, q)
			fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="%g" fill="#ffffff" stroke="%s" stroke-width="%g"/>`, p.X+f*(q.X-p.X), p.Y+f*(q.Y-p.Y), radius, stroke, circleStroke)
		}
		drawAnnotations(out, e, def, path, stroke, all)
	}
	return nil
}

func finishEdgePath(out *drawing, stroke string, def edgeDefinition) {
	fmt.Fprintf(out, `" fill="none" stroke="%s" stroke-width="%g"`, stroke, edgeStroke)
	if def.dashed {
		out.WriteString(` stroke-dasharray="10"`)
	}
	out.WriteString("/>")
}

func drawAnnotations(out *drawing, e edge, def edgeDefinition, path route, stroke string, all []segment) {
	ink := paint(e.Data.TextColor, "#000000")
	switch def.annotation {
	case messageLabels:
		drawMessages(out, path, e.Data.Messages, ink)
	case sfcCondition:
		drawCondition(out, path, e.condition, stroke, ink)
	case flowCaption:
		if e.Data.Label != "" {
			flowLabel(out, path, e.Data.Label, ink, all)
		}
	case endpointLabels:
		last := len(path) - 1
		endLabels(out, path[0], path[1], e.Data.SourceRole, e.Data.SourceMultiplicity, ink)
		endLabels(out, path[last], path[last-1], e.Data.TargetRole, e.Data.TargetMultiplicity, ink)
	}
}

func endLabels(out *drawing, p, next point, role, multiplicity, ink string) {
	for k, s := range []string{role, multiplicity} {
		if s == "" {
			continue
		}
		x, y, align := p.X, p.Y, "start"
		if p.Y == next.Y {
			if next.X > x {
				x += 5
			} else {
				x -= 5
				align = "end"
			}
			if k == 0 {
				y -= 10
			} else {
				y += 20
			}
		} else {
			if next.Y > y {
				y += 15
			} else {
				y -= 5
			}
			if k == 0 {
				x -= 10
				align = "end"
			} else {
				x += 10
			}
		}

		out.textBounds(s, x, y-nameBaselineShift, fontSize, align, "normal", 0)
		fmt.Fprintf(out, `<text x="%g" y="%g" text-anchor="%s" font-size="%dpx" fill="%s" font-weight="400" %s>%s</text>`, x, y, align, fontSize, ink, font, esc(s))
	}
}

// A crossing is marked on the horizontal line only. Keep the 16-pixel
// bridges clear of endpoints and draw them in source-to-target order.
func drawLine(out *drawing, r segment, routes []segment) {

	if r.from.Y == r.to.Y {
		y := r.from.Y
		var hits []float64
		for _, v := range routes {
			x := v.from.X
			if x != v.to.X || x < min(r.from.X, r.to.X)+bridgeWidth/2+2 || x > max(r.from.X, r.to.X)-bridgeWidth/2-2 {
				continue
			}
			if y >= min(v.from.Y, v.to.Y)+1 && y <= max(v.from.Y, v.to.Y)-1 {
				hits = append(hits, x)
			}
		}
		slices.Sort(hits)
		offset := float64(bridgeWidth) / 2
		if r.from.X > r.to.X {
			slices.Reverse(hits)
			offset = -offset
		}
		last := math.Inf(-1)
		for _, x := range hits {
			if math.Abs(x-last) < bridgeWidth {
				continue
			}
			fmt.Fprintf(out, " L %g %g Q %g %g %g %g", x-offset, y, x, y-bridgeHeight, x+offset, y)
			last = x
		}
	}
	fmt.Fprintf(out, " L %g %g", r.to.X, r.to.Y)
}

// Points are specified in marker-local coordinates, then rotated into the edge frame.
func markerPoints(def edgeDefinition, r segment) []point {
	if def.marker == noMarker || def.marker == interfaceSocket {
		return nil
	}
	dx, dy := r.to.X-r.from.X, r.to.Y-r.from.Y
	length := math.Hypot(dx, dy)
	// A label gap can consume the entire final segment. The browser
	// reads its direction from the emitted path, where atan2(0,0) is 0.
	ux, uy := 1., 0.
	if length > 0 {
		ux, uy = dx/length, dy/length
	}
	p := func(back, side float64) point {
		return point{rounded(r.to.X - ux*back - uy*side), rounded(r.to.Y - uy*back + ux*side)}
	}
	if def.marker == hollowDiamond || def.marker == filledDiamond {
		halfHeight := rounded(rhombusSize * rhombusHeightFactor / 2)
		return []point{p(0, 0), p(rhombusSize/2.0, halfHeight), p(rhombusSize, 0), p(rhombusSize/2.0, -halfHeight)}
	}
	size, half := float64(markerSize), markerSize*.866/2
	if def.diagram == diagramBPMN {
		size, half = bpmnMarkerSize, rounded(bpmnMarkerSize*.866/2)
	}
	return []point{p(0, 0), p(size, -half), p(size, half)}
}

func drawMarker(out *drawing, def edgeDefinition, r segment, stroke string) {
	pts := markerPoints(def, r)
	if len(pts) == 0 {
		return
	}
	p := func(i int) string { return fmt.Sprintf("%g,%g", pts[i].X, pts[i].Y) }
	if def.marker == openArrow {
		fmt.Fprintf(out, `<path d="M%s L%s L%s" stroke="%s" fill="none" stroke-width="%g" stroke-linecap="round" stroke-linejoin="round"/>`, p(1), p(0), p(2), stroke, arrowStroke)
		return
	}
	fill := "#ffffff"
	if def.marker == filledTriangle || def.marker == filledDiamond {
		fill = stroke
	}
	fmt.Fprintf(out, `<path d="M%s`, p(0))
	for i := 1; i < len(pts); i++ {
		fmt.Fprintf(out, " L%s", p(i))
	}
	weight := triangleStroke
	if def.marker == hollowDiamond || def.marker == filledDiamond {
		weight = rhombusStroke
	}
	fmt.Fprintf(out, ` Z" fill="%s" stroke="%s" stroke-width="%g"/>`, fill, stroke, weight)
}
