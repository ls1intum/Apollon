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
	margin := min(minNodeClearance, .3*min(h-l, d-a))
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

// A side proposal counts open crossings only. A complete route set
// also charges for a bend landing on another edge, as in scoreRoutePair.
// Taking the higher arrival count keeps this cost independent of order.
type crossingPolicy bool

const (
	openCrossings   crossingPolicy = false
	includeArrivals crossingPolicy = true
)

func conflict(a, b route) (float64, float64, float64) {
	return routeConflict(a, b, includeArrivals)
}

func routeConflict(a, b route, policy crossingPolicy) (cross, overlap, crowd float64) {
	var forward, reverse float64
	const clearance = crowdCells * snap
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
				} else if gap < clearance {
					crowd += shared * (clearance - gap) / clearance
				}
				continue
			}
			line := v.from.axis(x)
			if policy == openCrossings {
				if l < line && line < h && p < at && at < q {
					forward++
				}
				continue
			}
			if p < at && at < q && arrives(u.from.axis(x), u.to.axis(x), line) {
				forward++
			}
			if l < line && line < h && arrives(v.from.axis(!x), v.to.axis(!x), at) {
				reverse++
			}
		}
	}
	return max(forward, reverse), overlap, crowd
}

func arrives(from, to, line float64) bool {
	return from < line && line <= to || from > line && line >= to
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
		for _, c := range []float64{l - minNodeClearance, h + minNodeClearance} {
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

// Each side is occupied once per partner, even for parallel connectors.
// The first fixedCount paths are committed. Later ones are estimates.
type facePlan struct {
	degrees    map[string]int
	used       map[faceKey]map[string]bool
	placed     []route
	fixedCount int
}

func assignFaces(jobs []*edgeJob, boxes map[string]box, fixed []route, override map[int][2]side) {
	plan := facePlan{
		degrees:    map[string]int{},
		used:       map[faceKey]map[string]bool{},
		placed:     slices.Clone(fixed),
		fixedCount: len(fixed),
	}
	list := slices.Clone(jobs)
	for _, j := range list {
		for _, p := range []*seat{&j.a, &j.b} {
			p.assigned = false
			if p.node != p.partner {
				plan.degrees[p.node]++
			}
			if p.pin != nil {
				dir, _ := named(p.pin.Side)
				plan.reserve(p, dir)
				p.ratio = p.pin.Ratio
			}
		}
	}
	slices.SortStableFunc(list, jobOrder)
	for _, j := range list {
		plan.place(&j.a, &j.b, boxes)
	}
	plan.distributeFaces(jobs, override)
}

func (f *facePlan) reserve(p *seat, s side) {
	p.dir = s
	p.assigned = true
	k := faceKey{p.node, s}
	if f.used[k] == nil {
		f.used[k] = map[string]bool{}
	}
	f.used[k][p.partner] = true
}

func (f *facePlan) occupancy(p *seat, s side) float64 {
	m := f.used[faceKey{p.node, s}]
	return float64(len(m) - btoi(m[p.partner]))
}

func (f *facePlan) free(p *seat) bool {
	return p.pin == nil && f.degrees[p.node] > 1
}

func (f *facePlan) place(a, b *seat, boxes map[string]box) {
	if a.node == b.node || !f.free(a) && !f.free(b) {
		return
	}
	var walls []box
	for k, o := range boxes {
		if k != a.node && k != b.node {
			walls = append(walls, o)
		}
	}
	var best [8]float64
	var src, dst side
	var chosen route
	for _, u := range directions {
		for _, v := range directions {
			if a.pin != nil && u != a.dir || b.pin != nil && v != b.dir {
				continue
			}
			r := approx(a.b, b.b, u, v, walls)
			key := f.rank(a, b, u, v, r, walls)
			if chosen == nil || slices.Compare(key[:], best[:]) < 0 {
				best, src, dst, chosen = key, u, v, r
			}
		}
	}
	if f.free(a) {
		f.reserve(a, src)
	}
	if f.free(b) {
		f.reserve(b, dst)
	}
	if f.free(a) && f.free(b) {
		f.placed = append(f.placed, chosen)
	}
}

// Minimize hits and competition for four-way ports before comparing bends,
// crossings and alignment. With just one free end only its side is ranked.
func (f *facePlan) rank(a, b *seat, u, v side, r route, walls []box) [8]float64 {
	cost := float64(bends(a.b, b.b, u, v))
	for k, other := range f.placed {
		c, o, d := routeConflict(r, other, openCrossings)
		cost += crossingCost * c / bendPrice
		if k < f.fixedCount {
			cost += (o*overlapRate + d*crowdRate) / bendPrice
		}
	}
	aimA := math.Abs(along(u, a.b.center(), b.b.center()))
	aimB := math.Abs(along(v, b.b.center(), a.b.center()))
	oa, ob := f.occupancy(a, u), f.occupancy(b, v)
	fa, fb := oa*float64(btoi(a.four)), ob*float64(btoi(b.four))
	if !f.free(b) {
		return [8]float64{fa, cost, -aimA, oa, float64(u.rank())}
	}
	if !f.free(a) {
		return [8]float64{fb, cost, -aimB, ob, float64(v.rank())}
	}
	return [8]float64{
		float64(hits(r, walls)), fa + fb, cost, -aimA - aimB,
		oa + ob, -aimA, float64(u.rank() + v.rank()), float64(u.rank()),
	}
}

func (f *facePlan) distributeFaces(jobs []*edgeJob, override map[int][2]side) {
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
			if !p.assigned || f.degrees[p.node] < 2 {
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
