// Package diagram renders sequential function charts and their action rows.
package diagram

import "fmt"

func drawSFC(out *drawing, c node, b box, stroke, fill, ink string) {
	w, h, d := b.w, b.h, c.Data
	switch c.Type {
	case nodeSfcStart, nodeSfcStep:
		fmt.Fprintf(out, `<rect width="%g" height="%g" stroke="%s" fill="%s" stroke-width="2"/>`, w, h, stroke, fill)
		if c.Type == nodeSfcStart {
			fmt.Fprintf(out, `<rect x="5" y="5" width="%g" height="%g" stroke="%s" fill="none" stroke-width="2"/>`, w-10, h-10, stroke)
		}
		label(out, c.metrics.linesFor(d.Name, w-16, max(1, int((h-16)/nameLineHeight))), w/2, h/2, "600", ink, false)
	case nodeSfcActionTable:
		fmt.Fprintf(out, `<rect width="%g" height="%g" stroke="%s" stroke-width="2" fill="none"/>`, w, h, stroke)
		for i, row := range d.ActionRows {
			y := float64(30 * i)
			fmt.Fprintf(out, `<rect y="%g" width="%g" height="30" fill="%s" stroke="%s" stroke-width="2"/>`, y, w, paint(row.FillColor, "#ffffff"), paint(row.StrokeColor, stroke))
			color := paint(row.TextColor, "#000000")
			out.text(row.Identifier, 15, y+15, 14, "normal", "middle", color)
			out.text(row.Name, 40, y+15, 14, "normal", "start", color)
		}
		fmt.Fprintf(out, `<line x1="30" y1="0" x2="30" y2="%g" stroke="%s" stroke-width="2"/>`, h, stroke)
	case nodeSfcTransitionBranch:
		fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="%g" fill="%s" stroke="%s" stroke-width="2"/>`, w/2, h/2, w/2, paint(d.FillColor, stroke), stroke)
		if d.ShowHint {
			out.text(d.Name, w/2, h+15, 16, "400", "middle", ink)
		}
	case nodeSfcJump:
		fmt.Fprintf(out, `<polyline points="8,6 8,26 28,16 8,6" fill="%s" stroke="%s" stroke-width="2" stroke-linejoin="miter"/>`, fill, stroke)
		out.text(d.Name, 36, h/2, 16, "600", "start", ink)
	}
}
