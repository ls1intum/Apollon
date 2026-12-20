// Package diagram searches position and arrival direction together to price bends and endpoint choices.
package diagram

import (
	"container/heap"
	"math"
	"slices"
)

// Each state records both location and arrival heading. A straight remaining
// distance is augmented by the minimum bends required by the target normal.
var minBends = func() (out [4][4][16]float64) {
	for _, start := range directions {
		for _, end := range directions {
			for j := range 16 {
				out[start][end][j] = 255
			}
		}
		var visit func(side, int, float64)
		visit = func(cur side, mask int, n float64) {
			for d := range 16 {
				if d&mask == d {
					out[start][cur][d] = min(out[start][cur][d], n)
				}
			}
			if n < 4 {
				for _, v := range directions {
					if v != cur {
						visit(v, mask|1<<v, n+1)
					}
				}
			}
		}
		visit(start, 1<<start, 0)
	}
	return
}()

func relaxed(p point, h side, q point, end side) float64 {
	m := 0
	if p.X < q.X {
		m |= 1 << right
	} else if p.X > q.X {
		m |= 1 << left
	}
	if p.Y < q.Y {
		m |= 1 << bottom
	} else if p.Y > q.Y {
		m |= 1 << top
	}
	return dist(p, q) + minBends[h][end][m]*bendPrice
}
func estimate(p point, h side, targets []terminal) float64 {
	best := math.Inf(1)
	for _, t := range targets {
		end := t.dir.opposite()
		c := relaxed(p, h, t.p, end)
		if t.force && (p != t.p || h != end) {
			c = math.Inf(1)
			for _, in := range directions {
				if in != end {
					c = min(c, relaxed(p, h, t.exit(), in)+bendPrice+t.length)
				}
			}
		}
		best = min(best, c+t.cost)
	}
	return best
}

type visit struct {
	state, order int
	score        float64
}
type openList []visit

func (f openList) Len() int { return len(f) }
func (f openList) Less(i, j int) bool {
	return f[i].score < f[j].score || f[i].score == f[j].score && f[i].order < f[j].order
}
func (f openList) Swap(i, j int) { f[i], f[j] = f[j], f[i] }
func (f *openList) Push(v any)   { *f = append(*f, v.(visit)) }
func (f *openList) Pop() any     { n := len(*f) - 1; x := (*f)[n]; *f = (*f)[:n]; return x }

type stateRecord struct {
	cost     float64
	prev     int32
	src, dst uint8 // 1 based, zero means absent
	closed   bool
}

func joint(s, t []terminal, walls []body, neighbors []route) (route, float64) {
	if len(s) == 0 || len(t) == 0 {
		return nil, 0
	}
	slices.SortStableFunc(s, compareEnds)
	s = slices.Compact(s)
	slices.SortStableFunc(t, compareEnds)
	t = slices.Compact(t)
	if len(s) == 1 && len(t) == 1 && compareEnds(s[0], t[0]) > 0 {
		r, c := joint(t, s, walls, neighbors)
		slices.Reverse(r)
		return r, c
	}
	ends := append(slices.Clone(s), t...)
	b := box{s[0].p.X, s[0].p.Y, 0, 0}
	for _, e := range ends {
		b = b.expand(box{e.p.X, e.p.Y, 0, 0})
	}
	for _, w := range walls {
		if w.outer == "" {
			b = b.expand(w.box)
		}
	}
	ls := clipRoutes(neighbors, b.pad(4*snap+clearance))
	f := field{walls, ls}
	// Only perimeter detours can see the wider band. Price that band
	// separately so distant neighbors don't add extra turning lanes.
	hasEscape := false
	for _, w := range walls {
		if w.outer == "escape" {
			b = b.expand(w.box)
			hasEscape = true
		}
	}
	if hasEscape && len(neighbors) > 0 {
		f.nearby = clipRoutes(neighbors, b.pad(corridor))
	}
	// A completely clear aligned pair at the Manhattan lower bound is optimal.
	lower := math.Inf(1)
	for _, a := range s {
		for _, b := range t {
			lower = min(lower, a.cost+b.cost+dist(a.p, b.p))
		}
	}
	for _, a := range s {
		for _, b := range t {
			d := dist(a.p, b.p)
			if a.force || b.force || d == 0 || a.cost+b.cost+d != lower || a.dir != b.dir.opposite() || along(a.dir, a.p, b.p) != d {
				continue
			}
			clear := f
			clear.walls = nil
			for _, w := range walls {
				if !(w.contains(a.p) || w.contains(b.p)) {
					clear.walls = append(clear.walls, w)
				}
			}
			if clear.price(a.p, b.p) == d {
				return route{a.p, b.p}, lower
			}
		}
	}
	xs, ys := lanes(true, ends, walls, ls), lanes(false, ends, walls, ls)
	stride := len(ys)
	size := len(xs) * stride
	if size > maxCells {
		return nil, 0
	}
	state := make([]stateRecord, size*4)
	mask := make([]byte, size)
	cell := func(p point) int {
		x, _ := slices.BinarySearch(xs, p.X)
		y, _ := slices.BinarySearch(ys, p.Y)
		return x*stride + y
	}
	coord := func(i int) point { return point{xs[i/stride], ys[i%stride]} }
	next := func(i int, h side) int {
		switch h {
		case left:
			return i - stride
		case right:
			return i + stride
		case bottom:
			if i%stride == stride-1 {
				return -1
			}
			return i + 1
		default:
			if i%stride == 0 {
				return -1
			}
			return i - 1
		}
	}
	for k, v := range t {
		i := cell(v.p)
		mask[i] |= 2
		ref := &state[4*i+int(v.dir.opposite())]
		if ref.dst == 0 || v.cost < t[ref.dst-1].cost || v.cost == t[ref.dst-1].cost && t[ref.dst-1].force && !v.force {
			ref.dst = uint8(k + 1)
		}
	}
	var q openList
	seq := 0
	push := func(i int, priority float64) { heap.Push(&q, visit{i, seq, priority}); seq++ }
	for k, v := range s {
		i := cell(v.p)
		mask[i] |= 1
		id := 4*i + int(v.dir)
		a := &state[id]
		if a.src != 0 && a.cost <= v.cost {
			continue
		}
		a.cost = v.cost
		a.src = uint8(k + 1)
		a.prev = -1
		h := estimate(v.p, v.dir, t)
		if a.dst == 0 {
			j := next(i, v.dir)
			if j < 0 || j >= size {
				continue
			}
			p := coord(j)
			step := f.price(v.p, p)
			if step < 0 {
				continue
			}
			h = step + estimate(p, v.dir, t)
		}
		push(id, v.cost+h)
	}
	best := -1
	score := math.Inf(1)
	expanded := 0
	for len(q) > 0 && q[0].score <= score {
		id := heap.Pop(&q).(visit).state
		a := &state[id]
		if a.closed {
			continue
		}
		a.closed = true
		expanded++
		if expanded > maxExpanded {
			return nil, 0
		}
		if a.dst != 0 {
			cost := a.cost + t[a.dst-1].cost
			if cost < score || cost == score && (best < 0 || a.src < state[best].src || a.src == state[best].src && a.dst < state[best].dst) {
				best = id
				score = cost
			}
			continue
		}
		i := id / 4
		h := side(id % 4)
		p := coord(i)
		origin := s[a.src-1]
		turn := origin.force && p == origin.exit()
		for _, nh := range directions {
			if nh == h.opposite() || nh != h && a.prev < 0 || turn && nh == h {
				continue
			}
			j := next(i, nh)
			if j < 0 || j >= size || mask[j]&1 != 0 {
				continue
			}
			key := 4*j + int(nh)
			c := &state[key]
			if c.closed || mask[j]&2 != 0 && c.dst == 0 {
				continue
			}
			if c.dst != 0 && t[c.dst-1].force && (t[c.dst-1].exit() != p || nh == h) {
				continue
			}
			v := coord(j)
			step := f.price(p, v)
			if step < 0 {
				continue
			}
			cost := a.cost + step
			if nh != h {
				cost += bendPrice
				if f.crowded(p) {
					cost += cornerCost
				}
			}
			if c.src != 0 && (cost > c.cost || cost == c.cost && a.src >= c.src) {
				continue
			}
			c.cost = cost
			c.prev = int32(id)
			c.src = a.src
			push(key, cost+estimate(v, nh, t))
		}
	}
	if best < 0 {
		return nil, 0
	}
	var path route
	for id := best; id >= 0; id = int(state[id].prev) {
		path = append(path, coord(id/4))
	}
	slices.Reverse(path)
	return simplify(path), score
}
