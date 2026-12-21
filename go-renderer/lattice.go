// Package diagram builds routing lanes from obstacle margins, grid lines and exact endpoint coordinates.
package diagram

import (
	"cmp"
	"math"
	"slices"
)

// Static-export counterpart of Apollon's orthogonalRouter. A lattice line is
// either an exact endpoint coordinate or a grid-aligned opportunity to turn.
const bendPrice = bendCells * snap

var directions = [...]side{top, right, bottom, left}

func (s side) opposite() side       { return (s + 2) % 4 }
func dist(a, b point) float64       { return math.Abs(a.X-b.X) + math.Abs(a.Y-b.Y) }
func grid(v float64) float64        { return snap * rounded(v/snap) }
func clamp(v, l, h float64) float64 { return max(l, min(h, v)) }

type terminal struct {
	p            point
	dir          side
	length, cost float64
	force        bool
}

func (a terminal) exit() point { return move(a.p, a.dir, a.length) }
func (a terminal) faces(b terminal) bool {
	return a.dir == b.dir.opposite() && a.p.axis(!a.dir.alongX()) == b.p.axis(!a.dir.alongX()) && along(a.dir, a.p, b.p) > 0
}

func compareEnds(a, b terminal) int {
	// The editor orders same-point candidates by the string value of Position.
	names := [4]string{"right", "bottom", "left", "top"}
	return cmp.Or(cmp.Compare(a.p.X, b.p.X), cmp.Compare(a.p.Y, b.p.Y), cmp.Compare(names[a.dir], names[b.dir]), cmp.Compare(a.length, b.length), cmp.Compare(a.cost, b.cost), cmp.Compare(btoi(a.force), btoi(b.force)))
}
func btoi(x bool) int {
	if x {
		return 1
	}
	return 0
}

type body struct {
	box
	soft  bool
	outer string
}
type link struct {
	segment
	first, last bool
}
type field struct {
	walls  []body
	nearby []link
}

func (b box) contains(p point) bool {
	return p.X >= b.x && p.X <= b.x+b.w && p.Y >= b.y && p.Y <= b.y+b.h
}
func (b box) expand(c box) box {
	x, y := min(b.x, c.x), min(b.y, c.y)
	return box{x, y, max(b.x+b.w, c.x+c.w) - x, max(b.y+b.h, c.y+c.h) - y}
}
func (b box) pad(d float64) box { return box{b.x - d, b.y - d, b.w + 2*d, b.h + 2*d} }
func (b box) intersects(c box) bool {
	return b.x < c.x+c.w && c.x < b.x+b.w && b.y < c.y+c.h && c.y < b.y+b.h
}
func (b box) clip(p point) point { return point{clamp(p.X, b.x, b.x+b.w), clamp(p.Y, b.y, b.y+b.h)} }
func clipRoutes(all []route, b box) []link {
	var links []link
	for _, r := range all {
		for i := 1; i < len(r); i++ {
			a, q := r[i-1], r[i]
			if max(a.X, q.X) < b.x || min(a.X, q.X) > b.x+b.w || max(a.Y, q.Y) < b.y || min(a.Y, q.Y) > b.y+b.h {
				continue
			}
			links = append(links, link{segment{b.clip(a), b.clip(q)}, i == 1 && b.contains(a), i == len(r)-1 && b.contains(q)})
		}
	}
	return links
}

func lanes(x bool, ends []terminal, walls []body, links []link) []float64 {
	v := make([]float64, 0, 3*len(ends)+4*len(walls)+3*len(links)+10)
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, e := range ends {
		a, b := e.p.axis(x), e.exit().axis(x)
		lo = min(lo, a, b)
		hi = max(hi, a, b)
		v = append(v, a, b, move(e.p, e.dir, snap).axis(x))
	}
	outerLo, outerHi := lo, hi
	for _, o := range walls {
		a, b := o.span(x)
		if o.outer == "escape" {
			outerLo = min(outerLo, a)
			outerHi = max(outerHi, b)
		}
		if o.outer != "" {
			continue
		}
		lo = min(lo, a)
		hi = max(hi, b)
		v = append(v, grid(a), grid(b), grid(a-nodeClearance), grid(b+nodeClearance))
		l, h := o.span(!x)
		for _, p := range walls {
			if p.outer != "" {
				continue
			}
			c, _ := p.span(x)
			if c <= b || c-b >= 4*nodeClearance {
				continue
			}
			d, e := p.span(!x)
			if min(h, e) < max(l, d) {
				continue
			}
			mid := (b + c) / (2 * snap)
			v = append(v, snap*math.Floor(mid), snap*math.Ceil(mid))
		}
	}
	v = append(v, lo-4*snap, hi+4*snap)
	if outerLo < lo {
		for s := snap * math.Floor((outerLo-nodeClearance)/snap); s >= outerLo-corridorPad+nodeClearance; s -= snap {
			v = append(v, s)
		}
	}
	if outerHi > hi {
		for s := snap * math.Ceil((outerHi+nodeClearance)/snap); s <= outerHi+corridorPad-nodeClearance; s += snap {
			v = append(v, s)
		}
	}
	escape := func(a, b float64) float64 {
		if a < b {
			return snap * math.Floor((a-minNodeClearance)/snap)
		}
		return snap * math.Ceil((a+minNodeClearance)/snap)
	}
	for _, l := range links {
		a, b := l.from.axis(x), l.to.axis(x)
		if a == b {
			v = append(v, escape(a, a+1), escape(a, a-1))
			continue
		}
		if l.first {
			v = append(v, escape(a, b))
		}
		if l.last {
			v = append(v, escape(b, a))
		}
		if math.Abs(a-b) >= 2*cornerDistance+snap {
			v = append(v, midpoint(a, b))
		}
	}
	slices.Sort(v)
	return slices.Compact(v)
}

// A step is priced only when reached. Negative prices mark blocked steps.
func (f field) price(a, b point) float64 {
	x := a.Y == b.Y
	start, end := a.axis(x), b.axis(x)
	lo, hi := min(start, end), max(start, end)
	at := a.axis(!x)
	low, high := math.Inf(1), math.Inf(1)
	touch := false
	length := hi - lo
	extra := 0.
	for _, o := range f.walls {
		l, h := o.span(x)
		near, far := o.span(!x)
		shared := min(h, hi) - max(lo, l)
		if shared > 0 && at > near && at < far {
			if !o.soft {
				return -1
			}
			extra += softRate * shared
		}
		if o.soft {
			continue
		}
		if shared == 0 && at >= near && at <= far {
			touch = true
		}
		if shared <= 0 {
			continue
		}
		if at <= near {
			high = min(high, near-at)
		} else {
			low = min(low, at-far)
		}
	}
	// Touching solids leave no lane along their shared border.
	if low == 0 && high == 0 {
		return -1
	}
	proximity := clearanceCost(low, high, length)
	if touch {
		proximity += hugRate * length
	}
	return length + extra + proximity + f.neighborPenalty(x, start, end, at)
}

// In a narrow channel the best possible clearance is half the available
// width. A small tie-break favors the middle of otherwise equal lanes.
func clearanceCost(low, high, length float64) float64 {
	nearest := min(low, high)
	proximity := 0.
	if !math.IsInf(nearest, 1) {
		room := min(nodeClearance, (low+high)/2)
		deficit := math.Ceil((room - nearest) / snap)
		if deficit > 0 {
			proximity += deficit * (float64(clearanceRate) / (nodeClearance / snap)) * length
		}
		if nearest == 0 || nearest < minNodeClearance && room >= minNodeClearance {
			proximity += hugRate * length
		}
		if low+high > 0 && low+high < 4*nodeClearance {
			proximity += channelTieBreak * (math.Abs(low-high) / (low + high)) * length
		}
	}
	return proximity
}

// Charge crossings on arrival so splitting a straight run at a grid
// intersection never counts the same crossing twice.
func (f field) neighborPenalty(x bool, start, end, at float64) float64 {
	lo, hi := min(start, end), max(start, end)
	penalty := 0.
	for _, s := range f.nearby {
		c, d := s.span()
		if s.horizontal() == x {
			shared := min(hi, d) - max(lo, c)
			if shared <= 0 {
				continue
			}
			gap := math.Abs(at - s.from.axis(!x))
			if gap == 0 {
				penalty += overlapRate * shared
			} else if gap < crowdCells*snap {
				penalty += crowdRate * shared
			}
		} else if c < at && at < d {
			pivot := s.from.axis(x)
			if (start < pivot && pivot <= end) || (start > pivot && pivot >= end) {
				penalty += crossingCost
				if min(at-c, d-at) < cornerDistance {
					penalty += cornerCost
				}
			}
		}
	}
	return penalty
}

func (f field) crowded(p point) bool {
	for _, l := range f.nearby {
		a, b := l.span()
		h := l.horizontal()
		at := p.axis(h)
		if max(a-at, at-b, 0)+math.Abs(p.axis(!h)-l.from.axis(!h)) < cornerDistance {
			return true
		}
	}
	return false
}
