// Package diagram places component and deployment interfaces on their routed sides.
package diagram

import (
	"fmt"
	"math"
	"strings"
)

// Derive occupied sides from the solved path, since the stored handles can
// disagree with the actual attachments. Socket edges stop before the circle.
func resolveInterfaces(d diagram, boxes map[string]box, routes []route) {
	if d.Type != diagramComponentDiagram && d.Type != diagramDeploymentDiagram {
		return
	}
	occupied := map[string]map[side]bool{}
	required := map[string][]side{}
	radii := map[string]float64{}
	for i, n := range d.Nodes {
		if !strings.HasSuffix(n.Type, "Interface") {
			continue
		}
		occupied[n.ID] = map[side]bool{}
		radii[n.ID] = min(boxes[n.ID].w, boxes[n.ID].h) / 2
		d.Nodes[i].labelSide = "bottom"
	}
	for i, e := range d.Edges {
		path := routes[i]
		if len(path) < 2 {
			continue
		}
		if socket(e.Type) {
			face, _ := boundary(boxes[e.Target], path[len(path)-1])
			required[e.Target] = append(required[e.Target], face)
		}
		for _, end := range []struct {
			id  string
			idx int
		}{{e.Source, 0}, {e.Target, len(path) - 1}} {
			if used := occupied[end.id]; used != nil {
				face, _ := boundary(boxes[end.id], path[end.idx])
				used[face] = true
			}
		}
	}
	// Adjacent sockets share a ball, so use the reduced arc unless
	// the pair arrives on opposite sides (requiredInterfaceUtils.ts).
	for i, e := range d.Edges {
		if !socket(e.Type) {
			continue
		}
		sides := required[e.Target]
		d.Edges[i].reducedSocket = len(sides) > 2 || len(sides) == 2 && sides[0].opposite() != sides[1]
		radius := radii[e.Target]
		if radius == 0 {
			radius = interfaceRadius
		}
		d.Edges[i].socketRadius = radius
	}
	for i, n := range d.Nodes {
		used := occupied[n.ID]
		if used == nil {
			continue
		}
		pos := "bottom-right"
		switch {
		case !used[bottom]:
			pos = "bottom"
		case !used[top]:
			pos = "top"
		case !used[left]:
			pos = "left"
		case !used[right]:
			pos = "right"
		}
		d.Nodes[i].labelSide = pos
	}
}

func drawComponent(out *drawing, c node, b box, stroke, fill, ink string) {
	w, h, d := b.w, b.h, c.Data
	if strings.HasSuffix(c.Type, "Interface") {
		fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="%g" stroke="%s" stroke-width="%g" fill="%s"/>`, w/2, h/2, w/2, stroke, edgeStroke, fill)
		x, y, align := w/2, h+(padding+nameLineHeight)/2.0, "middle"
		switch c.labelSide {
		case "top":
			y = -(padding + nameLineHeight) / 2.0
		case "left":
			x, y, align = -padding/2.0, h/2, "end"
		case "right":
			x, y, align = w+padding/2.0, h/2, "start"
		case "bottom-right":
			x, align = w+padding/2.0, "start"
		}
		out.text(d.Name, x, y, fontSize, "bold", align, ink)
		return
	}
	if c.Type == nodeDeploymentNode {
		fmt.Fprintf(out, `<g stroke="%s" stroke-width="%g" fill="%s"><path d="M 0 8 l 8 -8 H %g l -8 8 Z"/><path d="M %g 0 V %g l -8 8 V 8 Z"/><rect y="8" width="%g" height="%g"/></g>`, stroke, nodeStroke, fill, w, w, h-8, w-8, h-8)
	} else {
		fmt.Fprintf(out, `<rect stroke="%s" stroke-width="%g" fill="%s" width="%g" height="%g"/>`, stroke, nodeStroke, fill, w, h)
		if c.Type == nodeDeploymentArtifact {
			fmt.Fprintf(out, `<g transform="translate(%g,7)" stroke="%s" stroke-width="%g" stroke-miterlimit="10"><path d="M 0 0 L 13 0 L 19.2 7.25 L 19.2 24 L 0 24 L 0 0 Z" fill="%s"/><path d="M 13 0 L 13 7.25 L 19.2 7.25" fill="none"/></g>`, w-25, stroke, iconStroke, fill)
		} else {
			iconFill := "none"
			if c.Type == nodeDeploymentComponent {
				iconFill = fill
			}
			fmt.Fprintf(out, `<g transform="translate(%g,8)" stroke="%s" stroke-width="%g" stroke-miterlimit="10"><path d="M 4.8 0 L 24 0 L 24 24 L 4.8 24 L 4.8 19.2 L 0 19.2 L 0 14.4 L 4.8 14.4 L 4.8 9.6 L 0 9.6 L 0 4.8 L 4.8 4.8 Z" fill="%s"/><path d="M 4.8 4.8 L 9.6 4.8 L 9.6 9.6 L 4.8 9.6 M 4.8 14.4 L 9.6 14.4 L 9.6 19.2 L 4.8 19.2" fill="none"/></g>`, w-32, stroke, iconStroke, iconFill)
		}
	}
	label := c.componentLabel(b)
	x := w / 2
	if label.stereotype != "" {
		out.text("«"+label.stereotype+"»", x, label.stereotypeY, .8*fontSize, "bold", "middle", ink)
	}
	label.name.draw(out, x, label.firstY, ink, topLabel)
	if label.underline {
		out.underlineName(label.name, x, label.firstY, ink)
	}
}

// Mirror StereotypeAndName.tsx. The name budget, first row and optional
// stereotype belong to the same layout, independent of how the icon paints.
type componentLabel struct {
	name                labelLayout
	firstY, stereotypeY float64
	stereotype          string
	underline           bool
}

func (c node) componentLabel(b box) componentLabel {
	const (
		deploymentSideReserve     = 24
		artifactSideReserve       = 60
		topAnchorY                = 30
		plainVerticalReserve      = 16
		stereotypeVerticalReserve = 8
	)
	d := c.Data
	var label componentLabel
	switch c.Type {
	case nodeDeploymentArtifact:
		// The first row stays beside the document icon even on resize.
		label.name = c.metrics.rectLabel(d.Name, b.w-artifactSideReserve, b.h-plainVerticalReserve, "bold")
		label.firstY = 25
	case nodeDeploymentNode, nodeComponentSubsystem:
		sideReserve := float64(subsystemSideReserve)
		if c.Type == nodeDeploymentNode {
			sideReserve = deploymentSideReserve
			label.underline = true
			if d.IsComponentHeaderShown {
				label.stereotype = d.Stereotype
			}
		} else if d.IsComponentSubsystemHeaderShown {
			label.stereotype = "subsystem"
		}
		label.name = c.metrics.rectLabel(d.Name, b.w-sideReserve, b.h-topAnchorY-nameLineHeight, "bold")
		label.firstY = topAnchorY
		if label.stereotype != "" {
			label.stereotypeY = topAnchorY - stereotypeLineHeight/2.0
			label.firstY += stereotypeLineHeight - stereotypeNameGap
		}
	default: // Component and deployment component center the group as a whole.
		height := b.h - plainVerticalReserve
		var header float64
		if d.IsComponentHeaderShown {
			label.stereotype = "component"
			header = stereotypeLineHeight + stereotypeNameGap
			height = b.h - header - stereotypeVerticalReserve
		}
		label.name = c.metrics.rectLabel(d.Name, b.w-2*padding, height, "bold")
		groupTop := (b.h - header - float64(len(label.name.lines)*nameLineHeight)) / 2
		label.stereotypeY = groupTop + stereotypeLineHeight/2.0
		label.firstY = groupTop + header + nameLineHeight/2.0
	}
	return label
}

func socket(kind string) bool {
	return edgeDefinitions[kind].marker == interfaceSocket
}

func drawSocket(out *drawing, r segment, e edge, stroke string) {
	// Required-interface sockets follow the actual target ball radius.
	radius := e.socketRadius + socketGap
	a := math.Atan2(r.to.Y-r.from.Y, r.to.X-r.from.X)
	sin, cos := math.Sincos(a)
	delta := socketArcDegrees * math.Pi / 360
	if e.reducedSocket {
		delta = quarterSocketArcDegrees * math.Pi / 360
	}
	dx, dy := radius*math.Cos(delta), radius*math.Sin(delta)
	c := point{r.to.X + radius*cos, r.to.Y + radius*sin}
	at := func(y float64) point { return point{c.X - dx*cos - y*sin, c.Y - dx*sin + y*cos} }
	u, v := at(-dy), at(dy)
	// exportUtils estimates arc bounds around the chord midpoint.
	mid := at(0)
	const expansion = max(edgeStroke, socketStroke) / 2
	out.include(point{mid.X - radius - expansion, mid.Y - radius - expansion})
	out.include(point{mid.X + radius + expansion, mid.Y + radius + expansion})
	fmt.Fprintf(out, `<path d="M%g,%g A%g,%g 0 0,0 %g,%g" fill="none" stroke="%s" stroke-width="%g"/>`, u.X, u.Y, radius, radius, v.X, v.Y, stroke, socketStroke)
}
