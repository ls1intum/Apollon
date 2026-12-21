// Package diagram projects candidate endpoints onto the connection surface of each shape.
package diagram

import "math"

func (b box) surface(kind string) box {
	if kind == "package" {
		b.y += 10
		b.h -= 10
	}
	return b
}
func cardinal(kind string) bool {
	return kind == "componentInterface" || kind == "deploymentInterface" || kind == "bpmnGateway" || kind == "bpmnStartEvent" || kind == "bpmnIntermediateEvent" || kind == "bpmnEndEvent" || kind == "sfcTransitionBranch" || kind == "petriNetPlace" || kind == "petriNetTransition" || kind == "flowchartDecision" || kind == "activityInitialNode" || kind == "activityFinalNode" || kind == "activityMergeNode"
}
func aimPoint(b box, s side, ratio float64) point {
	p := b.port(s, ratio)
	if s.alongX() {
		p.Y = rounded(b.y + rounded(b.h*ratio))
		p.X = s.sign() * math.Ceil(s.sign()*p.X)
	} else {
		p.X = rounded(b.x + rounded(b.w*ratio))
		p.Y = s.sign() * math.Ceil(s.sign()*p.Y)
	}
	return p
}
func (p *seat) preferred() (side, float64, bool) {
	if p.pin != nil {
		d, _ := named(p.pin.Side)
		return d, p.pin.Ratio, true
	}
	return p.dir, p.ratio, p.assigned
}

// Keep the one-pixel handle offset on rectangular outlines. On a
// four-way or slanted shape the visible boundary determines the endpoint.
func (p *seat) outline(d side, q point) point {
	if p.four {
		return p.attach(d, .5)
	}
	if p.slanted {
		lo, hi := p.b.span(!d.alongX())
		return p.attach(d, (q.axis(!d.alongX())-lo)/(hi-lo))
	}
	return q
}
func (p *seat) namedPoint(d side, handle string) (point, error) {
	q, err := handlePoint(p.b, d, handle, false)
	if err != nil {
		return point{}, err
	}
	return p.outline(d, q), nil
}

// Project input/output anchors onto the parallelogram before searching,
// since the chosen port changes both the permitted bends and their cost.
func (p *seat) attach(d side, ratio float64) point {
	b := p.b
	q := aimPoint(b, d, ratio)
	if !p.slanted {
		return q
	}
	switch d {
	case left:
		q.X = math.Floor(b.x + 20*(1-ratio))
	case right:
		q.X = math.Ceil(b.x + b.w - 20*ratio)
	case top:
		q.X = max(q.X, b.x+20)
	case bottom:
		q.X = min(q.X, b.x+b.w-20)
	}
	return q
}
func (p *seat) candidates() []terminal {
	b, c := p.b, p.other
	if p.pin != nil {
		s, r, _ := p.preferred()
		return []terminal{{p.attach(s, r), s, loopStub, 0, min(r, 1-r)*b.length(s) <= minClear}}
	}
	list := make([]terminal, 0, 12)
	add := func(s side, r float64) {
		length := b.length(s)
		cost := 2 * math.Abs(clamp(grid(r*length), 0, length)-clamp(grid(length/2), 0, length))
		if p.assigned {
			if s != p.dir {
				cost += sideChange * snap
			} else if displacement := rounded(math.Abs(r-p.ratio) * length * portDisplacement); displacement > 0 {
				cost += displacement + 1
			}
		}
		list = append(list, terminal{p.attach(s, r), s, loopStub, rounded(cost), false})
	}
	toward := c.center()
	for _, s := range directions {
		if p.four {
			add(s, .5)
			continue
		}
		length := b.length(s)
		lo, _ := b.span(!s.alongX())
		margin := min(minClear, .3*length)
		for _, at := range []float64{toward.axis(!s.alongX()) - lo, length / 2} {
			add(s, clamp(grid(clamp(at, margin, length-margin)), margin, length-margin)/length)
		}
	}
	if p.assigned && !p.four {
		add(p.dir, p.ratio)
		add(p.dir, 1-p.ratio)
	}
	align := func(s side, v point) {
		if p.four {
			return
		}
		l, h := b.span(!s.alongX())
		m := min(minClear, .3*(h-l))
		coord := v.axis(!s.alongX())
		if coord >= l+m && coord <= h-m {
			add(s, (coord-l)/(h-l))
		}
	}
	if p.peer.pin == nil && !p.four {
		face := b.face(toward)
		if p.peer.four {
			align(face, c.port(face.opposite(), .5))
		} else if face.opposite() == c.face(b.center()) {
			l, h := b.band(c, face)
			if l <= h {
				mid := (b.center().axis(!face.alongX()) + c.center().axis(!face.alongX())) / 2
				low, _ := b.span(!face.alongX())
				add(face, (clamp(grid(clamp(mid, l, h)), l, h)-low)/b.length(face))
			}
		}
	}
	if s, r, ok := p.peer.preferred(); ok {
		align(s.opposite(), p.peer.attach(s, r))
	}
	return list
}

func (j *edgeJob) ends() ([]terminal, []terminal) {
	a, b := j.a.candidates(), j.b.candidates()
	if socket(j.e.Type) {
		for i := range b {
			b[i].p = move(b[i].p, b[i].dir, 4)
		}
	}
	if len(a) == 1 && len(b) == 1 && a[0].dir == b[0].dir.opposite() && along(a[0].dir, a[0].p, b[0].p) > 0 {
		x := a[0].dir.alongX()
		u, v := a[0].p.axis(x), b[0].p.axis(x)
		mid := midpoint(u, v)
		if min(math.Abs(mid-u), math.Abs(mid-v)) >= snap {
			a[0].length = math.Abs(mid - u)
			b[0].length = math.Abs(mid - v)
			if a[0].p.axis(!x) != b[0].p.axis(!x) {
				a[0].force = true
				b[0].force = true
			}
		}
	}
	return a, b
}
