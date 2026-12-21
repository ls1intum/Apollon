// Package diagram distributes competing endpoints along the available portion of each side.
package diagram

import (
	"cmp"
	"math"
	"slices"
)

const pitch = 3 * snap

func balanced(n int, length float64) []float64 {
	v := make([]float64, n)
	for k := 0; k < (n+1)/2; k++ {
		left := clamp(grid(length*float64(k+1)/float64(n+1)), 0, length)
		v[k] = left
		if n-1-k != k {
			v[n-1-k] = length - left
		}
	}
	return v
}
func coords(l, h float64, n int) []float64 {
	if n == 1 {
		return []float64{(l + h) / 2}
	}
	v := balanced(n, h-l)
	tight := n > 1 && v[1]-v[0] < pitch
	for k := range v {
		if tight {
			v[k] = (l + h + float64(2*k-n+1)*pitch) / 2
		} else {
			v[k] += l
		}
	}
	return v
}
func clockwise(s side) bool { return s == top || s == right }
func seatOrder(a, b *seat) int {
	return cmp.Or(compareBox(a.other, b.other), cmp.Compare(a.partner, b.partner), cmp.Compare(a.id, b.id), cmp.Compare(a.end, b.end))
}

// A band shared by facing nodes can be straight. Other seats are ordered
// around that band by the reach of their opposite endpoint. Authored ports
// reserve their exact coordinate throughout gap relaxation.
func distribute(group []*seat) {
	face := group[0]
	if face.four {
		for _, p := range group {
			if p.pin == nil {
				p.ratio = .5
			}
		}
		return
	}
	l, h := face.b.span(!face.dir.alongX())
	length := h - l
	margin := min(minNodeClearance, .3*length)
	lo, hi := l+margin, h-margin
	sets := orderPartners(group, length)
	seats := initialSeats(sets, face, l, h, margin)
	rebalance := len(sets) > 1 && !slices.ContainsFunc(seats, func(p *seat) bool { return !p.fixed })
	if rebalance {
		balanceBands(seats, lo, hi)
	}
	gap := availableGap(seats, lo, hi, rebalance)
	relaxSeats(seats, lo, hi, gap)
	for _, p := range seats {
		if p.pin == nil {
			p.ratio = (clamp(p.coord, lo, hi) - l) / length
		}
	}
}

func orderPartners(group []*seat, length float64) map[string][]*seat {
	s, b := group[0].dir, group[0].b
	half := max(1, length/2)
	sets := map[string][]*seat{}
	for _, p := range group {
		sets[p.partner] = append(sets[p.partner], p)
		x := math.Abs(along(s, b.center(), p.other.center()))
		y := p.other.center().axis(!s.alongX()) - b.center().axis(!s.alongX())
		p.order = y / half
		if math.Abs(y) >= half {
			p.order = math.Copysign(2-x/(x+300), y)
		}
	}
	return sets
}

// Straight pairs start in the overlap of their two sides. Flexible seats
// start in partner order across the full side, excluding corner margins.
func initialSeats(sets map[string][]*seat, face *seat, l, h, margin float64) []*seat {
	b, s := face.b, face.dir
	lo, hi := l+margin, h-margin
	var seats, flex []*seat
	set := func(p *seat, coord, minPos, maxPos float64, straight bool) {
		p.lo, p.hi, p.coord, p.fixed = minPos, maxPos, coord, straight
		if p.pin != nil {
			p.coord = l + p.pin.Ratio*(h-l)
			p.lo = p.coord
			p.hi = p.coord
			p.fixed = true
		}
		seats = append(seats, p)
	}
	for _, g := range sets {
		x := g[0]
		lower, upper := b.band(x.other, s)
		slices.SortStableFunc(g, func(a, b *seat) int { return cmp.Compare(a.id, b.id) })
		if lower <= upper && along(s, b.center(), x.other.center()) > 0 {
			positions := coords(lower, upper, len(g))
			for i, p := range g {
				set(p, positions[i], lower, upper, true)
			}
		} else {
			if len(g) > 1 && x.node > x.partner && x.peer.assigned && clockwise(s) == clockwise(x.peer.dir) {
				slices.Reverse(g)
			}
			for i, p := range g {
				p.rank = i
				flex = append(flex, p)
			}
		}
	}
	slices.SortStableFunc(flex, func(a, b *seat) int {
		return cmp.Or(cmp.Compare(a.order, b.order), cmp.Compare(a.rank, b.rank), seatOrder(a, b))
	})
	pos := coords(l, h, len(flex))
	for i, p := range flex {
		set(p, pos[i], lo, hi, false)
	}
	slices.SortStableFunc(seats, func(a, b *seat) int {
		return cmp.Or(cmp.Compare(a.order, b.order), cmp.Compare(a.coord, b.coord), seatOrder(a, b))
	})
	return seats
}

// With multiple partners confined to bands, equalize spacing only as far
// as every seat's individual band allows.
func balanceBands(seats []*seat, lo, hi float64) {
	n := len(seats)
	v := coords(lo, hi, n)
	gap := v[1] - v[0]
	for i, p := range seats {
		p.coord = clamp(v[i], p.lo, p.hi)
		for j, q := range seats[:i] {
			gap = min(gap, (p.hi-q.lo)/float64(i-j))
		}
	}
	gap = max(gap, 0)
	for range n {
		for i := 1; i < n; i++ {
			p := seats[i]
			p.coord = clamp(max(p.coord, seats[i-1].coord+gap), p.lo, p.hi)
		}
		for i := n - 2; i >= 0; i-- {
			p := seats[i]
			p.coord = clamp(min(p.coord, seats[i+1].coord-gap), p.lo, p.hi)
		}
	}
}

// Pins may be closer than the normal pitch. Limit the gap by the space
// between each pair of pins and between each pin and the two margins.
func availableGap(seats []*seat, lo, hi float64, rebalance bool) float64 {
	n := len(seats)
	gap := min(pitch, (hi-lo)/float64(max(n-1, 1)))
	for i, p := range seats {
		if rebalance && i > 0 {
			gap = min(gap, p.coord-seats[i-1].coord)
		}
		if p.pin == nil {
			p.coord = clamp(p.coord, lo, hi)
			continue
		}
		if i > 0 {
			gap = min(gap, (p.coord-lo)/float64(i))
		}
		if i < n-1 {
			gap = min(gap, (hi-p.coord)/float64(n-i-1))
		}
		for j, q := range seats[:i] {
			if q.pin != nil {
				gap = min(gap, (p.coord-q.coord)/float64(i-j))
			}
		}
	}
	return max(0, gap)
}

func relaxSeats(seats []*seat, lo, hi, gap float64) {
	n := len(seats)
	for i := 1; i < n; i++ {
		p := seats[i]
		if !p.fixed {
			p.coord = max(p.coord, seats[i-1].coord+gap)
		}
	}
	for i := n - 2; i >= 0; i-- {
		p := seats[i]
		if !p.fixed {
			p.coord = min(p.coord, seats[i+1].coord-gap)
		}
	}
	for range n {
		changed := false
		for i := 1; i < n; i++ {
			p := seats[i]
			if p.pin == nil && p.coord < seats[i-1].coord+gap {
				p.coord = min(hi, seats[i-1].coord+gap)
				changed = true
			}
		}
		for i := n - 2; i >= 0; i-- {
			p := seats[i]
			if p.pin == nil && p.coord > seats[i+1].coord-gap {
				p.coord = max(lo, seats[i+1].coord-gap)
				changed = true
			}
		}
		if !changed {
			break
		}
	}
}
