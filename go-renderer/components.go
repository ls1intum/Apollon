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
	if d.Type != "ComponentDiagram" && d.Type != "DeploymentDiagram" {
		return
	}
	occupied := map[string]map[side]bool{}
	for i, n := range d.Nodes {
		if !strings.HasSuffix(n.Type, "Interface") {
			continue
		}
		occupied[n.ID] = map[side]bool{}
		d.Nodes[i].labelSide = "bottom"
	}
	for i, e := range d.Edges {
		path := routes[i]
		if len(path) < 2 {
			continue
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
		if socket(e.Type) {
			last := len(path) - 1
			a, b := path[last-1], path[last]
			if length := dist(a, b); length > 4 {
				path[last] = point{b.X + 4*(a.X-b.X)/length, b.Y + 4*(a.Y-b.Y)/length}
			}
		}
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
		fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="%g" stroke="%s" stroke-width="2" fill="%s"/>`, w/2, h/2, w/2, stroke, fill)
		x, y, align := w/2, h+14.5, "middle"
		switch c.labelSide {
		case "top":
			y = -14.5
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
	if c.Type == "deploymentNode" {
		fmt.Fprintf(out, `<g stroke="%s" stroke-width="2" fill="%s"><path d="M 0 8 l 8 -8 H %g l -8 8 Z"/><path d="M %g 0 V %g l -8 8 V 8 Z"/><rect y="8" width="%g" height="%g"/></g>`, stroke, fill, w, w, h-8, w-8, h-8)
		topAligned = true
		stereotype = d.Stereotype
		show = show && stereotype != ""
		reserve = 24
	} else {
		fmt.Fprintf(out, `<rect stroke="%s" stroke-width="2" fill="%s" width="%g" height="%g"/>`, stroke, fill, w, h)
		if c.Type == "deploymentArtifact" {
			fmt.Fprintf(out, `<g transform="translate(%g,7)" stroke="%s" stroke-width="1.5" stroke-miterlimit="10"><path d="M 0 0 L 13 0 L 19.2 7.25 L 19.2 24 L 0 24 L 0 0 Z" fill="%s"/><path d="M 13 0 L 13 7.25 L 19.2 7.25" fill="none"/></g>`, w-25, stroke, fill)
			show = false
			reserve = 60
		} else {
			iconFill := "none"
			if c.Type == "deploymentComponent" {
				iconFill = fill
			}
			fmt.Fprintf(out, `<g transform="translate(%g,8)" stroke="%s" stroke-width="1.5" stroke-miterlimit="10"><path d="M 4.8 0 L 24 0 L 24 24 L 4.8 24 L 4.8 19.2 L 0 19.2 L 0 14.4 L 4.8 14.4 L 4.8 9.6 L 0 9.6 L 0 4.8 L 4.8 4.8 Z" fill="%s"/><path d="M 4.8 4.8 L 9.6 4.8 L 9.6 9.6 L 4.8 9.6 M 4.8 14.4 L 9.6 14.4 L 9.6 19.2 L 4.8 19.2" fill="none"/></g>`, w-32, stroke, iconFill)
			if c.Type == "componentSubsystem" {
				topAligned = true
				show = d.IsComponentSubsystemHeaderShown
				stereotype = "subsystem"
			}
		}
	}
	budget := h - 16
	if show {
		budget -= 19
	}
	if topAligned {
		budget = h - 49
	}
	lines := c.metrics.linesFor(name, max(1, w-reserve), max(1, int(budget/19)))
	y := h/2 - float64(len(lines)-1)*9.5
	if c.Type == "deploymentArtifact" {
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
			y += 9.5
		}
		sy := y - 21
		if topAligned {
			sy = y - 18.5
		}
		out.text("«"+stereotype+"»", w/2, sy, 12.8, "bold", "middle", ink)
	}
	label(out, lines, w/2, y, "bold", ink, true)
	if c.Type == "deploymentNode" {
		for i, s := range lines {
			a, z := c.metrics.centeredBounds(strings.TrimSpace(s), "bold")
			ly := y + 9.6 + float64(i*lineHeight)
			fmt.Fprintf(out, `<line x1="%g" x2="%g" y1="%g" y2="%g" stroke="%s" stroke-width="1.2"/>`, w/2+a, w/2+z, ly, ly, ink)
		}
	}
}

func socket(kind string) bool {
	return strings.Contains(kind, "Required") && strings.HasSuffix(kind, "Interface")
}

func drawSocket(out *drawing, r segment, stroke string) {
	// An open arc of 165 degrees spans the required interface.
	a := math.Atan2(r.from.Y-r.to.Y, r.from.X-r.to.X)
	at := func(t float64) point {
		return point{r.to.X + 14*(math.Cos(t)-math.Cos(a)), r.to.Y + 14*(math.Sin(t)-math.Sin(a))}
	}
	const delta = 82.5 * math.Pi / 180
	u, v := at(a+delta), at(a-delta)
	fmt.Fprintf(out, `<path d="M%g,%g A14,14 0 0,0 %g,%g" fill="none" stroke="%s" stroke-width="2"/>`, u.X, u.Y, v.X, v.Y, stroke)
}
