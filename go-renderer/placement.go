// Package diagram chooses candidate attachment sides from the relative positions of connected nodes.
package diagram

import (
	"cmp"
	"math"
	"slices"
)

type faceKey struct {
	id  string
	dir side
}
type seat struct {
	node, partner, id       string
	end                     int
	b, other                box
	dir                     side
	peer                    *seat
	pin                     *anchor
	assigned, four, slanted bool
	ratio                   float64
	rank                    int
	order, coord, lo, hi    float64
	fixed                   bool
}

func (b box) center() point { return point{b.x + b.w/2, b.y + b.h/2} }
func (b box) face(p point) side {
	c := b.center()
	if math.Abs(p.X-c.X)*b.h >= math.Abs(p.Y-c.Y)*b.w {
		if p.X >= c.X {
			return right
		}
		return left
	}
	if p.Y >= c.Y {
		return bottom
	}
	return top
}
func (b box) length(s side) float64 {
	if s.alongX() {
		return b.h
	}
	return b.w
}
func (s side) rank() int { return (int(s) + 1) % 4 }
func (b box) band(c box, s side) (float64, float64) {
	l, h := b.span(!s.alongX())
	a, d := c.span(!s.alongX())
	margin := min(minClear, .3*min(h-l, d-a))
	return max(l, a) + margin, min(h, d) - margin
}
func (b box) straight(c box, s side) bool { l, h := b.band(c, s); return l <= h }
func (b box) eligible(c box) bool         { return b.straight(c, right) || b.straight(c, bottom) }
func compareBox(a, b box) int {
	return cmp.Or(cmp.Compare(a.x, b.x), cmp.Compare(a.y, b.y), cmp.Compare(a.w, b.w), cmp.Compare(a.h, b.h))
}
func bends(a, b box, u, v side) int {
	forward := along(u, a.center(), b.center()) > 0
	backward := along(v, b.center(), a.center()) > 0
	if !forward || !backward {
		return 4 - btoi(forward) - btoi(backward)
	}
	if u == v.opposite() && a.straight(b, u) {
		return 0
	}
	if u.alongX() == v.alongX() {
		return 2
	}
	return 1
}
func hits(r route, walls []box) int {
	n := 0
	for _, b := range walls {
		for i := 1; i < len(r); i++ {
			if (segment{r[i-1], r[i]}).crossesBox(b.pad(-1)) {
				n++
				break
			}
		}
	}
	return n
}
func conflict(a, b route) (cross, overlap, crowd float64) {
	for i := 1; i < len(a); i++ {
		u := segment{a[i-1], a[i]}
		x := u.horizontal()
		l, h := u.span()
		at := u.from.axis(!x)
		for j := 1; j < len(b); j++ {
			v := segment{b[j-1], b[j]}
			p, q := v.span()
			if x == v.horizontal() {
				shared := max(0, min(h, q)-max(l, p))
				gap := math.Abs(at - v.from.axis(!x))
				if gap == 0 {
					overlap += shared
				} else if gap < minClear {
					crowd += shared
				}
			} else if line := v.from.axis(x); l < line && line < h && p < at && at < q {
				cross++
			}
		}
	}
	return
}

// Estimate how two candidate sides interact with existing edges before
// assigning exact endpoint coordinates. All ties are geometry ordered.
func approx(a, b box, u, v side, walls []box) route {
	p, q := a.port(u, .5), b.port(v, .5)
	x := u.alongX()
	if x != v.alongX() {
		if x {
			return route{p, {q.X, p.Y}, q}
		}
		return route{p, {p.X, q.Y}, q}
	}
	if p.axis(!x) == q.axis(!x) {
		return route{p, q}
	}
	start, end := p.axis(x), q.axis(x)
	if u == v {
		if u.sign() < 0 {
			start = min(start, end)
		} else {
			start = max(start, end)
		}
	}
	build := func(t float64) route {
		if x {
			return route{p, {t, p.Y}, {t, q.Y}, q}
		}
		return route{p, {p.X, t}, {q.X, t}, q}
	}
	best := build(start)
	score := hits(best, walls)
	if score == 0 {
		return best
	}
	candidates := []float64{start}
	if u != v {
		candidates = append(candidates, (start+end)/2)
	}
	for _, w := range walls {
		l, h := w.span(x)
		for _, c := range []float64{l - minClear, h + minClear} {
			if u == v && (c-start)*u.sign() >= 0 || u != v && c >= min(start, end) && c <= max(start, end) {
				candidates = append(candidates, c)
			}
		}
	}
	slices.Sort(candidates)
	gap := 0.
	for _, c := range slices.Compact(candidates) {
		r := build(c)
		n := hits(r, walls)
		delta := math.Abs(c - start)
		if n < score || n == score && delta < gap {
			best, score, gap = r, n, delta
		}
	}
	return best
}

type edgeJob struct {
	index    int
	e        edge
	a, b     seat
	tier     int
	straight bool
}

func jobOrder(a, b *edgeJob) int {
	return cmp.Or(cmp.Compare(btoi(b.straight), btoi(a.straight)), compareBox(a.a.b, b.a.b), compareBox(a.b.b, b.b.b), cmp.Compare(a.e.Source, b.e.Source), cmp.Compare(a.e.Target, b.e.Target), cmp.Compare(a.e.ID, b.e.ID))
}
func assignFaces(jobs []*edgeJob, boxes map[string]box, fixed []route, override map[int][2]side) {
	degrees := map[string]int{}
	used := map[faceKey]map[string]bool{}
	add := func(p *seat, s side) {
		p.dir = s
		p.assigned = true
		k := faceKey{p.node, s}
		if used[k] == nil {
			used[k] = map[string]bool{}
		}
		used[k][p.partner] = true
	}
	occ := func(p *seat, s side) float64 {
		m := used[faceKey{p.node, s}]
		return float64(len(m) - btoi(m[p.partner]))
	}
	list := slices.Clone(jobs)
	for _, j := range list {
		for _, p := range []*seat{&j.a, &j.b} {
			p.assigned = false
			if p.node != p.partner {
				degrees[p.node]++
			}
			if p.pin != nil {
				dir, _ := named(p.pin.Side)
				add(p, dir)
				p.ratio = p.pin.Ratio
			}
		}
	}
	slices.SortStableFunc(list, jobOrder)
	placed := slices.Clone(fixed)
	free := func(p *seat) bool { return p.pin == nil && degrees[p.node] > 1 }
	for _, j := range list {
		a, b := &j.a, &j.b
		if a.node == b.node || !free(a) && !free(b) {
			continue
		}
		var walls []box
		for k, o := range boxes {
			if k != a.node && k != b.node {
				walls = append(walls, o)
			}
		}
		var best []float64
		var leftSide, rightSide side
		var chosen route
		for _, u := range directions {
			for _, v := range directions {
				if a.pin != nil && u != a.dir || b.pin != nil && v != b.dir {
					continue
				}
				r := approx(a.b, b.b, u, v, walls)
				cost := float64(bends(a.b, b.b, u, v))
				for k, other := range placed {
					c, o, d := conflict(r, other)
					cost += crossingCost * c / bendPrice
					if k < len(fixed) {
						cost += (o*overlapRate + d*crowdRate) / bendPrice
					}
				}
				aim := math.Abs(along(u, a.b.center(), b.b.center()))
				aimB := math.Abs(along(v, b.b.center(), a.b.center()))
				oa, ob := occ(a, u), occ(b, v)
				fa, fb := oa*float64(btoi(a.four)), ob*float64(btoi(b.four))
				key := []float64{float64(hits(r, walls)), fa + fb, cost, -aim - aimB, oa + ob, -aim, float64(u.rank() + v.rank()), float64(u.rank())}
				if !free(b) {
					key = []float64{fa, cost, -aim, oa, float64(u.rank())}
				}
				if !free(a) {
					key = []float64{fb, cost, -aimB, ob, float64(v.rank())}
				}
				if best == nil || slices.Compare(key, best) < 0 {
					best, leftSide, rightSide, chosen = key, u, v, r
				}
			}
		}
		if free(a) {
			add(a, leftSide)
		}
		if free(b) {
			add(b, rightSide)
		}
		if free(a) && free(b) {
			placed = append(placed, chosen)
		}
	}
	groups := map[faceKey][]*seat{}
	for _, j := range jobs {
		if j.a.node == j.b.node {
			continue
		}
		for _, p := range []*seat{&j.a, &j.b} {
			if v, ok := override[j.index]; ok && p.pin == nil && v[p.end] >= 0 {
				p.dir = v[p.end]
				p.assigned = true
			}
			if !p.assigned || degrees[p.node] < 2 {
				p.assigned = false
				continue
			}
			k := faceKey{p.node, p.dir}
			groups[k] = append(groups[k], p)
		}
	}
	for _, group := range groups {
		distribute(group)
	}
}
