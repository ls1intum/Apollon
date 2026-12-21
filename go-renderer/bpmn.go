// Package diagram draws BPMN activities, pools, events, gateways and data objects.
package diagram

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// The v2/v3 importer can leave legacy lane records inside a BPMN pool.
// The editor paints only the pool. Remove only pool-owned metadata before
// layout so a lane can't become an invisible obstacle or edge endpoint.
func (d *diagram) removePoolMetadata() error {
	const lane = "bpmnswimlane"
	if !slices.ContainsFunc(d.Nodes, func(n node) bool { return n.Type == lane }) {
		return nil
	}
	kinds := make(map[string]string, len(d.Nodes))
	for _, n := range d.Nodes {
		if _, ok := kinds[n.ID]; ok || n.ID == "" {
			return fmt.Errorf("invalid BPMN node ID %q", n.ID)
		}
		kinds[n.ID] = n.Type
	}
	for _, n := range d.Nodes {
		if n.Type == lane && kinds[n.ParentID] != "bpmnPool" {
			return fmt.Errorf("invalid swimlane parent %q", n.ParentID)
		}
	}
	d.Nodes = slices.DeleteFunc(d.Nodes, func(n node) bool { return n.Type == lane })
	return nil
}

func drawBPMN(out *drawing, c node, b box, stroke, fill, ink string) {
	w, h, d := b.w, b.h, c.Data
	icon := func(key string, x, y float64) {
		if symbol := bpmnSymbols[key]; symbol != "" {
			symbol = strings.ReplaceAll(strings.ReplaceAll(symbol, "@stroke", stroke), "@fill", fill)
			fmt.Fprintf(out, `<g transform="translate(%g,%g)">%s</g>`, x, y, symbol)
		}
	}
	caption := func() {
		if d.Name == "" {
			return
		}
		// Hanging 14px labels use a 17px line box. The SVG export
		// rewrites the baseline after calculating the clip.
		left, right := c.metrics.boundsAt(d.Name, "normal", 14)
		out.include(point{b.x + w/2 + left, b.y + h + 7.203125})
		out.include(point{b.x + w/2 + right, b.y + h + 21.203125 + c.metrics.descent(d.Name, 14, 3)})
		fmt.Fprintf(out, `<text x="%g" y="%g" font-size="14px" font-weight="400" fill="%s" %s text-anchor="middle">%s</text>`, w/2, h+20.5, ink, font, esc(d.Name))
	}
	switch c.Type {
	case "bpmnPool":
		fmt.Fprintf(out, `<rect width="%g" height="%g" stroke="%s" stroke-width="2" fill="%s"/><line x1="40" y1="0" x2="40" y2="%g" stroke="%s" stroke-width="2"/>`, w, h, stroke, fill, h, stroke)
		fmt.Fprintf(out, `<text x="20" y="%g" font-size="16px" font-weight="400" fill="%s" %s text-anchor="middle" transform="rotate(-90,20,%g)">%s</text>`, h/2+5.6, ink, font, h/2, esc(d.Name))
		out.textBounds(d.Name, 20, h/2, 16, "middle", "normal", -90)
		// The editor includes the unrotated local text box in the viewport.
		out.textBounds(d.Name, 20, h/2, 16, "middle", "normal", 0)
	case "bpmnStartEvent", "bpmnIntermediateEvent", "bpmnEndEvent":
		radius := math.Min(w, h) / 2
		circle := func(r float64, weight int) {
			fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="%g" stroke-width="%d" stroke="%s" fill="%s"/>`, w/2, h/2, r, weight, stroke, fill)
		}
		if c.Type == "bpmnEndEvent" {
			circle(radius, 4)
		} else {
			circle(radius, 2)
		}
		if c.Type == "bpmnIntermediateEvent" {
			circle(radius-3.5, 2)
		}
		icon(c.Type+"/"+d.EventType, w/2-10, h/2-10)
		caption()
	case "bpmnGateway":
		x, y, r := w/2, h/2, math.Min(w, h)/2
		fmt.Fprintf(out, `<polygon points="%g,%g %g,%g %g,%g %g,%g" stroke-width="2" stroke="%s" fill="%s"/>`, x, y-r, x+r, y, x, y+r, x-r, y, stroke, fill)
		if d.GatewayType == "" {
			d.GatewayType = "exclusive"
		}
		icon(c.Type+"/"+d.GatewayType, x-20, y-20)
		caption()
	case "bpmnAnnotation":
		fill = paint(d.FillColor, "none")
		// The editor includes the chord midpoint plus the corner radius
		// when computing the annotation bracket's overflow.
		out.include(point{b.x - 5, b.y - 5})
		out.include(point{b.x - 5, b.y + h + 5})
		fmt.Fprintf(out, `<path d="M20,0 L10,0 A10 10 280 0 0 0 10 L0,%g A10 10 180 0 0 10 %g L20,%g" fill="%s" stroke-width="2" stroke="%s"/><rect x="19" width="%g" height="%g" fill="%s"/>`, h-10, h, h, fill, stroke, w-20, h, fill)
		label(out, c.metrics.linesFor(d.Name, w-28, max(1, int((h-16)/19))), (w+20)/2, h/2, "bold", ink, false)
	case "bpmnDataObject":
		fmt.Fprintf(out, `<path d="M0,0 L0,%g L%g,%g L%g,15 L%g,0 L%g,15 L%g,15 L%g,0 L0,0" stroke="%s" stroke-width="2" fill="%s"/>`, h, w, h, w, w-15, w-15, w, w-15, stroke, fill)
		caption()
	case "bpmnDataStore":
		fmt.Fprintf(out, `<path d="M0 10 L0 %g A%g 10 0 0 0 %g %g L%g 10 A%g 10 180 0 0 0 10" stroke="%s" stroke-width="2" fill="%s"/>`, h-10, w/2, w, h-10, w, w/2, stroke, fill)
		for _, y := range []int{30, 20, 10} {
			fmt.Fprintf(out, `<path d="M0 %d A%g 10 0 0 0 %g %d" stroke="%s" stroke-width="2" fill="none"/>`, y, w/2, w, y, stroke)
		}
		caption()
	default:
		extra := ""
		weight := 2
		space := 16.
		switch c.Type {
		case "bpmnCallActivity":
			weight = 6
		case "bpmnGroup":
			extra = ` stroke-dasharray="10"`
			fill = "none"
		case "bpmnSubprocess":
			space = 28
		case "bpmnTask":
			if d.TaskType != "" {
				space += 22
			}
			if d.Marker != "" {
				space += 12
			}
		}
		fmt.Fprintf(out, `<rect width="%g" height="%g" rx="10" ry="10" fill="%s" stroke="%s" stroke-width="%d"%s/>`, w, h, fill, stroke, weight, extra)
		switch c.Type {
		case "bpmnTransaction":
			fmt.Fprintf(out, `<rect x="3" y="3" width="%g" height="%g" rx="7" ry="7" fill="none" stroke="%s" stroke-width="2"/>`, w-6, h-6, stroke)
		case "bpmnSubprocess":
			// A nested transform can shift the stroke at fractional zoom.
			x, y := w/2, h-7
			fmt.Fprintf(out, `<rect x="%g" y="%g" width="14" height="14" fill="none" stroke="%s" stroke-width="2"/><line x1="%g" y1="%g" x2="%g" y2="%g" stroke="%s" stroke-width="2"/><line x1="%g" y1="%g" x2="%g" y2="%g" stroke="%s" stroke-width="2"/>`, x-7, y-7, stroke, x-4, y, x+4, y, stroke, x, y-4, x, y+4, stroke)
		case "bpmnTask":
			icon(c.Type+"/"+d.TaskType, 10, 10)
		}
		label(out, c.metrics.linesFor(d.Name, w-16, max(1, int((h-space)/19))), w/2, h/2, "bold", ink, false)
		if c.Type == "bpmnTask" {
			icon("marker/"+d.Marker, w/2-7, h-16)
		}
	}
}
