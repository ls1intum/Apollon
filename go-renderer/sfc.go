// Package diagram renders sequential function charts and their action rows.
package diagram

import "fmt"

func drawSFC(out *drawing, c node, b box, stroke, fill, ink string) {
	w, h, d := b.w, b.h, c.Data
	switch c.Type {
	case nodeSfcStart, nodeSfcStep:
		fmt.Fprintf(out, `<rect width="%g" height="%g" stroke="%s" fill="%s" stroke-width="%g"/>`, w, h, stroke, fill, nodeStroke)
		if c.Type == nodeSfcStart {
			fmt.Fprintf(out, `<rect x="5" y="5" width="%g" height="%g" stroke="%s" fill="none" stroke-width="%g"/>`, w-10, h-10, stroke, nodeStroke)
		}
		c.metrics.rectLabel(d.Name, w-16, h-16, "600").draw(out, w/2, h/2, ink, middleLabel)
	case nodeSfcActionTable:
		fmt.Fprintf(out, `<rect width="%g" height="%g" stroke="%s" stroke-width="%g" fill="none"/>`, w, h, stroke, nodeStroke)
		for i, row := range d.ActionRows {
			y := float64(30 * i)
			if out.regions != nil {
				out.regions.add(Region{ID: string(row.ID), Kind: MemberRegion, Label: row.Name, Rect: &Rect{b.x, b.y + y, w, 30}})
			}
			fmt.Fprintf(out, `<rect y="%g" width="%g" height="30" fill="%s" stroke="%s" stroke-width="%g"/>`, y, w, paint(row.FillColor, "#ffffff"), paint(row.StrokeColor, stroke), nodeStroke)
			color := paint(row.TextColor, "#000000")
			out.text(row.Identifier, 15, y+15, 14, "normal", "middle", color)
			out.text(row.Name, 40, y+15, 14, "normal", "start", color)
		}
		fmt.Fprintf(out, `<line x1="30" y1="0" x2="30" y2="%g" stroke="%s" stroke-width="%g"/>`, h, stroke, nodeStroke)
	case nodeSfcTransitionBranch:
		fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="%g" fill="%s" stroke="%s" stroke-width="%g"/>`, w/2, h/2, w/2, paint(d.FillColor, stroke), stroke, nodeStroke)
		if d.ShowHint {
			out.text(d.Name, w/2, h+15, fontSize, "400", "middle", ink)
		}
	case nodeSfcJump:
		fmt.Fprintf(out, `<polyline points="8,6 8,26 28,16 8,6" fill="%s" stroke="%s" stroke-width="%g" stroke-linejoin="miter"/>`, fill, stroke, nodeStroke)
		out.text(d.Name, 36, h/2, fontSize, "600", "start", ink)
	}
}

// SFC conditions sit beside the middle segment. The optional transition
// bar is perpendicular to it, independently of the negation overline.
func drawCondition(out *drawing, path route, c transitionCondition, stroke, ink string) {
	if !c.ShowBar && c.DisplayName == "" {
		return
	}
	const halfLength, strokeWidth, offset, size = 20., 10., 30., 14.
	i, p := midSegment(path)
	x, y, align := p.X+offset, p.Y, "start"
	dx, dy := halfLength, 0.
	if path[i-1].Y == path[i].Y {
		x, y, align = p.X, p.Y+offset, "middle"
		dx, dy = 0, halfLength
	}
	if c.ShowBar {
		out.include(point{p.X - dx - strokeWidth/2, p.Y - dy - strokeWidth/2})
		out.include(point{p.X + dx + strokeWidth/2, p.Y + dy + strokeWidth/2})
		fmt.Fprintf(out, `<line x1="%g" y1="%g" x2="%g" y2="%g" stroke="%s" stroke-width="%g"/>`, p.X-dx, p.Y-dy, p.X+dx, p.Y+dy, stroke, strokeWidth)
	}
	if c.DisplayName == "" {
		return
	}
	decoration := ""
	if c.IsNegated {
		decoration = ` text-decoration="overline"`
	}
	// The editor converts dominant-baseline="middle" to a 0.25em offset.
	out.textBounds(c.DisplayName, x, y-.1*size, size, align, "normal", 0)
	fmt.Fprintf(out, `<text x="%g" y="%g" font-size="%gpx" font-weight="400" text-anchor="%s" fill="%s"%s %s>%s</text>`, x, y+.25*size, size, align, ink, decoration, font, esc(c.DisplayName))
}
