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
func (g *router) loop(t intent, index int) (route, error) {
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
			return route{a.p, u, move(u, (a.side+3)%4, loopStub), u, z.p}, nil
		}
		if !a.fixed {
			a.p = t.src.attach(a.side, 1.0/3)
		}
		if !z.fixed {
			z.p = t.dst.attach(z.side, 2.0/3)
		}
	}
	gap := float64(loopStub + index*nodeClearance)
	u, v := stub(a, gap), stub(z, gap)
	var path route
	switch {
	case a.side == z.side:
		path = route{a.p, u, v, z.p}
	case a.side.alongX() != z.side.alongX():
		turn := point{v.X, u.Y}
		if a.side.alongX() {
			turn = point{u.X, v.Y}
		}
		path = route{a.p, u, turn, v, z.p}
	default:
		// In the editor a self-edge treats its own body as an endpoint,
		// not an unrelated obstacle. Preserve its snapped middle lane even
		// when the lane passes through the originating node.
		if a.side.alongX() {
			y := loopLane(u.Y, v.Y)
			path = route{a.p, u, {u.X, y}, {v.X, y}, v, z.p}
		} else {
			x := loopLane(u.X, v.X)
			path = route{a.p, u, {x, u.Y}, {x, v.Y}, v, z.p}
		}
	}
	for _, seg := range path.segments() {
		if g.clear(seg, t.e) {
			continue
		}
		// Search around obstructing nodes without releasing either pinned end.
		var walls []body
		for _, o := range g.obstacles {
			if !o.frame {
				walls = append(walls, body{o.b, false, ""})
			}
		}
		terminalAt := func(p port) []terminal { return []terminal{{p.p, p.side, gap, 0, false}} }
		detour, _ := joint(terminalAt(a), terminalAt(z), walls, nil)
		if len(detour) < 2 {
			return nil, errors.New("self-loop blocked by another node")
		}
		return detour, nil
	}
	return path, nil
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
