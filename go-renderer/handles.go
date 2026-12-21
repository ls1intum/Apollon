// Package diagram maps clockwise handle IDs to the visible slots on a node's outline.
package diagram

import (
	"fmt"
	"math"
)

// The first named browser handle is top-left. The outside edge of each
// handle extends one pixel past its centre in the direction of the normal.
func handlePoint(b box, s side, handle string, oval bool) (point, error) {
	if handle == "" {
		handle = "top-left"
	}
	slot, ok := handleSlots[handle]
	if !ok || oval && slot%2 != 0 {
		return point{}, fmt.Errorf("unavailable handle %q", handle)
	}
	if oval {
		// Five handles per quadrant. The editor insets the right and
		// bottom edges by half a pixel before positioning the handles.
		angle := float64((int(s)*5+slot/2-2+20)%20) * math.Pi / 10
		rx, ry := b.w/2-.25, b.h/2-.25
		p := point{b.x + rx*(1+math.Cos(angle)), b.y + ry*(1+math.Sin(angle))}
		return move(p, s, 1), nil
	}
	if s == bottom || s == left {
		slot = 8 - slot
	}
	length := b.length(s)
	p := b.port(s, handleOffset(length, slot)/length)
	return move(p, s, 1), nil
}

func handleGrid(v float64) float64 { return handleSnap * rounded(v/handleSnap) }

// The editor displays five, three or one arc per axis. The other IDs
// still resolve to a snapped midpoint or to the nearest visible arc.
func handleOffset(length float64, slot int) float64 {
	var ideal, pos [5]float64
	fits := true
	startRatio, endRatio := .2, .8
	for i := range ideal {
		ideal[i] = length * (startRatio + (endRatio-startRatio)*float64(i)/4)
		pos[i] = handleGrid(ideal[i])
		if i > 0 && pos[i]-pos[i-1] < arcLength {
			fits = false
		}
	}
	if fits {
		if slot%2 == 0 {
			return pos[slot/2]
		}
		return handleGrid((pos[slot/2] + pos[slot/2+1]) / 2)
	}

	// Only short axes reach this search. Choose the most evenly
	// spaced grid points closest to the ideal five positions.
	best := math.Inf(1)
	units := int(length / handleSnap)
	for step := 1; step*4 <= units; step++ {
		for start := 0; start+4*step <= units; start++ {
			score := 0.
			for i, want := range ideal {
				d := float64((start+step*i)*handleSnap) - want
				score += d * d
			}
			score -= float64(step) * .001
			if score < best {
				best = score
				for i := range pos {
					pos[i] = float64((start + step*i) * handleSnap)
				}
			}
		}
	}
	if math.IsInf(best, 1) || pos[2]-pos[0] < arcLength {
		return min(length, handleGrid(length/2))
	}
	return [9]float64{pos[0], pos[0], pos[1], pos[2], pos[2], pos[2], pos[3], pos[4], pos[4]}[slot]
}
