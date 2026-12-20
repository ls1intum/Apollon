// Package diagram stacks communication messages on the longest connector segment.
package diagram

import (
	"fmt"
	"math"
)

func messageHost(path route) segment {
	minX, minY, maxX, maxY := path[0].X, path[0].Y, path[0].X, path[0].Y
	for _, p := range path {
		minX, minY = min(minX, p.X), min(minY, p.Y)
		maxX, maxY = max(maxX, p.X), max(maxY, p.Y)
	}
	var best segment
	longest, closest := -1., math.Inf(1)
	for _, s := range path.segments() {
		length := dist(s.from, s.to)
		distance := math.Abs(s.from.X+s.to.X-minX-maxX) + math.Abs(s.from.Y+s.to.Y-minY-maxY)
		if length > longest || length == longest && distance < closest {
			best, longest, closest = s, length, distance
		}
	}
	return best
}

func drawMessages(out *drawing, path route, messages []message, ink string) {
	if len(messages) == 0 {
		return
	}
	// The editor measures message labels in screen space, then converts
	// their corners to flow coordinates with grid snapping enabled.
	out.snapText = true
	defer func() { out.snapText = false }()
	seg := messageHost(path)
	center := point{(seg.from.X + seg.to.X) / 2, (seg.from.Y + seg.to.Y) / 2}.round()
	for _, direction := range []string{"target", "source"} {
		sign := -1.
		if direction == "source" {
			sign = 1
		}
		n := 0.
		for _, msg := range messages {
			if msg.Direction != direction {
				continue
			}
			var x, y, tx, ty, rotation float64
			align := "middle"
			if seg.horizontal() {
				x, y = center.X, center.Y+sign*(16+22*n)
				tx, ty = x, y+sign*20
				if (seg.from.X < seg.to.X) == (sign > 0) {
					rotation = 180
				}
			} else {
				x, y = center.X-sign*16, center.Y+22*n
				tx, ty = x-sign*12, y
				align = "start"
				if sign > 0 {
					align = "end"
				}
				rotation = 90
				if (seg.from.Y < seg.to.Y) == (sign > 0) {
					rotation = -90
				}
			}
			if n == 0 {
				fmt.Fprintf(out, `<g transform="translate(%g,%g) rotate(%g,8,8)"><g transform="scale(0.6666666666666666)" fill="none" stroke="%s" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12h20"/><path d="m17 5 5 7-5 7"/></g></g>`, x-8, y-8, rotation, ink)
			}
			out.text(msg.Text, tx, ty, 14, "400", align, ink)
			n++
		}
	}
}
