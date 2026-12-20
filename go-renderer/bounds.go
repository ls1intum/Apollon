// Package diagram includes painted text in the SVG viewport.
package diagram

import (
	"bytes"
	"math"
)

// Collect the extents at the drawing sites so positioning, wrapping and
// rotation are shared between the viewport calculation and the SVG.
type drawing struct {
	bytes.Buffer
	metrics                *typography
	snapText               bool
	boxes                  map[string]box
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
	if value == "" {
		return
	}
	left, right := out.metrics.boundsAt(value, style, size)
	if align != "middle" {
		shift := math.Ceil(out.metrics.width(value, style)*64*size/fontSize) / 128
		if align == "end" {
			shift = -shift
		}
		left += shift
		right += shift
	}
	scale := size / fontSize
	sine, cosine := math.Sincos(angle * math.Pi / 180)
	ascent, descent := 10*scale, 10*scale
	if size == 14 {
		ascent, descent = 9, 8
	}
	for _, dx := range []float64{left, right} {
		for _, dy := range []float64{-ascent, descent} {
			p := point{out.origin.X + x + dx*cosine - dy*sine, out.origin.Y + y + dx*sine + dy*cosine}
			if out.snapText {
				p = point{grid(p.X), grid(p.Y)}
			}
			out.include(p)
		}
	}
}
