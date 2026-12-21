// Package diagram plans manual, pinned and automatic routes in a deterministic order.
package diagram

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
)

type scene struct {
	d     diagram
	nodes map[string]node
	boxes map[string]box
	jobs  []*edgeJob
	paths []route
}

func prepare(d diagram, boxes map[string]box) (*scene, error) {
	sc := &scene{d, make(map[string]node), boxes, nil, make([]route, len(d.Edges))}
	for _, n := range d.Nodes {
		sc.nodes[n.ID] = n
	}
	for i, e := range d.Edges {
		a, b := boxes[e.Source], boxes[e.Target]
		u, v := sc.nodes[e.Source].Type, sc.nodes[e.Target].Type
		src, dst := a.surface(u), b.surface(v)
		j := &edgeJob{index: i, e: e, straight: a.eligible(b), tier: 3}
		j.a = seat{node: e.Source, partner: e.Target, id: e.ID, end: 0, b: src, other: dst, peer: &j.b, pin: e.Data.SourceAnchor, four: cardinal(u), slanted: nodeDefinitions[u].ports == slanted}
		j.b = seat{node: e.Target, partner: e.Source, id: e.ID, end: 1, b: dst, other: src, peer: &j.a, pin: e.Data.TargetAnchor, four: cardinal(v), slanted: nodeDefinitions[v].ports == slanted}
		if j.a.pin != nil || j.b.pin != nil {
			j.tier = 2
		}
		initial := intent{e, &j.a, &j.b, j.a.ports(), j.b.ports()}
		var err error
		if notations[d.Type].straight {
			j.tier = 1
			sc.paths[i], err = straightLink(initial, u, v)
		} else if len(e.Data.Points) > 0 {
			j.tier = 1
			sc.paths[i], err = manual(initial)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.ID, err)
		}
		sc.jobs = append(sc.jobs, j)
	}
	return sc, nil
}
func (s *scene) ancestor(node, ancestor string) bool {
	for id := s.nodes[node].ParentID; id != ""; id = s.nodes[id].ParentID {
		if id == ancestor {
			return true
		}
	}
	return false
}
func (s *scene) obstacles(j *edgeJob) []body {
	e := j.e
	return s.wallsBetween(e, j.a.original(e.SourceHandle, right), j.b.original(e.TargetHandle, left))
}

func (s *scene) wallsBetween(e edge, start, end point) []body {
	a, b := s.boxes[e.Source], s.boxes[e.Target]
	// A connection point can be inside an overlapping node. Making that
	// node solid would seal off the endpoint completely.
	var walls []body
	if e.Source == e.Target {
		// A loop's second handle can make its own body solid. Use the
		// attachment surface so a package tab cannot trap the top pin.
		surface := a.surface(s.nodes[e.Source].Type)
		if !surface.contains(start) || !surface.contains(end) {
			walls = append(walls, body{surface, false, ""})
		}
	} else {
		if !a.contains(end) {
			walls = append(walls, body{a, false, ""})
		}
		if !b.contains(start) {
			walls = append(walls, body{b, false, ""})
		}
	}
	region := a.expand(b)
	var rest []body
	for _, n := range s.d.Nodes {
		id := n.ID
		if id == e.Source || id == e.Target || s.ancestor(e.Source, id) || s.ancestor(e.Target, id) || s.ancestor(id, e.Source) || s.ancestor(id, e.Target) {
			continue
		}
		if s.boxes[id].contains(start) || s.boxes[id].contains(end) {
			continue
		}
		rest = append(rest, body{s.boxes[id], frame(n.Type), ""})
	}
	for pass := range 4 {
		neighborhood := region.pad(corridorPad)
		remaining := rest[:0]
		for _, w := range rest {
			if !neighborhood.intersects(w.box) {
				remaining = append(remaining, w)
				continue
			}
			if pass >= 2 && w.soft {
				continue
			}
			if pass == 2 {
				w.outer = "escape"
			} else if pass == 3 {
				w.outer = "collision"
			}
			walls = append(walls, w)
			region = region.expand(w.box)
		}
		if len(remaining) == len(rest) {
			break
		}
		rest = remaining
	}
	return walls
}

// The editor orders pinned edges by side and ratio before falling back to
// IDs. In particular the order of parallel loops must not depend on names.
func compareAnchor(a, b *anchor) int {
	if a == nil || b == nil {
		return cmp.Compare(btoi(a != nil), btoi(b != nil))
	}
	x, _ := named(a.Side)
	y, _ := named(b.Side)
	return cmp.Or(cmp.Compare(x.rank(), y.rank()), cmp.Compare(a.Ratio, b.Ratio))
}

func canonical(a, b *edgeJob) int {
	return cmp.Or(cmp.Compare(a.tier, b.tier), cmp.Compare(btoi(b.straight), btoi(a.straight)),
		compareBox(a.a.b, b.a.b), compareBox(a.b.b, b.b.b), cmp.Compare(a.e.Type, b.e.Type),
		compareAnchor(a.a.pin, b.a.pin), compareAnchor(a.b.pin, b.b.pin),
		cmp.Compare(a.e.Source, b.e.Source), cmp.Compare(a.e.Target, b.e.Target), cmp.Compare(a.e.ID, b.e.ID))
}

func (s *scene) pass(jobs []*edgeJob, fixed []route, variant int, overrides map[int][2]side) ([]route, error) {
	order := slices.Clone(jobs)
	slices.SortStableFunc(order, canonical)
	var occupied []route
	paths := slices.Clone(fixed)
	for _, p := range fixed {
		if len(p) > 0 {
			occupied = append(occupied, p)
		}
	}
	assignFaces(order, s.boxes, occupied, overrides)
	if variant != 0 {
		varyOrder(order, variant)
	}
	for _, j := range order {
		if paths[j.index] != nil {
			continue
		}
		r, err := s.routeEdge(j, occupied)
		if err != nil {
			return nil, fmt.Errorf("no route for %s: %w", j.e.ID, err)
		}
		paths[j.index] = r
		occupied = append(occupied, r)
	}
	return paths, nil
}

// Vary the planning order only within equal-priority groups. Pinned edges
// share a group even when only some of them can be straight.
func varyOrder(order []*edgeJob, variant int) {
	for i := 0; i < len(order); {
		first := order[i]
		k := i + 1
		for k < len(order) && order[k].tier == first.tier && (first.tier == 2 || order[k].straight == first.straight) {
			k++
		}
		if first.tier > 1 {
			if variant < 0 {
				slices.Reverse(order[i:k])
			} else if first.tier == 2 || !first.straight {
				n := i + variant%(k-i)
				slices.Reverse(order[i:n])
				slices.Reverse(order[n:k])
				slices.Reverse(order[i:k])
			}
		}
		i = k
	}
}

// Compact once, before any searches. Compact clears the discarded tail,
// which would otherwise become spurious (0,0) candidates on a retry.
func canonicalEnds(ends []terminal) []terminal {
	slices.SortStableFunc(ends, compareEnds)
	return slices.Compact(ends)
}

func (s *scene) routeEdge(j *edgeJob, occupied []route) (route, error) {
	if j.e.Source == j.e.Target {
		t := intent{j.e, &j.a, &j.b, j.a.ports(), j.b.ports()}
		return s.loop(t, occupied)
	}
	a, b := j.ends()
	a, b = canonicalEnds(a), canonicalEnds(b)
	walls := s.obstacles(j)
	r, err := searchTurns(a, b, walls, occupied)
	if err != nil {
		return nil, err
	}
	// A touching step and action table can share one port. Retain
	// two endpoints for geometry, and emit the editor's move-only path.
	if len(r) == 1 && edgeDefinitions[j.e.Type].allowTouching {
		return route{r[0], r[0]}, nil
	}
	if len(r) < 2 {
		return nil, errors.New("incompatible or blocked endpoints")
	}
	return s.avoidFrames(j, a, b, walls, occupied, r), nil
}

// A preferred turn at the end of a stub can be blocked even when a detour
// exists. Relax only that turn, keeping both pins, headings and walls.
func searchTurns(a, b []terminal, walls []body, occupied []route) (route, error) {
	r, err := joint(a, b, walls, occupied)
	if err != nil || len(r) > 0 {
		return r, err
	}
	if lane := forcedLane(a, b, walls); lane != nil {
		return lane, nil
	}
	changedA, changedB := relaxTurns(a), relaxTurns(b)
	if changedA || changedB {
		r, err = joint(a, b, walls, occupied)
		if err != nil || len(r) == 1 {
			return r, err
		}
		if len(r) > 1 {
			// Price the chosen pair again without lanes from the other candidates.
			if len(a) > 1 || len(b) > 1 {
				if retry, _ := joint(singleEnd(a, r[0]), singleEnd(b, r[len(r)-1]), walls, occupied); len(retry) > 1 {
					return retry, nil
				}
			}
			return r, nil
		}
	}
	return alignedFallback(a, b), nil
}

// Keep the editor's midpoint bend for two facing stubs when their exits
// line up. The full path, including both stubs, must clear hard obstacles.
func forcedLane(a, b []terminal, walls []body) route {
	if len(a) != 1 || len(b) != 1 {
		return nil
	}
	u, v := a[0], b[0]
	if !u.force || !v.force || u.dir != v.dir.opposite() {
		return nil
	}
	r := simplify(route{u.p, u.exit(), v.exit(), v.p})
	if !validManual(r, u.dir, v.dir) || !clearElbow(r, walls, nil) {
		return nil
	}
	return r
}

func relaxTurns(ends []terminal) bool {
	changed := false
	for i := range ends {
		if ends[i].force {
			ends[i].force = false
			changed = true
		}
	}
	return changed
}

// Only after the lattice has exhausted all detours, match the editor's
// last resort for an enclosed endpoint. A direct line can cross the
// enclosure, but must join two real, aligned ports facing each other.
// Hitting a search budget never permits this fallback.
func alignedFallback(a, b []terminal) route {
	var best route
	var score float64
	for _, u := range a {
		for _, v := range b {
			if !u.faces(v) {
				continue
			}
			cost := u.cost + v.cost + dist(u.p, v.p)
			if best == nil || cost < score {
				best, score = route{u.p, v.p}, cost
			}
		}
	}
	return best
}

func (s *scene) avoidFrames(j *edgeJob, a, b []terminal, walls []body, occupied []route, r route) route {
	var frames []route
	needs := false
	for _, n := range s.d.Nodes {
		if !s.ancestor(j.e.Source, n.ID) && !s.ancestor(j.e.Target, n.ID) {
			continue
		}
		f := s.boxes[n.ID]
		border := route{{f.x, f.y}, {f.x + f.w, f.y}, {f.x + f.w, f.y + f.h}, {f.x, f.y + f.h}, {f.x, f.y}}
		frames = append(frames, border)
		_, o, c := conflict(r, border)
		if o+c > 0 || closeCrossing(r, border) {
			needs = true
		}
	}
	if !needs {
		return r
	}
	src, dst := singleEnd(a, r[0]), singleEnd(b, r[len(r)-1])
	neighbors := append(slices.Clone(occupied), frames...)
	if len(src) > 0 && len(dst) > 0 && src[0].dir.alongX() != dst[0].dir.alongX() {
		cheap := simplify(shortManual(r[0], r[len(r)-1], src[0].dir, dst[0].dir))
		if clearElbow(cheap, walls, neighbors) {
			return cheap
		}
	}
	if retry, _ := joint(src, dst, walls, neighbors); len(retry) >= 2 {
		return retry
	}
	return r
}

func plan(d diagram, boxes map[string]box) ([]route, error) {
	s, err := prepare(d, boxes)
	if err != nil {
		return nil, err
	}
	if notations[d.Type].straight {
		return s.paths, nil
	}
	paths, err := s.pass(s.jobs, s.paths, 0, nil)
	if err != nil {
		return nil, err
	}
	return s.refine(paths), nil
}

func singleEnd(ts []terminal, p point) []terminal {
	for _, t := range ts {
		if t.p == p {
			t.cost = 0
			t.force = false
			return []terminal{t}
		}
	}
	return nil
}

func (p *seat) original(handle string, def side) point {
	if p.pin != nil {
		d, _ := named(p.pin.Side)
		return p.attach(d, p.pin.Ratio)
	}
	if handle == "" {
		return p.b.port(def, .5)
	}
	d, _ := named(handle)
	q, err := p.namedPoint(d, handle)
	if err != nil {
		return p.b.port(def, .5)
	}
	return q
}

// The editor permits a border crossing only when both segments have room
// for the bridge to clear the nearest corner.
func closeCrossing(r, border route) bool {
	for _, u := range r.segments() {
		x := u.horizontal()
		l, h := u.span()
		y := u.from.axis(!x)
		for _, v := range border.segments() {
			if v.horizontal() == x {
				continue
			}
			p, q := v.span()
			at := v.from.axis(x)
			if l < at && at < h && p < y && y < q && min(at-l, h-at, y-p, q-y) < cornerDistance {
				return true
			}
		}
	}
	return false
}

func clearElbow(r route, walls []body, neighbors []route) bool {
	if len(r) < 3 {
		return false
	}
	for _, s := range r.segments() {
		for _, w := range walls {
			if w.soft {
				continue
			}
			if s.crossesBox(w.box) || !w.contains(r[0]) && !w.contains(r[len(r)-1]) && s.crossesBox(w.pad(nodeClearance)) {
				return false
			}
		}
	}
	return clearNeighbors(r, neighbors)
}

func clearNeighbors(r route, neighbors []route) bool {
	for _, n := range neighbors {
		_, o, c := conflict(r, n)
		if o+c > 0 || closeCrossing(r, n) {
			return false
		}
	}
	return true
}
