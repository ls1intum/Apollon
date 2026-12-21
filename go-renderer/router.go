// Package diagram treats a pinned side and ratio as constraints when routing an orthogonal edge.
package diagram

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// All coordinates are diagram coordinates. An endpoint side points OUT of
// the node, even at the target. Manual anchors remain hard constraints.
type side int

const (
	right side = iota
	bottom
	left
	top
	clearance = 5 * snap
)

var normals = [4]point{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}

func (s side) alongX() bool { return s == right || s == left }
func (s side) sign() float64 {
	if s == left || s == top {
		return -1
	}
	return 1
}
func move(p point, s side, d float64) point { return point{p.X + d*normals[s].X, p.Y + d*normals[s].Y} }
func rounded(n float64) float64             { return math.Floor(n + .5) }
func (p point) round() point                { return point{rounded(p.X), rounded(p.Y)} }
func (p point) axis(x bool) float64 {
	if x {
		return p.X
	}
	return p.Y
}
func along(s side, a, b point) float64 { return s.sign() * (b.axis(s.alongX()) - a.axis(s.alongX())) }
func midpoint(a, b float64) float64    { return snap * rounded((a+b)/(2*snap)) }
func (b box) span(x bool) (float64, float64) {
	if x {
		return b.x, b.x + b.w
	}
	return b.y, b.y + b.h
}
func (b box) port(s side, ratio float64) point {
	if s.alongX() {
		x := b.x
		if s == right {
			x += b.w
		}
		return point{x, b.y + b.h*ratio}
	}
	y := b.y
	if s == bottom {
		y += b.h
	}
	return point{b.x + b.w*ratio, y}
}
func named(s string) (side, error) {
	switch strings.SplitN(s, "-", 2)[0] {
	case "left":
		return left, nil
	case "right":
		return right, nil
	case "top":
		return top, nil
	case "bottom":
		return bottom, nil
	}
	return 0, fmt.Errorf("unknown side %q", s)
}

type port struct {
	p     point
	side  side
	fixed bool
}

func (p *seat) ports() ([]port, error) {
	b, a := p.b, p.pin
	if a != nil {
		s, err := named(a.Side)
		if err != nil || strings.Contains(a.Side, "-") || a.Ratio < 0 || a.Ratio > 1 {
			return nil, errors.New("invalid anchor")
		}
		// Normalize the pin for placement as well as manual and loop routes.
		if p.four {
			p.pin = &anchor{a.Side, .5}
		}
		q := b.port(s, p.pin.Ratio)
		if p.slanted || p.four {
			q = p.attach(s, p.pin.Ratio)
		}
		return []port{{q, s, true}}, nil
	}
	ps := make([]port, 4)
	for i := range ps {
		ps[i] = port{b.port(side(i), .5), side(i), false}
	}
	return ps, nil
}

type segment struct{ from, to point }

func (s segment) horizontal() bool { return s.from.Y == s.to.Y }
func (s segment) span() (float64, float64) {
	x := s.horizontal()
	a, b := s.from.axis(x), s.to.axis(x)
	return min(a, b), max(a, b)
}
func (s segment) crossesBox(b box) bool {
	return min(s.from.X, s.to.X) < b.x+b.w && max(s.from.X, s.to.X) > b.x && min(s.from.Y, s.to.Y) < b.y+b.h && max(s.from.Y, s.to.Y) > b.y
}

type route []point

func (r route) segments() []segment {
	segs := make([]segment, len(r)-1)
	for i := range segs {
		segs[i] = segment{r[i], r[i+1]}
	}
	return segs
}
func simplify(path route) route {
	r := path[:0]
	for _, p := range path {
		if len(r) > 0 && p == r[len(r)-1] {
			continue
		}
		if len(r) > 1 {
			a, b := r[len(r)-2], r[len(r)-1]
			if (a.X == b.X && b.X == p.X) || (a.Y == b.Y && b.Y == p.Y) {
				r = r[:len(r)-1]
			}
		}
		r = append(r, p)
	}
	return r
}

type obstacle struct {
	id    string
	b     box
	frame bool
}
type router struct {
	obstacles []obstacle
}

func (g *router) clear(s segment, e edge) bool {
	for _, obs := range g.obstacles {
		// Container borders may be crossed by an edge to or from a child.
		if obs.frame || obs.id == e.Source || obs.id == e.Target {
			continue
		}
		if s.crossesBox(obs.b) {
			return false
		}
	}
	return true
}

type intent struct {
	e            edge
	src, dst     *seat
	starts, ends []port
}

// Preserve authored bends while both ends can still leave their pins outwards.
func manual(t intent) (route, error) {
	// The converter emits this flag on both manual and generated
	// legacy routes. In either case the old endpoints are stale.
	legacy := t.e.Data.IsManuallyLayouted != nil
	path, err := manualPoints(t.e.Data.Points, legacy)
	if err != nil {
		return nil, err
	}
	last := len(path) - 1
	src, err := manualPort(t.src, t.starts, t.e.SourceHandle, path[0], legacy)
	if err != nil {
		return nil, err
	}
	dst, err := manualPort(t.dst, t.ends, t.e.TargetHandle, path[last], legacy)
	if err != nil {
		return nil, err
	}
	if socket(t.e.Type) {
		dst.p = move(dst.p, dst.side, 4)
	}
	moveManualLeg(path, 0, 1, src)
	moveManualLeg(path, last, -1, dst)
	p, q, start, end := src.p, dst.p, src.side, dst.side
	if legacy {
		if len(path) == 4 || len(path) == 2 {
			if r := migratedLane(t.e.Data.Points, p, q, start, end); validManual(r, start, end) {
				return r, nil
			}
		}
		if len(path) > 4 && start.alongX() != end.alongX() && socket(t.e.Type) {
			alignSocketLane(path, dst)
		}
	}
	if len(path) > 3 {
		path = simplify(path)
		// With separate lanes, moving one bend does not overwrite the
		// other pin's approach. Keep the remaining user-placed bends.
		if len(path) >= 5 {
			repairManualLeg(path, 0, 1, start)
			repairManualLeg(path, len(path)-1, -1, end)
			path = simplify(path)
		}
		// A lane can collapse onto a neighbor during reprojection. Check
		// the final segments, including the shared lane of a four-point Z.
		if validManual(path, start, end) {
			return path, nil
		}
	}
	path = simplify(shortManual(p, q, start, end))
	if !validManual(path, start, end) {
		return nil, errors.New("incompatible manual endpoints")
	}
	return path, nil
}

func manualPoints(points []point, legacy bool) (route, error) {
	if len(points) < 2 || len(points) > 512 {
		return nil, errors.New("invalid manual point count")
	}
	for i, p := range points {
		if math.Abs(p.X) > 1e6 || math.Abs(p.Y) > 1e6 {
			return nil, errors.New("manual point outside bounds")
		}
		if !legacy && i > 0 && points[i-1].X != p.X && points[i-1].Y != p.Y {
			return nil, errors.New("manual segment is diagonal")
		}
	}
	return slices.Clone(points), nil
}

func manualPort(endpoint *seat, ends []port, handle string, old point, legacy bool) (port, error) {
	b := endpoint.b
	fixed := len(ends) == 1
	var s side
	var p point
	if fixed {
		s, p = ends[0].side, ends[0].p
	} else {
		var err error
		s, err = named(handle)
		if err != nil {
			return port{}, err
		}
		if legacy {
			p, err = handlePoint(b, s, handle, false)
			if err != nil {
				return port{}, err
			}
			if endpoint.slanted && s.alongX() {
				// The I/O parallelogram is inset 10px at mid-height.
				p = move(b.port(s, .5), s, 1-10)
			}
			p = p.round()
		} else {
			p = move(b.port(s, .5), s, 1)
			if s.alongX() {
				p.Y = old.Y
			} else {
				p.X = old.X
			}
		}
	}
	lo, hi := b.span(!s.alongX())
	if at := p.axis(!s.alongX()); at < lo || at > hi {
		return port{}, errors.New("manual endpoint outside node side")
	}
	if !legacy && !fixed {
		p = endpoint.outline(s, p)
	}
	return port{p, s, fixed}, nil
}

// Move the first lane with its handle when the old stub was short.
// A straight segment or a single elbow has no independently movable lane.
func moveManualLeg(path route, i, step int, end port) {
	old := path[i]
	path[i] = end.p
	if len(path) <= 3 {
		return
	}
	j := i + step
	if !end.fixed && dist(old, path[j]) <= loopStub {
		if end.side.alongX() {
			dx := end.p.X - old.X
			path[j].X += dx
			path[j+step].X += dx
		} else {
			dy := end.p.Y - old.Y
			path[j].Y += dy
			path[j+step].Y += dy
		}
	}
	if end.side.alongX() {
		path[j].Y = end.p.Y
	} else {
		path[j].X = end.p.X
	}
}

// A lane within a pixel of the router's 30px stub follows the grid.
// A separately dragged lane stays absolute.
func alignSocketLane(path route, dst port) {
	last := len(path) - 1
	axis := dst.side.alongX()
	lane := path[last-1].axis(axis)
	safe := grid(move(dst.p, dst.side, loopStub).axis(axis))
	if math.Abs(rounded(lane)-safe) <= 1 {
		lane = safe
	}
	if axis {
		path[last-1].X, path[last-2].X = lane, lane
	} else {
		path[last-1].Y, path[last-2].Y = lane, lane
	}
}

func repairManualLeg(path route, i, step int, dir side) {
	if along(dir, path[i], path[i+step]) > 0 {
		return
	}
	turn := move(path[i], dir, loopStub)
	path[i+step] = turn
	if dir.alongX() {
		path[i+2*step].X = turn.X
	} else {
		path[i+2*step].Y = turn.Y
	}
}

func validManual(path route, start, end side) bool {
	last := len(path) - 1
	if last < 1 || along(start, path[0], path[1]) <= 0 || along(end, path[last], path[last-1]) <= 0 {
		return false
	}
	for i := 1; i <= last; i++ {
		if path[i-1] == path[i] || (path[i-1].X != path[i].X && path[i-1].Y != path[i].Y) {
			return false
		}
	}
	return true
}

// Keep a straight segment or a simple elbow only if both terminal legs
// point outwards after the endpoints move.
func shortManual(p, q point, source, target side) route {
	horizontal := source.alongX()
	a, b := p.axis(horizontal), q.axis(horizontal)
	crossA, crossB := p.axis(!horizontal), q.axis(!horizontal)
	at := func(axis, cross float64) point {
		if horizontal {
			return point{axis, cross}
		}
		return point{cross, axis}
	}
	if horizontal != target.alongX() {
		if along(source, p, q) > 0 && along(target, q, p) > 0 {
			return route{p, at(b, crossA), q}
		}
		// An elbow would enter one of the nodes. Extend both legs first,
		// then join them using the other possible corner.
		// If a turn lands on the opposite pin's axis, retry both stubs
		// one grid step longer. Keep a returning lane clear of that pin.
		length := float64(loopStub)
		if along(source, p, q) == length || along(target, q, p) == length {
			length += snap
		}
		u := manualTurn(p, q, source, length)
		v := manualTurn(q, p, target, length)
		return route{p, u, at(u.axis(horizontal), v.axis(!horizontal)), v, q}
	}
	if source == target && crossA != crossB {
		sign := source.sign()
		lane := sign * (max(sign*a, sign*b) + loopStub)
		return route{p, at(lane, crossA), at(lane, crossB), q}
	}
	if gap := along(source, p, q); source != target && gap > 0 {
		if crossA == crossB {
			return route{p, q}
		}
		// Each stub needs at least one grid step before it can turn.
		if gap >= 2*snap {
			lane := clamp(midpoint(a, b), min(a, b)+snap, max(a, b)-snap)
			return route{p, at(lane, crossA), at(lane, crossB), q}
		}
	}
	// Reversed or overlapping stubs need a return lane.
	// Offset even aligned pins so simplification cannot fold the stubs away.
	u, v := move(p, source, loopStub), move(q, target, loopStub)
	lane := loopLane(crossA, crossB)
	return route{p, u, at(u.axis(horizontal), lane), at(v.axis(horizontal), lane), v, q}
}

// For perpendicular pins the next leg runs parallel to the opposite stub.
// Move it to the nearest side with clearance, keeping the turn outside p.
func manualTurn(p, q point, dir side, length float64) point {
	gap := along(dir, p, q)
	if math.Abs(length-gap) < loopStub {
		if gap > length && gap-loopStub >= snap {
			length = gap - loopStub
		} else {
			length = gap + loopStub
		}
	}
	return move(p, dir, length)
}

// Migrated models retain the previous route, including endpoints, even
// when the relationship was never dragged. Reproject a shared lane onto
// the new handles using the same router-stub test as the editor.
func migratedLane(old []point, p, q point, start, end side) route {
	axis := start.alongX()
	if axis != end.alongX() {
		return nil
	}
	a, b := p.axis(axis), q.axis(axis)
	lane := func(v float64) route {
		u, w := p, q
		if axis {
			u.X, w.X = v, v
		} else {
			u.Y, w.Y = v, v
		}
		return simplify(route{p, u, w, q})
	}
	if start == end {
		if len(old) == 4 {
			v := old[1].axis(axis)
			if math.Abs(v-old[0].axis(axis)) <= loopStub+1 {
				v += a - old[0].axis(axis)
			}
			return lane(v)
		}
		return nil
	}
	gap := along(start, p, q)
	if gap < 2*snap {
		return nil
	}
	center := func(l, r float64) float64 {
		stub := min(loopStub, math.Floor(math.Abs(l-r)/(2*snap))*snap)
		v := midpoint(l, r)
		if min(math.Abs(v-l), math.Abs(v-r)) < stub {
			return (l + r) / 2
		}
		return v
	}
	current := center(a, b)
	if len(old) == 2 {
		return lane(current)
	}
	x, y, v := old[0].axis(axis), old[3].axis(axis), old[1].axis(axis)
	previous := center(x, y)
	// When a saved point sits off the pixel grid, its old segment
	// cannot coincide with the router's horizontal/vertical stub.
	aligned := old[0].axis(!axis) == rounded(old[0].axis(!axis)) || old[3].axis(!axis) == rounded(old[3].axis(!axis))
	if aligned && math.Abs(v-previous) <= 1 || math.Abs(rounded(v)-rounded(current)) <= 1 {
		return lane(current)
	}
	for _, k := range []struct{ prev, now, sign float64 }{{x, a, start.sign()}, {y, b, end.sign()}} {
		offset := math.Abs(v - k.prev)
		if offset >= snap-1 && offset <= loopStub+1 {
			return lane(k.now + k.sign*clamp(offset, snap, gap-snap))
		}
	}
	return lane(v)
}
