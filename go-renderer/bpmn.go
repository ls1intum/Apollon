// Package diagram draws BPMN activities, pools, events, gateways and data objects.
package diagram

import (
	"fmt"
	"math"
	"strings"
)

func drawBPMN(out *drawing, c node, b box, stroke, fill, ink string) {
	w, h, d := b.w, b.h, c.Data
	icon := func(key string, x, y, weight float64) {
		if symbol := bpmnSymbols[key]; symbol != "" {
			symbol = strings.ReplaceAll(strings.ReplaceAll(symbol, "@stroke", stroke), "@width", fmt.Sprint(weight))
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
	case nodeBpmnPool:
		fmt.Fprintf(out, `<rect width="%g" height="%g" stroke="%s" stroke-width="%g" fill="%s"/><line x1="40" y1="0" x2="40" y2="%g" stroke="%s" stroke-width="%g"/>`, w, h, stroke, nodeStroke, fill, h, stroke, nodeStroke)
		fmt.Fprintf(out, `<text x="20" y="%g" font-size="16px" font-weight="400" fill="%s" %s text-anchor="middle" transform="rotate(-90,20,%g)">%s</text>`, h/2+5.6, ink, font, h/2, esc(d.Name))
		out.textBounds(d.Name, 20, h/2, 16, "middle", "normal", -90)
		// The editor includes the unrotated local text box in the viewport.
		out.textBounds(d.Name, 20, h/2, 16, "middle", "normal", 0)
	case nodeBpmnStartEvent, nodeBpmnIntermediateEvent, nodeBpmnEndEvent:
		radius := math.Min(w, h) / 2
		circle := func(r, weight float64) {
			fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="%g" stroke-width="%g" stroke="%s" fill="%s"/>`, w/2, h/2, r, weight, stroke, fill)
		}
		if c.Type == nodeBpmnEndEvent {
			circle(radius, 2*nodeStroke)
		} else {
			circle(radius, nodeStroke)
		}
		if c.Type == nodeBpmnIntermediateEvent {
			circle(radius-3.5, nodeStroke)
		}
		icon(c.Type+"/"+d.EventType, w/2-10, h/2-10, iconStroke)
		caption()
	case nodeBpmnGateway:
		x, y, r := w/2, h/2, math.Min(w, h)/2
		fmt.Fprintf(out, `<polygon points="%g,%g %g,%g %g,%g %g,%g" stroke-width="%g" stroke="%s" fill="%s"/>`, x, y-r, x+r, y, x, y+r, x-r, y, nodeStroke, stroke, fill)
		if d.GatewayType == "" {
			d.GatewayType = "exclusive"
		}
		icon(c.Type+"/"+d.GatewayType, x-20, y-20, nodeStroke)
		caption()
	case nodeBpmnAnnotation:
		fill = paint(d.FillColor, "none")
		// The editor includes the chord midpoint plus the corner radius
		// when computing the annotation bracket's overflow.
		out.include(point{b.x - 5, b.y - 5})
		out.include(point{b.x - 5, b.y + h + 5})
		fmt.Fprintf(out, `<path d="M20,0 L10,0 A10 10 280 0 0 0 10 L0,%g A10 10 180 0 0 10 %g L20,%g" fill="%s" stroke-width="%g" stroke="%s"/><rect x="19" width="%g" height="%g" fill="%s"/>`, h-10, h, h, fill, nodeStroke, stroke, w-20, h, fill)
		c.metrics.rectLabel(d.Name, w-28, h-16, "bold").draw(out, (w+20)/2, h/2, ink, middleLabel)
	case nodeBpmnDataObject:
		fmt.Fprintf(out, `<path d="M0,0 L0,%g L%g,%g L%g,15 L%g,0 L%g,15 L%g,15 L%g,0 L0,0" stroke="%s" stroke-width="%g" fill="%s"/>`, h, w, h, w, w-15, w-15, w, w-15, stroke, nodeStroke, fill)
		caption()
	case nodeBpmnDataStore:
		fmt.Fprintf(out, `<path d="M0 10 L0 %g A%g 10 0 0 0 %g %g L%g 10 A%g 10 180 0 0 0 10" stroke="%s" stroke-width="%g" fill="%s"/>`, h-10, w/2, w, h-10, w, w/2, stroke, nodeStroke, fill)
		for _, y := range []int{30, 20, 10} {
			fmt.Fprintf(out, `<path d="M0 %d A%g 10 0 0 0 %g %d" stroke="%s" stroke-width="%g" fill="none"/>`, y, w/2, w, y, stroke, nodeStroke)
		}
		caption()
	default:
		extra := ""
		weight := nodeStroke
		space := 16.
		switch c.Type {
		case nodeBpmnCallActivity:
			weight = 3 * nodeStroke
		case nodeBpmnGroup:
			extra = ` stroke-dasharray="10"`
			fill = "none"
		case nodeBpmnSubprocess:
			space = 28
		case nodeBpmnTask:
			if d.TaskType != "" {
				space += 22
			}
			if d.Marker != "" {
				space += 12
			}
		}
		fmt.Fprintf(out, `<rect width="%g" height="%g" rx="10" ry="10" fill="%s" stroke="%s" stroke-width="%g"%s/>`, w, h, fill, stroke, weight, extra)
		switch c.Type {
		case nodeBpmnTransaction:
			fmt.Fprintf(out, `<rect x="3" y="3" width="%g" height="%g" rx="7" ry="7" fill="none" stroke="%s" stroke-width="%g"/>`, w-6, h-6, stroke, nodeStroke)
		case nodeBpmnSubprocess:
			// A nested transform can shift the stroke at fractional zoom.
			x, y := w/2, h-7
			fmt.Fprintf(out, `<rect x="%g" y="%g" width="14" height="14" fill="none" stroke="%s" stroke-width="%g"/><line x1="%g" y1="%g" x2="%g" y2="%g" stroke="%s" stroke-width="%g"/><line x1="%g" y1="%g" x2="%g" y2="%g" stroke="%s" stroke-width="%g"/>`, x-7, y-7, stroke, nodeStroke, x-4, y, x+4, y, stroke, nodeStroke, x, y-4, x, y+4, stroke, nodeStroke)
		case nodeBpmnTask:
			icon(c.Type+"/"+d.TaskType, 10, 10, iconStroke)
		}
		c.metrics.rectLabel(d.Name, w-16, h-space, "bold").draw(out, w/2, h/2, ink, middleLabel)
		if c.Type == nodeBpmnTask {
			icon("marker/"+d.Marker, w/2-7, h-16, iconStroke)
		}
	}
}
