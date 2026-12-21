// Package diagram places component and deployment interfaces on their routed sides.
package diagram

import (
	"fmt"
	"math"
	"strings"
)

// These labels use the same baseline correction as compat-mode SVG exports.
func (out *drawing) text(value string, x, y, size float64, weight, align, ink string) {
	if value == "" {
		return
	}
	style := "normal"
	if weight == "bold" || weight == "600" || weight == "700" {
		style = "bold"
	}
	out.textBounds(value, x, y, size, align, style, 0)
	fmt.Fprintf(out, `<text x="%g" y="%g" font-size="%gpx" font-weight="%s" text-anchor="%s" fill="%s" %s>%s</text>`, x, y+.35*size, size, weight, align, ink, font, esc(value))
}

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
			x, y, align = -5, h/2, "end"
		case "right":
			x, y, align = w+5, h/2, "start"
		case "bottom-right":
			x, align = w+5, "start"
		}
		out.text(d.Name, x, y, 16, "bold", align, ink)
		return
	}
	name := d.Name
	stereotype := "component"
	show := d.IsComponentHeaderShown
	reserve := 20.
	topAligned := false
	if c.Type == nodeDeploymentNode {
		fmt.Fprintf(out, `<g stroke="%s" stroke-width="%g" fill="%s"><path d="M 0 8 l 8 -8 H %g l -8 8 Z"/><path d="M %g 0 V %g l -8 8 V 8 Z"/><rect y="8" width="%g" height="%g"/></g>`, stroke, nodeStroke, fill, w, w, h-8, w-8, h-8)
		topAligned = true
		stereotype = d.Stereotype
		show = show && stereotype != ""
		reserve = 24
	} else {
		fmt.Fprintf(out, `<rect stroke="%s" stroke-width="%g" fill="%s" width="%g" height="%g"/>`, stroke, nodeStroke, fill, w, h)
		if c.Type == nodeDeploymentArtifact {
			fmt.Fprintf(out, `<g transform="translate(%g,7)" stroke="%s" stroke-width="%g" stroke-miterlimit="10"><path d="M 0 0 L 13 0 L 19.2 7.25 L 19.2 24 L 0 24 L 0 0 Z" fill="%s"/><path d="M 13 0 L 13 7.25 L 19.2 7.25" fill="none"/></g>`, w-25, stroke, iconStroke, fill)
			show = false
			reserve = 60
		} else {
			iconFill := "none"
			if c.Type == nodeDeploymentComponent {
				iconFill = fill
			}
			fmt.Fprintf(out, `<g transform="translate(%g,8)" stroke="%s" stroke-width="%g" stroke-miterlimit="10"><path d="M 4.8 0 L 24 0 L 24 24 L 4.8 24 L 4.8 19.2 L 0 19.2 L 0 14.4 L 4.8 14.4 L 4.8 9.6 L 0 9.6 L 0 4.8 L 4.8 4.8 Z" fill="%s"/><path d="M 4.8 4.8 L 9.6 4.8 L 9.6 9.6 L 4.8 9.6 M 4.8 14.4 L 9.6 14.4 L 9.6 19.2 L 4.8 19.2" fill="none"/></g>`, w-32, stroke, iconStroke, iconFill)
			if c.Type == nodeComponentSubsystem {
				topAligned = true
				show = d.IsComponentSubsystemHeaderShown
				stereotype = "subsystem"
			}
		}
	}
	budget := h - 16
	if show {
		budget -= stereotypeLineHeight + stereotypeNameGap
	}
	if topAligned {
		budget = h - 30 - nameLineHeight
	}
	label := c.metrics.rectLabel(name, w-reserve, budget, "bold")
	y := h/2 - float64(len(label.lines)-1)*nameLineHeight/2
	if c.Type == nodeDeploymentArtifact {
		// DeploymentArtifactSVG anchors the first line beside the icon
		// even when the artifact has been resized.
		y = 25
	} else if topAligned {
		y = 30
	}
	if show {
		if topAligned {
			y += 11
		} else {
			y += (stereotypeLineHeight + stereotypeNameGap) / 2.0
		}
		sy := y - 21
		if topAligned {
			sy = y - 18.5
		}
		out.text("«"+stereotype+"»", w/2, sy, 12.8, "bold", "middle", ink)
	}
	label.draw(out, w/2, y, ink, topLabel)
	if c.Type == nodeDeploymentNode {
		for i, row := range label.lines {
			ly := y + 9.6 + float64(i*nameLineHeight)
			fmt.Fprintf(out, `<line x1="%g" x2="%g" y1="%g" y2="%g" stroke="%s" stroke-width="1.2"/>`, w/2+row.left, w/2+row.right, ly, ly, ink)
		}
	}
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
