// Package diagram draws straight relationships through the interior waypoints stored in a model.
package diagram

import (
	"errors"
	"fmt"
	"math"
)

func linkEnd(b box, kind, h string, ps []port) (point, error) {
	if len(ps) == 1 {
		v := ps[0]
		p := v.p
		if kind != "useCase" && kind != "petriNetPlace" {
			return p.round(), nil
		}
		c := b.center()
		dx, dy := p.X-c.X, p.Y-c.Y
		scale := 1 / math.Hypot(2*dx/b.w, 2*dy/b.h)
		p = point{c.X + dx*scale, c.Y + dy*scale}
		dir := v.side
		q := p.round()
		out := dir.sign() * math.Ceil(dir.sign()*p.axis(dir.alongX()))
		if dir.alongX() {
			q.X = out
		} else {
			q.Y = out
		}
		return q, nil
	}
	d, err := named(h)
	if h == "" {
		d = top
		err = nil
	}
	if err != nil {
		return point{}, err
	}
	p, err := handlePoint(b, d, h, kind == "useCase")
	return p.round(), err
}

// Straight links store only interior waypoints. Step edges instead persist
// both endpoints as part of the manual path.
func straightLink(t intent, source, target string) (route, error) {
	a, err := linkEnd(t.src.b, source, t.e.SourceHandle, t.starts)
	if err != nil {
		return nil, err
	}
	b, err := linkEnd(t.dst.b, target, t.e.TargetHandle, t.ends)
	if err != nil {
		return nil, err
	}
	for _, p := range t.e.Data.Points {
		if math.Abs(p.X) > 1e6 || math.Abs(p.Y) > 1e6 {
			return nil, errors.New("waypoint outside bounds")
		}
	}
	if len(t.e.Data.Points) > 512 {
		return nil, errors.New("too many waypoints")
	}
	result := append(route{a}, t.e.Data.Points...)
	return append(result, b), nil
}
func midSegment(r route) (int, point) {
	var length float64
	for i := 1; i < len(r); i++ {
		length += math.Hypot(r[i].X-r[i-1].X, r[i].Y-r[i-1].Y)
	}
	left := length / 2
	for i := 1; i < len(r); i++ {
		p, q := r[i-1], r[i]
		d := math.Hypot(q.X-p.X, q.Y-p.Y)
		if d > 0 && left <= d {
			t := left / d
			return i, point{rounded(p.X + (q.X-p.X)*t), rounded(p.Y + (q.Y-p.Y)*t)}
		}
		left -= d
	}
	return 1, r[0]
}
func drawStraightLink(out *drawing, e edge, r route, stroke string) error {
	i, p := midSegment(r)
	dx, dy := r[i].X-r[i-1].X, r[i].Y-r[i-1].Y
	length := math.Hypot(dx, dy)
	ux, uy := dx/length, dy/length
	marker := segment{r[len(r)-2], r[len(r)-1]}
	tag := ""
	if e.Type == "UseCaseInclude" {
		tag = "include"
	} else if e.Type == "UseCaseExtend" {
		tag = "extend"
	}
	sep := ","
	if len(r) > 2 {
		sep = " "
	}
	write := func(op string, v point) { fmt.Fprintf(out, "%s %g%s%g", op, rounded(v.X), sep, rounded(v.Y)) }
	fmt.Fprintf(out, `<path id="%s" d="`, esc(e.ID))
	write("M", r[0])
	for k := 1; k < len(r); k++ {
		if tag != "" && k == i {
			write(" L", point{p.X - 40*ux, p.Y - 40*uy})
			gapEnd := point{p.X + 40*ux, p.Y + 40*uy}.round()
			write(" M", gapEnd)
			if k == len(r)-1 {
				marker.from = gapEnd
			}
		}
		write(" L", r[k])
	}
	fmt.Fprintf(out, `" fill="none" stroke="%s" stroke-width="%d"`, stroke, edgeStroke)
	if tag != "" {
		out.WriteString(` stroke-dasharray="10"`)
	}
	out.WriteString("/>")
	if err := drawMarker(out, e.Type, marker, stroke); err != nil {
		return err
	}
	angle := math.Atan2(dy, dx) * (180 / math.Pi)
	if math.Abs(angle) > 90 {
		angle += 180
	}
	ink := paint(e.Data.TextColor, "#000000")
	text := func(x, y float64, value, face string) {
		out.textBounds(value, x, y, 12, "middle", "bold", angle)
		fmt.Fprintf(out, `<text x="%g" y="%g" text-anchor="middle" transform="rotate(%g %g %g)" font-size="12px" font-weight="700" font-style="%s" %s fill="%s">%s</text>`, x, y+4.2, angle, x, y, face, font, ink, esc(value))
	}
	if e.Data.Label != "" && e.Type != "UseCaseGeneralization" {
		text(p.X-15*uy, p.Y+15*ux, e.Data.Label, "normal")
	}
	if tag != "" {
		text(p.X, p.Y, "<<"+tag+">>", "italic")
	}
	return nil
}

func flowLabel(out *drawing, r route, name, ink string) {
	i, p := midSegment(r)
	align := "middle"
	if r[i].X == r[i-1].X {
		p.X += 14
		p.Y += 3
		align = "start"
	} else {
		p.Y -= 14
	}
	out.textBounds(name, p.X, p.Y-4.2, 12, align, "bold", 0)
	fmt.Fprintf(out, `<text x="%g" y="%g" text-anchor="%s" font-size="12px" font-weight="700" %s fill="%s">%s</text>`, p.X, p.Y, align, font, ink, esc(name))
}
