// Package diagram evaluates competing routes together to reduce crossings and shared segments.
package diagram

import (
	"cmp"
	"math"
	"slices"
)

func boundary(b box, p point) (side, float64) {
	best := math.Inf(1)
	var chosen side
	for _, s := range []side{bottom, left, right, top} {
		delta := math.Abs(along(s, b.port(s, .5), p))
		if delta < best {
			best = delta
			chosen = s
		}
	}
	lo, hi := b.span(!chosen.alongX())
	return chosen, clamp((p.axis(!chosen.alongX())-lo)/(hi-lo), 0, 1)
}
func (s *scene) sides(paths []route) map[int][2]side {
	out := map[int][2]side{}
	for _, j := range s.jobs {
		r := paths[j.index]
		u, _ := boundary(j.a.b, r[0])
		v, _ := boundary(j.b.b, r[len(r)-1])
		out[j.index] = [2]side{u, v}
	}
	return out
}

type quality struct {
	cost, worstGap, gaps, worstCorner, corners, broken, turns, length float64
	conflict                                                          bool
}

func (q quality) needsWork() bool {
	return q.conflict || q.broken > 0 || q.worstGap > 0 || q.worstCorner > 800
}
func (q quality) less(v quality) bool {
	return cmp.Or(cmp.Compare(q.cost, v.cost), cmp.Compare(q.worstGap, v.worstGap), cmp.Compare(q.gaps, v.gaps), cmp.Compare(q.worstCorner, v.worstCorner), cmp.Compare(q.corners, v.corners), cmp.Compare(q.broken, v.broken), cmp.Compare(q.turns, v.turns), cmp.Compare(q.length, v.length)) < 0
}
func (s *scene) score(paths []route, focus []*edgeJob) quality {
	var q quality
	groups := map[faceKey][]float64{}
	active := map[int]bool{}
	for _, j := range focus {
		i := j.index
		active[i] = true
		r := paths[i]
		for _, p := range []*seat{&j.a, &j.b} {
			v := r[p.end*(len(r)-1)]
			b := s.boxes[p.node]
			d, t := boundary(b, v)
			if p.pin == nil && j.tier > 1 {
				jam := rounded(2000 * math.Abs(t-.5))
				q.worstCorner = max(q.worstCorner, jam)
				q.corners += jam
			}
			k := faceKey{p.node, d}
			length := b.length(d)
			groups[k] = append(groups[k], clamp(grid(length*t), 0, length))
		}
		if j.straight && j.tier == 3 && len(r) > 2 && s.d.Type == diagramClassDiagram {
			q.broken++
		}
		q.turns += float64(len(r) - 2)
		for k := 1; k < len(r); k++ {
			q.length += dist(r[k-1], r[k])
		}
		for k, v := range paths {
			if active[k] {
				continue
			}
			c, o, d := conflict(r, v)
			if c+o+d > 0 {
				q.conflict = true
			}
			q.cost += c*crossingCost + rounded(o)*overlapRate + rounded(d)*crowdRate
		}
	}
	q.cost += q.turns*bendPrice + q.length
	for key, actual := range groups {
		length := s.boxes[key.id].length(key.dir)
		ideal := balanced(len(actual), length)
		slices.Sort(actual)
		last, sum := 0., 0.
		for i, v := range actual {
			delta := v - ideal[i]
			err := math.Abs(delta - last)
			q.worstGap = max(q.worstGap, err)
			sum += err
			last = delta
		}
		q.worstGap = max(q.worstGap, math.Abs(last))
		sum += math.Abs(last)
		q.gaps += sum
		q.cost += rounded(sum)
	}
	return q
}
func refineOrder(a, b *edgeJob) int {
	return cmp.Or(compareBox(a.a.b, b.a.b), compareBox(a.b.b, b.b.b), cmp.Compare(a.e.Type, b.e.Type), cmp.Compare(a.e.Source, b.e.Source), cmp.Compare(a.e.Target, b.e.Target), cmp.Compare(a.e.ID, b.e.ID))
}
func (s *scene) components(paths []route) [][]*edgeJob {
	parent := make([]int, len(paths))
	root := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	byNode := map[string]int{}
	for i, j := range s.jobs {
		parent[i] = i
		for _, node := range []string{j.e.Source, j.e.Target} {
			if k, ok := byNode[node]; ok {
				parent[root(i)] = root(k)
			}
			byNode[node] = i
		}
	}
	for i, a := range paths {
		for j, b := range paths[:i] {
			if root(i) == root(j) {
				continue
			}
			c, o, d := conflict(a, b)
			if c+o+d > 0 {
				parent[root(i)] = root(j)
			}
		}
	}
	parts := map[int][]*edgeJob{}
	for i, j := range s.jobs {
		k := root(i)
		parts[k] = append(parts[k], j)
	}
	var out [][]*edgeJob
	for _, g := range parts {
		if len(g) < 2 {
			continue
		}
		slices.SortFunc(g, refineOrder)
		out = append(out, g)
	}
	slices.SortFunc(out, func(a, b []*edgeJob) int { return refineOrder(a[0], b[0]) })
	return out
}

// Repair small groups of interacting connectors. The canonical pass and
// every alternative compete on whole routes before any individual swaps.
func (s *scene) refine(paths []route) []route {
	for _, part := range s.components(paths) {
		mutable := 0
		fixed := slices.Clone(paths)
		for _, j := range part {
			if j.tier > 1 {
				mutable++
				fixed[j.index] = nil
			}
		}
		if mutable < 2 || mutable > 8 {
			continue
		}
		best := s.score(paths, part)
		if !best.needsWork() {
			continue
		}
		candidates := [][]route{paths}
		for _, v := range []int{-1, 1, 2, 0} {
			if v >= mutable {
				continue
			}
			var feedback map[int][2]side
			if v == 0 {
				feedback = s.sides(paths)
			}
			alt, err := s.pass(part, fixed, v, feedback)
			if err != nil {
				continue
			}
			candidates = append(candidates, alt)
			if q := s.score(alt, part); q.less(best) {
				best = q
				paths = alt
			}
		}
		paths = slices.Clone(paths)
		for range mutable {
			changed := false
			for _, j := range part {
				if j.tier == 1 {
					continue
				}
				i := j.index
				for _, alt := range candidates {
					prev := paths[i]
					if slices.Equal(prev, alt[i]) {
						continue
					}
					paths[i] = alt[i]
					if q := s.score(paths, part); q.less(best) {
						best = q
						changed = true
					} else {
						paths[i] = prev
					}
				}
			}
			if !changed {
				break
			}
		}
	}
	return paths
}
