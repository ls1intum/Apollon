// Package diagram routes self-loops around obstacles while retaining pinned attachment points.
package diagram

import (
	"errors"
	"math"
)

// Named handles in the editor have a one-pixel footprint. A free anchor is
// specified in model coordinates and must not receive the handle offset.
func loopPort(endpoint *seat, ps []port, handle string) (port, error) {
	if len(ps) == 1 {
		return ps[0], nil
	}
	if handle == "" {
		handle = "top-left"
	}
	s, err := named(handle)
	if err != nil {
		return port{}, err
	}
	p, err := endpoint.namedPoint(s, handle)
	return port{p, s, false}, err
}

func (s *scene) loop(t intent, neighbors []route) (route, error) {
	a, err := loopPort(t.src, t.starts, t.e.SourceHandle)
	if err != nil {
		return nil, err
	}
	z, err := loopPort(t.dst, t.ends, t.e.TargetHandle)
	if err != nil {
		return nil, err
	}
	if a.p == z.p {
		if a.fixed && z.fixed {
			return nil, errors.New("coincident pinned endpoints")
		}
		if !a.fixed && !z.fixed {
			u := move(a.p, a.side, loopStub)
			// Both handles coincide. The editor turns toward the lower
			// coordinate on the perpendicular axis before retracing the stub.
			turn := left
			if a.side.alongX() {
				turn = top
			}
			return route{a.p, u, move(u, turn, loopStub), u, z.p}, nil
		}
		if !a.fixed {
			a.p = t.src.attach(a.side, 1.0/3)
		}
		if !z.fixed {
			z.p = t.dst.attach(z.side, 2.0/3)
		}
	}
	const gap = loopStub
	walls := s.wallsBetween(t.e, a.p, z.p)
	path := loopPath(a, z, gap)
	if clearLoop(path, walls, neighbors) {
		return path, nil
	}
	terminalAt := func(p port) []terminal { return []terminal{{p.p, p.side, gap, 0, false}} }
	detour, err := joint(terminalAt(a), terminalAt(z), walls, neighbors)
	if err != nil {
		return nil, err
	}
	if len(detour) < 2 {
		return nil, errors.New("self-loop blocked by another node")
	}
	return detour, nil
}

func clearLoop(path route, walls []body, neighbors []route) bool {
	for i, seg := range path.segments() {
		for _, w := range walls {
			if w.soft {
				continue
			}
			b := w.box
			// The two endpoint stubs must touch their own body. Keep
			// interior lanes clear of its border and nearby obstacles.
			if i > 0 && i < len(path)-2 {
				b = b.pad(nodeClearance - snap)
			}
			if seg.crossesBox(b) {
				return false
			}
		}
	}
	return clearNeighbors(path, neighbors)
}

func loopPath(a, z port, gap float64) route {
	u, v := stub(a, gap), stub(z, gap)
	var path route
	switch {
	case a.side == z.side:
		// Share the farther lane. A named handle adds a pixel beyond the
		// model border, so the two snapped stubs can end on different lanes.
		sign := a.side.sign()
		outer := func(x, y float64) float64 { return sign * max(sign*x, sign*y) }
		if a.side.alongX() {
			u.X = outer(u.X, v.X)
			v.X = u.X
		} else {
			u.Y = outer(u.Y, v.Y)
			v.Y = u.Y
		}
		path = route{a.p, u, v, z.p}
	case a.side.alongX() != z.side.alongX():
		turn := point{v.X, u.Y}
		if a.side.alongX() {
			turn = point{u.X, v.Y}
		}
		path = route{a.p, u, turn, v, z.p}
	default:
		// Pins on the node border exclude its body from the wall list.
		// Named handles outside it can force a search around the node.
		if a.side.alongX() {
			y := loopLane(u.Y, v.Y)
			path = route{a.p, u, {u.X, y}, {v.X, y}, v, z.p}
		} else {
			x := loopLane(u.X, v.X)
			path = route{a.p, u, {x, u.Y}, {x, v.Y}, v, z.p}
		}
	}
	return path
}

func stub(p port, gap float64) point {
	q := move(p.p, p.side, gap)
	if p.fixed {
		return q
	}
	d := p.side
	coord := d.sign() * snap * math.Ceil(d.sign()*q.axis(d.alongX())/snap)
	if d.alongX() {
		q.X = coord
	} else {
		q.Y = coord
	}
	return q
}

// Choose the nearest grid lane clear of both end stubs, breaking ties
// towards the lower coordinate as in pushLanesClearOfStubs.
func loopLane(a, b float64) float64 {
	mid := midpoint(a, b)
	clear := func(t float64) bool { return math.Abs(t-a) >= loopStub && math.Abs(t-b) >= loopStub }
	if clear(mid) {
		return mid
	}
	best := math.Inf(1)
	for _, x := range []float64{a - loopStub, a + loopStub, b - loopStub, b + loopStub} {
		v := grid(x)
		if clear(v) && (math.Abs(v-mid) < math.Abs(best-mid) || math.Abs(v-mid) == math.Abs(best-mid) && v < best) {
			best = v
		}
	}
	if math.IsInf(best, 1) {
		return mid
	}
	return best
}
