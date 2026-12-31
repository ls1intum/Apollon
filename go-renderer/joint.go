// Package diagram searches position and arrival direction together to price bends and endpoint choices.
package diagram

import (
	"container/heap"
	"errors"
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

// Inputs are canonical candidate slices, or a single pair for a retry or
// self-loop. The search never edits them. A nil path means no route exists
// on this lattice. A non-nil error means the search could not finish.
func joint(s, t []terminal, walls []body, neighbors []route) (route, error) {
	if len(s) == 0 || len(t) == 0 {
		return nil, nil
	}
	if len(s) == 1 && len(t) == 1 && compareEnds(s[0], t[0]) > 0 {
		r, err := joint(t, s, walls, neighbors)
		slices.Reverse(r)
		return r, err
	}
	ends := slices.Concat(s, t)
	f, links := searchField(ends, walls, neighbors)
	if r := f.direct(s, t); r != nil {
		return r, nil
	}

	xs, ys := lanes(true, ends, walls, links), lanes(false, ends, walls, links)
	// Compare in 64 bits, because the product can overflow on 32-bit devices.
	if int64(len(xs))*int64(len(ys)) > maxRouterCells {
		return nil, errors.New("routing grid too large")
	}
	size := len(xs) * len(ys)
	g := jointSearch{
		sources: s, targets: t, field: f,
		xs: xs, ys: ys, mask: make([]byte, size),
		state: make([]stateRecord, size*4), queue: &openList{},
	}
	g.markTargets()
	g.seedSources()
	return g.search()
}

func searchField(ends []terminal, walls []body, neighbors []route) (field, []link) {
	b := box{ends[0].p.X, ends[0].p.Y, 0, 0}
	for _, e := range ends {
		b = b.expand(box{e.p.X, e.p.Y, 0, 0})
	}
	for _, w := range walls {
		if w.outer == "" {
			b = b.expand(w.box)
		}
	}
	ls := clipRoutes(neighbors, b.pad(4*snap+nodeClearance))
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
		f.nearby = clipRoutes(neighbors, b.pad(corridorPad))
	}
	return f, ls
}

// A completely clear aligned pair at the Manhattan lower bound is optimal.
func (f field) direct(s, t []terminal) route {
	lower := math.Inf(1)
	for _, a := range s {
		for _, b := range t {
			lower = min(lower, a.cost+b.cost+dist(a.p, b.p))
		}
	}
	for _, a := range s {
		for _, b := range t {
			d := dist(a.p, b.p)
			if a.force || b.force || a.cost+b.cost+d != lower || !a.faces(b) {
				continue
			}
			clear := f
			clear.walls = nil
			for _, w := range f.walls {
				if !(w.contains(a.p) || w.contains(b.p)) {
					clear.walls = append(clear.walls, w)
				}
			}
			if clear.price(a.p, b.p) == d {
				return route{a.p, b.p}
			}
		}
	}
	return nil
}

// Four arrival headings share each cell's coordinates and terminal mask.
// Scores and predecessors belong to the heading, not just the cell.
type jointSearch struct {
	sources, targets []terminal
	field            field
	xs, ys           []float64
	mask             []byte
	state            []stateRecord
	queue            *openList
	seq              int
}

const (
	sourceCell byte = 1 << iota
	targetCell
)

func (g *jointSearch) cell(p point) int {
	x, _ := slices.BinarySearch(g.xs, p.X)
	y, _ := slices.BinarySearch(g.ys, p.Y)
	return x*len(g.ys) + y
}

func (g *jointSearch) coord(i int) point {
	return point{g.xs[i/len(g.ys)], g.ys[i%len(g.ys)]}
}

func (g *jointSearch) next(i int, h side) int {
	stride := len(g.ys)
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

func (g *jointSearch) push(id int, priority float64) {
	heap.Push(g.queue, visit{id, g.seq, priority})
	g.seq++
}

// The final heading must be opposite the target's outward normal. If
// candidates coincide, prefer the cheaper, then the less constrained.
func (g *jointSearch) markTargets() {
	for k, v := range g.targets {
		i := g.cell(v.p)
		g.mask[i] |= targetCell
		ref := &g.state[4*i+int(v.dir.opposite())]
		if ref.dst != 0 {
			current := g.targets[ref.dst-1]
			if current.cost < v.cost || current.cost == v.cost && (!current.force || v.force) {
				continue
			}
		}
		ref.dst = uint8(k + 1)
	}
}

// A non-coincident source must take its first step along the normal.
// Include the price of this mandatory step in its queue priority.
func (g *jointSearch) seedSources() {
	for k, v := range g.sources {
		i := g.cell(v.p)
		g.mask[i] |= sourceCell
		id := 4*i + int(v.dir)
		a := &g.state[id]
		if a.src != 0 && a.cost <= v.cost {
			continue
		}
		a.cost = v.cost
		a.src = uint8(k + 1)
		a.prev = -1
		if a.dst != 0 {
			g.push(id, v.cost+estimate(v.p, v.dir, g.targets))
			continue
		}
		j := g.next(i, v.dir)
		if j < 0 || j >= len(g.mask) {
			continue
		}
		p := g.coord(j)
		step := g.field.price(v.p, p)
		if step < 0 {
			continue
		}
		h := step + estimate(p, v.dir, g.targets)
		g.push(id, v.cost+h)
	}
}

// Equal scores still compete by canonical source rank, then target rank.
func (g *jointSearch) search() (route, error) {
	best := -1
	score := math.Inf(1)
	expanded := 0
	for len(*g.queue) > 0 && (*g.queue)[0].score <= score {
		id := heap.Pop(g.queue).(visit).state
		a := &g.state[id]
		if a.closed {
			continue
		}
		a.closed = true
		expanded++
		if expanded > maxRouterExpansions {
			return nil, errors.New("routing search limit exceeded")
		}
		if a.dst == 0 {
			g.expand(id)
			continue
		}
		cost := a.cost + g.targets[a.dst-1].cost
		if best < 0 || cost < score || cost == score && a.precedes(g.state[best]) {
			best, score = id, cost
		}
	}
	var path route
	for id := best; id >= 0; id = int(g.state[id].prev) {
		path = append(path, g.coord(id/4))
	}
	slices.Reverse(path)
	return simplify(path), nil
}

func (a stateRecord) precedes(b stateRecord) bool {
	return a.src < b.src || a.src == b.src && a.dst < b.dst
}

func (g *jointSearch) expand(id int) {
	i, h := id/4, side(id%4)
	a := &g.state[id]
	p := g.coord(i)
	origin := g.sources[a.src-1]
	turn := origin.force && p == origin.exit()
	for _, nh := range directions {
		if nh == h.opposite() || nh != h && a.prev < 0 || turn && nh == h {
			continue
		}
		j := g.next(i, nh)
		if j < 0 || j >= len(g.mask) || g.mask[j]&sourceCell != 0 {
			continue
		}
		key := 4*j + int(nh)
		c := &g.state[key]
		if !g.canEnter(j, c, p, nh != h) {
			continue
		}
		v := g.coord(j)
		step := g.field.price(p, v)
		if step < 0 {
			continue
		}
		cost := a.cost + step
		if nh != h {
			cost += bendPrice
			if g.field.crowded(p) {
				cost += cornerCost
			}
		}
		if c.src != 0 && (cost > c.cost || cost == c.cost && a.src >= c.src) {
			continue
		}
		c.cost = cost
		c.prev = int32(id)
		c.src = a.src
		g.push(key, cost+estimate(v, nh, g.targets))
	}
}

// A target cell permits only the required arrival heading. A forced
// terminal must also turn at its precise exit point.
func (g *jointSearch) canEnter(cell int, state *stateRecord, from point, turning bool) bool {
	if state.closed {
		return false
	}
	if state.dst == 0 {
		return g.mask[cell]&targetCell == 0
	}
	dest := g.targets[state.dst-1]
	return !dest.force || turning && dest.exit() == from
}
