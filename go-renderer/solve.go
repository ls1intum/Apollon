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
	g := router{}
	for _, n := range d.Nodes {
		sc.nodes[n.ID] = n
		g.obstacles = append(g.obstacles, obstacle{n.ID, boxes[n.ID], frame(n.Type)})
	}
	seen := map[string]bool{}
	loops := map[string]int{}
	for i, e := range d.Edges {
		a, ok := boxes[e.Source]
		b, other := boxes[e.Target]
		if !ok || !other || seen[e.ID] || e.ID == "" {
			return nil, fmt.Errorf("invalid relationship %q", e.ID)
		}
		seen[e.ID] = true
		if e.Data.Name != "" || (e.Data.Label != "" && d.Type == "ClassDiagram") || paint(e.Data.StrokeColor, "#000") == "" || paint(e.Data.TextColor, "#000") == "" {
			return nil, errors.New("unsupported edge data")
		}
		u, v := sc.nodes[e.Source].Type, sc.nodes[e.Target].Type
		src, dst := a.surface(u), b.surface(v)
		j := &edgeJob{index: i, e: e, straight: a.eligible(b), tier: 3}
		j.a = seat{node: e.Source, partner: e.Target, id: e.ID, end: 0, b: src, other: dst, peer: &j.b, pin: e.Data.SourceAnchor, four: cardinal(u), slanted: nodeDefinitions[u].ports == slanted}
		j.b = seat{node: e.Target, partner: e.Source, id: e.ID, end: 1, b: dst, other: src, peer: &j.a, pin: e.Data.TargetAnchor, four: cardinal(v), slanted: nodeDefinitions[v].ports == slanted}
		if j.a.pin != nil || j.b.pin != nil {
			j.tier = 2
		}
		s, err := j.a.ports()
		if err != nil {
			return nil, err
		}
		t, err := j.b.ports()
		if err != nil {
			return nil, err
		}
		initial := intent{e, &j.a, &j.b, s, t}
		if notations[d.Type].straight {
			j.tier = 1
			sc.paths[i], err = straightLink(initial, u, v)
		} else if len(e.Data.Points) > 0 {
			j.tier = 1
			sc.paths[i], err = manual(initial)
		} else if e.Source == e.Target {
			j.tier = 1
			sc.paths[i], err = g.loop(initial, loops[e.Source])
			loops[e.Source]++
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
	a, b := s.boxes[e.Source], s.boxes[e.Target]
	// A connection point can be inside an overlapping node. Making that
	// node solid would seal off the endpoint completely.
	var walls []body
	start, end := j.a.original(e.SourceHandle, right), j.b.original(e.TargetHandle, left)
	if !a.contains(end) {
		walls = append(walls, body{a, false, ""})
	}
	if !b.contains(start) {
		walls = append(walls, body{b, false, ""})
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
		neighborhood := region.pad(corridor)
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
func canonical(a, b *edgeJob) int {
	return cmp.Or(cmp.Compare(a.tier, b.tier), cmp.Compare(btoi(b.straight), btoi(a.straight)), compareBox(a.a.b, b.a.b), compareBox(a.b.b, b.b.b), cmp.Compare(a.e.Type, b.e.Type), jobOrder(a, b))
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
		for i := 0; i < len(order); {
			k := i + 1
			for k < len(order) && order[k].tier == order[i].tier && (order[k].tier == 2 || order[k].straight == order[i].straight) {
				k++
			}
			if order[i].tier > 1 {
				if variant < 0 {
					slices.Reverse(order[i:k])
				} else if order[i].tier == 2 || !order[i].straight {
					n := i + variant%(k-i)
					slices.Reverse(order[i:n])
					slices.Reverse(order[n:k])
					slices.Reverse(order[i:k])
				}
			}
			i = k
		}
	}
	for _, j := range order {
		if paths[j.index] != nil {
			continue
		}
		a, b := j.ends()
		walls := s.obstacles(j)
		r, _ := joint(a, b, walls, occupied)
		if len(r) < 2 {
			if len(a) == 1 && len(b) == 1 && a[0].force && b[0].force && a[0].dir == b[0].dir.opposite() {
				p, q := a[0].exit(), b[0].exit()
				if p.X == q.X || p.Y == q.Y {
					r = simplify(route{a[0].p, p, q, b[0].p})
				}
			}
			if len(r) < 2 {
				for k := range a {
					a[k].force = false
				}
				for k := range b {
					b[k].force = false
				}
				r, _ = joint(a, b, walls, occupied)
				if len(r) > 1 {
					// Price the selected anchor pair on its own lattice after relaxing forced turns.
					if retry, _ := joint(singleEnd(a, r[0]), singleEnd(b, r[len(r)-1]), walls, occupied); len(retry) > 1 {
						r = retry
					}
				}
			}
		}
		if len(r) >= 2 {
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
			if needs {
				src, dst := singleEnd(a, r[0]), singleEnd(b, r[len(r)-1])
				neighbors := append(slices.Clone(occupied), frames...)
				rr, _ := joint(src, dst, walls, neighbors)
				if len(src) > 0 && len(dst) > 0 && src[0].dir.alongX() != dst[0].dir.alongX() {
					cheap := simplify(shortManual(r[0], r[len(r)-1], src[0].dir, dst[0].dir))
					if clearElbow(cheap, walls, neighbors) {
						rr = cheap
					}
				}
				if len(rr) >= 2 {
					r = rr
				}
			}
		}
		// A touching step and action table can share one port. Retain
		// two endpoints for geometry, and emit the editor's move-only path.
		if len(r) == 1 && j.e.Type == "SfcDiagramEdge" {
			r = route{r[0], r[0]}
		}
		if len(r) < 2 {
			return nil, fmt.Errorf("no route for %s", j.e.ID)
		}
		paths[j.index] = r
		occupied = append(occupied, r)
	}
	return paths, nil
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
			if s.crossesBox(w.box) || !w.contains(r[0]) && !w.contains(r[len(r)-1]) && s.crossesBox(w.pad(clearance)) {
				return false
			}
		}
	}
	for _, n := range neighbors {
		_, o, c := conflict(r, n)
		if o+c > 0 || closeCrossing(r, n) {
			return false
		}
	}
	return true
}
