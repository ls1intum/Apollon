// Package diagram includes painted text in the SVG viewport.
package diagram

import (
	"bytes"
	"fmt"
	"math"
)

// Collect the extents at the drawing sites so positioning, wrapping and
// rotation are shared between the viewport calculation and the SVG.
type drawing struct {
	bytes.Buffer
	metrics                *typography
	regions                *recorder // nil unless the caller asked for regions
	underlines             []underline
	snapText               bool
	obstacles              []box
	origin                 point
	minX, minY, maxX, maxY float64
}

func (out *drawing) include(p point) {
	out.minX = min(out.minX, p.X)
	out.maxX = max(out.maxX, p.X)
	out.minY = min(out.minY, p.Y)
	out.maxY = max(out.maxY, p.Y)
}

// x and y denote the centre of the text line before rotation. The SVG
// baseline sits 0.35 em below this centre. Inter uses a 20px box at 16px.
func (out *drawing) textBounds(value string, x, y, size float64, align, style string, angle float64) {
	value = svgText(value)
	if value == "" {
		return
	}
	left, right := out.metrics.inkBounds(value, style, size)
	if align != "middle" {
		shift := svgAdvance(out.metrics.width(value, style)*size/fontSize) / 2
		if align == "end" {
			shift = -shift
		}
		left += shift
		right += shift
	}
	out.includeTextBox(x, y, left, right, size, angle)
}

func (out *drawing) includeTextBox(x, y, left, right, size, angle float64) {
	// Chromium rounds the face metrics independently before centering.
	halfHeight := (math.Round(interAscentEm*size) + math.Round(interDescentEm*size)) / 2
	sine, cosine := math.Sincos(angle * math.Pi / 180)
	for _, dx := range []float64{left, right} {
		for _, dy := range []float64{-halfHeight, halfHeight} {
			p := point{out.origin.X + x + dx*cosine - dy*sine, out.origin.Y + y + dx*sine + dy*cosine}
			if out.snapText {
				p = point{grid(p.X), grid(p.Y)}
			}
			out.include(p)
		}
	}
}

// The editor measures underlines after the outer SVG has a viewport.
// Defer only these lines so the viewBox is known without a second layout.
type underline struct {
	at    int
	x, y  float64
	label labelLayout
	ink   string
}

// exportUtils replaces a decorated <text> with a single line at the bottom
// of its getBBox(), spanning the combined ink of all positioned tspans.
func (out *drawing) underlineName(label labelLayout, x, firstY float64, ink string) {
	last := len(label.lines) - 1
	for last >= 0 && svgText(label.lines[last].text) == "" {
		last--
	}
	if last < 0 {
		return
	}
	baseline := firstY + float64(last*nameLineHeight) + nameBaselineShift
	out.underlines = append(out.underlines, underline{out.Len(), x, baseline + math.Round(interDescentEm*fontSize), label, ink})
}

func (line underline) bounds(m *typography, size float64) (float64, float64) {
	label := line.label
	if size != fontSize {
		// A fractional viewport changes the measured font size, but does
		// not reflow the spans already laid out by the editor.
		rows := make([]string, len(label.lines))
		for i, row := range label.lines {
			rows[i] = row.text
		}
		label = m.measureLabelAt(rows, label.weight, size)
	}
	var left, right float64
	for _, row := range label.lines {
		left, right = min(left, row.left), max(right, row.right)
	}
	return left, right
}

func (out *drawing) writeBody(dst *bytes.Buffer, w, h float64) {
	// CSS sizes are quantized to 1/64px. SVG uses the smaller scale
	// on both axes, then the font backend quantizes the scaled em.
	scale := min(math.Floor(w*64)/(64*w), math.Floor(h*64)/(64*h))
	units := 100.
	if out.metrics.pixelAlignedInk {
		units = 64
	}
	size := math.Floor(fontSize*scale*units) / units
	from := 0
	for _, line := range out.underlines {
		dst.Write(out.Bytes()[from:line.at])
		from = line.at
		left, right := line.bounds(out.metrics, size)
		fmt.Fprintf(dst, `<line x1="%g" x2="%g" y1="%g" y2="%g" stroke="%s" stroke-width="1.2"/>`, line.x+left/scale, line.x+right/scale, line.y, line.y, line.ink)
	}
	dst.Write(out.Bytes()[from:])
}

// Use the visible bounds for clipping and the actual shape for label collisions.
func (out *drawing) includeNodes(nodes []node, boxes map[string]box) {
	out.obstacles = make([]box, 0, len(nodes))
	for _, n := range nodes {
		b := boxes[n.ID]
		if !frame(n.Type) {
			out.obstacles = append(out.obstacles, b)
		}
		if extent := nodeDefinitions[n.Type].extent; extent != nil {
			b = extent(n, b)
		}
		out.include(point{b.x, b.y})
		out.include(point{b.x + b.w, b.y + b.h})
	}
}

func markingExtent(n node, b box) box {
	if n.Data.IsInitialMarking {
		return box{b.x - 50, b.y - 50, b.w + 50, b.h + 50}
	}
	return b
}

func petriExtent(n node, b box) box {
	b.h += 25
	if capacity := n.capacity(); capacity != "" {
		_, right := n.metrics.centeredBounds(capacity, "normal")
		b = box{b.x, b.y - 18, b.w + 8 + right, b.h + 18}
	}
	return b
}

// The bracket arcs extend 5px beyond the left, top and bottom.
// The backing rectangle starts at x=19 and spans width-20.
func annotationExtent(_ node, b box) box {
	return box{b.x - 5, b.y - 5, 5 + max(20, b.w-1), b.h + 10}
}

func titleExtent(_ node, b box) box { return box{b.x + 5, b.y + 5, b.w - 10, b.h - 10} }

// The actor's fixed stick figure and its fitted caption contribute
// separately. The caption adds its painted rows during label drawing.
func actorExtent(_ node, b box) box {
	return box{b.x + max(0, (b.w-90)/2) + 15, b.y + 10, 60, 100}
}

func (out *drawing) includeRoutes(edges []edge, routes []route) error {
	for i, r := range routes {
		if len(r) < 2 {
			return fmt.Errorf("collapsed route %q", edges[i].ID)
		}
		// A short final leg can leave its arrowhead outside the node and
		// bend extents. Include the same painted points as the editor.
		expand := func(p point) {
			out.include(point{p.X - edgeStroke/2, p.Y - edgeStroke/2})
			out.include(point{p.X + edgeStroke/2, p.Y + edgeStroke/2})
		}
		for _, p := range r[1 : len(r)-1] {
			expand(p)
		}
		last := len(r) - 1
		for _, p := range markerPoints(edgeDefinitions[edges[i].Type], segment{r[last-1], r[last]}) {
			expand(p)
		}
	}
	return nil
}
