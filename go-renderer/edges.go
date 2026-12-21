// Package diagram marks line crossings on horizontal segments and positions labels relative to each endpoint.
package diagram

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

func drawEdges(out *drawing, d diagram, paths []route) error {
	edges := d.Edges
	straight := notations[d.Type].straight
	var all []segment
	for i, path := range paths {
		for j := range path {
			path[j] = path[j].round()
		}
		for j := 1; j < len(path); j++ {
			if path[j] == path[j-1] && !(len(path) == 2 && edges[i].Type == edgeSfcDiagramEdge) {
				return fmt.Errorf("edge collapses at pixel resolution")
			}
		}
		all = append(all, path.segments()...)
	}
	for i, e := range edges {
		path := paths[i]
		stroke := paint(e.Data.StrokeColor, "#000000")
		if straight {
			if err := drawStraightLink(out, e, path, stroke); err != nil {
				return err
			}
			continue
		}
		fmt.Fprintf(out, `<path id="%s" d="M %g %g`, esc(e.ID), path[0].X, path[0].Y)
		for j := 1; j < len(path); j++ {
			if path[j] != path[j-1] {
				drawLine(out, segment{path[j-1], path[j]}, all)
			}
		}
		fmt.Fprintf(out, `" fill="none" stroke="%s" stroke-width="%d"`, stroke, edgeStroke)
		if e.Type == edgeClassRealization || strings.HasSuffix(e.Type, "Dependency") || strings.HasPrefix(e.Type, "BPMN") && e.Type != edgeBPMNSequenceFlow {
			out.WriteString(` stroke-dasharray="10"`)
		}
		out.WriteString("/>")
		last := len(path) - 1
		tip := segment{path[last-1], path[last]}
		if socket(e.Type) {
			drawSocket(out, tip, e, stroke)
		} else if err := drawMarker(out, e.Type, tip, stroke); err != nil {
			return err
		}
		ink := paint(e.Data.TextColor, "#000000")
		drawMessages(out, path, e.Data.Messages, ink)
		if e.Type == edgeBPMNMessageFlow {
			p, q := path[0], path[1]
			f := 6 / dist(p, q)
			fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="5.5" fill="#ffffff" stroke="%s" stroke-width="1.3"/>`, p.X+f*(q.X-p.X), p.Y+f*(q.Y-p.Y), stroke)
		}
		if e.Data.Label != "" && e.Type == edgeSfcDiagramEdge {
			_, p := midSegment(path)
			out.text(e.Data.Label, p.X+30, p.Y-1.4, 14, "400", "start", ink)
		} else if e.Data.Label != "" {
			flowLabel(out, path, e.Data.Label, ink, all)
		}
		endLabels(out, path[0], path[1], e.Data.SourceRole, e.Data.SourceMultiplicity, ink)
		endLabels(out, path[last], path[last-1], e.Data.TargetRole, e.Data.TargetMultiplicity, ink)
	}
	return nil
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
		out.snapText = true
		out.textBounds(s, x, y-5.6, fontSize, align, "normal", 0)
		out.snapText = false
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
func markerPoints(kind string, r segment) []point {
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
	const half = markerSize * .866 / 2
	if strings.HasSuffix(kind, "Interface") || kind == edgeSfcDiagramEdge || kind == edgeCommunicationLink || kind == edgeDeploymentAssociation || kind == edgeBPMNAssociationFlow {
		return nil
	}
	switch kind {
	case edgeBPMNSequenceFlow, edgeBPMNMessageFlow, edgeBPMNDataAssociationFlow:
		return []point{p(0, 0), p(bpmnMarkerSize, -rounded(bpmnMarkerSize*.866/2)), p(bpmnMarkerSize, rounded(bpmnMarkerSize*.866/2))}
	case edgeObjectLink, edgeSyntaxTreeLink, edgeClassBidirectional, edgeUseCaseAssociation:
		return nil
	case edgeClassComposition, edgeClassAggregation:
		halfHeight := rounded(rhombusSize * rhombusHeightFactor / 2)
		return []point{p(0, 0), p(rhombusSize/2.0, halfHeight), p(rhombusSize, 0), p(rhombusSize/2.0, -halfHeight)}
	default:
		return []point{p(0, 0), p(markerSize, -half), p(markerSize, half)}
	}
}
func drawMarker(out *drawing, kind string, r segment, stroke string) error {
	pts := markerPoints(kind, r)
	if len(pts) == 0 {
		return nil
	}
	p := func(i int) string { return fmt.Sprintf("%g,%g", pts[i].X, pts[i].Y) }
	var path string
	fill := "#ffffff"
	switch kind {
	case edgeObjectLink, edgeSyntaxTreeLink, edgeClassBidirectional, edgeUseCaseAssociation:
		return nil
	case edgeComponentDependency, edgeDeploymentDependency, edgeBPMNDataAssociationFlow, edgeFlowChartFlowline, edgeReachabilityGraphArc, edgeClassDependency, edgeClassUnidirectional, edgeActivityControlFlow, edgeUseCaseInclude, edgeUseCaseExtend:
		fmt.Fprintf(out, `<path d="M%s L%s L%s" stroke="%s" fill="none" stroke-width="%g" stroke-linecap="round" stroke-linejoin="round"/>`, p(1), p(0), p(2), stroke, iconStroke)
		return nil
	case edgeBPMNSequenceFlow, edgeBPMNMessageFlow, edgePetriNetArc, edgeClassInheritance, edgeClassRealization, edgeUseCaseGeneralization:
		if kind == edgePetriNetArc || kind == edgeBPMNSequenceFlow {
			fill = stroke
		}
		path = fmt.Sprintf("M%s L%s L%s Z", p(0), p(1), p(2))
	case edgeClassComposition, edgeClassAggregation:
		path = fmt.Sprintf("M%s L%s L%s L%s Z", p(0), p(1), p(2), p(3))
		if kind == edgeClassComposition {
			fill = stroke
		}
	default:
		return fmt.Errorf("unsupported relationship: %s", kind)
	}
	fmt.Fprintf(out, `<path d="%s" fill="%s" stroke="%s" stroke-width="1.3"/>`, path, fill, stroke)
	return nil
}
