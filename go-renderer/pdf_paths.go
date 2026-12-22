// Package diagram converts SVG paths and transforms to cubic PDF paths.
package diagram

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	tokenize "github.com/tdewolff/parse/v2"
)

type pathData string

func (d *pathData) trim() { *d = pathData(strings.TrimLeft(string(*d), " ,\n\t\r")) }
func (d *pathData) next() float64 {
	d.trim()
	n := tokenize.Number([]byte(*d))
	if n == 0 {
		return math.NaN()
	}
	value, err := strconv.ParseFloat(string((*d)[:n]), 64)
	*d = (*d)[n:]
	if err != nil {
		return math.NaN()
	}
	return value
}

func (p *pdfPage) transform(s string) error {
	for s != "" {
		op, rest, _ := strings.Cut(s, "(")
		args, tail, ok := strings.Cut(rest, ")")
		if !ok {
			return fmt.Errorf("invalid transform %q", s)
		}
		v := pathData(args)
		a := v.next()
		switch strings.TrimSpace(op) {
		case "translate":
			b := 0.
			if len(v) > 0 {
				b = v.next()
			}
			p.numbers("cm", 1, 0, 0, 1, a, b)
		case "scale":
			b := a
			if len(v) > 0 {
				b = v.next()
			}
			p.numbers("cm", a, 0, 0, b, 0, 0)
		case "rotate":
			x, y := 0., 0.
			if len(v) > 0 {
				x, y = v.next(), v.next()
			}
			sin, cos := math.Sincos(a * math.Pi / 180)
			p.numbers("cm", cos, sin, -sin, cos, x-x*cos+y*sin, y-x*sin-y*cos)
		default:
			return fmt.Errorf("unsupported transform %q", op)
		}
		s = strings.TrimSpace(tail)
	}
	return nil
}

func (p *pdfPage) rectangle(e svgElement) {
	x, y, w, h := e.x, e.y, e.w, e.h
	rx, ry := e.rx, e.ry
	if rx == 0 && ry == 0 {
		p.numbers("re", x, y, w, h)
		return
	}
	if rx == 0 {
		rx = ry
	}
	if ry == 0 {
		ry = rx
	}
	rx, ry = min(rx, w/2), min(ry, h/2)
	const quarter = math.Pi / 2
	p.numbers("m", x+rx, y)
	p.numbers("l", x+w-rx, y)
	p.arc(x+w-rx, y+ry, rx, ry, -quarter, quarter)
	p.numbers("l", x+w, y+h-ry)
	p.arc(x+w-rx, y+h-ry, rx, ry, 0, quarter)
	p.numbers("l", x+rx, y+h)
	p.arc(x+rx, y+h-ry, rx, ry, quarter, quarter)
	p.numbers("l", x, y+ry)
	p.arc(x+rx, y+ry, rx, ry, math.Pi, quarter)
	p.WriteString("h\n")
}

// Approximate each arc with cubic segments spanning at most a quarter turn.
func (p *pdfPage) arc(cx, cy, rx, ry, angle, sweep float64) {
	count := int(math.Ceil(math.Abs(sweep) / (math.Pi / 2)))
	step := sweep / float64(count)
	k := 4 * math.Tan(step/4) / 3
	for i := 0; i < count; i++ {
		a, b := math.Sincos(angle)
		angle += step
		c, d := math.Sincos(angle)
		p.numbers("c", cx+rx*(b-k*a), cy+ry*(a+k*b), cx+rx*(d+k*c), cy+ry*(c-k*d), cx+rx*d, cy+ry*c)
	}
}

// Convert endpoint arcs to center form. All noncircular arcs emitted by
// Apollon have horizontal and vertical axes, even when rotated by 180°.
func (p *pdfPage) endpointArc(x0, y0, rx, ry, rotation, large, sweep, x, y float64) error {
	if x0 == x && y0 == y {
		return nil
	}
	if rx == 0 || ry == 0 {
		p.numbers("l", x, y)
		return nil
	}
	if rx != ry && math.Mod(rotation, 180) != 0 {
		return fmt.Errorf("unsupported ellipse rotation %g", rotation)
	}
	dx, dy := (x0-x)/(2*rx), (y0-y)/(2*ry)
	length := dx*dx + dy*dy
	if length > 1 {
		scale := math.Sqrt(length)
		rx *= scale
		ry *= scale
		length = 1
	}
	k := math.Sqrt((1 - length) / length)
	if large == sweep {
		k = -k
	}
	cx, cy := (x0+x)/2+k*dy*rx, (y0+y)/2-k*dx*ry
	start := math.Atan2((y0-cy)/ry, (x0-cx)/rx)
	delta := math.Atan2((y-cy)/ry, (x-cx)/rx) - start
	if delta < 0 && sweep == 1 {
		delta += 2 * math.Pi
	}
	if delta > 0 && sweep == 0 {
		delta -= 2 * math.Pi
	}
	p.arc(cx, cy, rx, ry, start, delta)
	return nil
}

func (p *pdfPage) path(value string) error {
	d := pathData(value)
	var op byte
	var x, y, startX, startY float64
	for {
		d.trim()
		if len(d) == 0 {
			return nil
		}
		if ch := d[0]; ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' {
			op = ch
			d = d[1:]
		}
		ox, oy := 0., 0.
		if op >= 'a' {
			ox, oy = x, y
		}
		coord := func() (float64, float64) { return ox + d.next(), oy + d.next() }
		switch op {
		case 'M', 'm':
			x, y = coord()
			startX, startY = x, y
			p.numbers("m", x, y)
			// Subsequent coordinate pairs after M/m are implicit L/l.
			if op == 'M' {
				op = 'L'
			} else {
				op = 'l'
			}
		case 'L', 'l':
			x, y = coord()
			p.numbers("l", x, y)
		case 'H', 'h':
			x = ox + d.next()
			p.numbers("l", x, y)
		case 'V', 'v':
			y = oy + d.next()
			p.numbers("l", x, y)
		case 'Q', 'q':
			a, b := coord()
			u, v := coord()
			p.numbers("c", (x+2*a)/3, (y+2*b)/3, (u+2*a)/3, (v+2*b)/3, u, v)
			x, y = u, v
		case 'C', 'c':
			a, b := coord()
			c, f := coord()
			x, y = coord()
			p.numbers("c", a, b, c, f, x, y)
		case 'A', 'a':
			rx, ry, angle, large, sweep := d.next(), d.next(), d.next(), d.next(), d.next()
			u, v := coord()
			if err := p.endpointArc(x, y, rx, ry, angle, large, sweep, u, v); err != nil {
				return err
			}
			x, y = u, v
		case 'Z', 'z':
			p.WriteString("h\n")
			x, y = startX, startY
			op = 0
		default:
			return fmt.Errorf("unsupported path operation %q", op)
		}
		if math.IsNaN(x) || math.IsNaN(y) {
			return fmt.Errorf("invalid path %q", value)
		}
	}
}
