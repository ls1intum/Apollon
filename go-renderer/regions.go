// Package diagram exposes the painted geometry so that native viewers can highlight and select elements.
package diagram

import (
	"math"
	"slices"
)

// RegionKind tells what a region belongs to.
type RegionKind string

const (
	NodeRegion   RegionKind = "node"
	MemberRegion RegionKind = "member"
	EdgeRegion   RegionKind = "edge"
)

// Rect is an area on the PDF page in points. The origin is the top left corner.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"width"`
	H float64 `json:"height"`
}

// Point is a position on the PDF page in points.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Region is the area of one model element. Nodes and members have a rectangle,
// relationships have the points of their line.
type Region struct {
	ID     string     `json:"id"`
	Kind   RegionKind `json:"kind"`
	Label  string     `json:"label,omitempty"`
	Rect   *Rect      `json:"rect,omitempty"`
	Points []Point    `json:"points,omitempty"`
}

// View is a rendered PDF page with the regions of its elements in paint order.
// Parents come before their children and relationships come last.
type View struct {
	PDF           []byte
	Width, Height float64
	Regions       []Region
}

type recorder struct{ regions []Region }

func (r *recorder) addEdge(e edge, path route) {
	points := make([]Point, len(path))
	for i, p := range path {
		points[i] = Point(p)
	}
	r.add(Region{ID: e.ID, Kind: EdgeRegion, Label: e.Data.Label, Points: points})
}

func (r *recorder) add(region Region) {
	if region.ID != "" {
		r.regions = append(r.regions, region)
	}
}

// The editor's neutral colors in its dark theme. All other colors stay as the
// author chose them. An explicit black or white is treated like the default.
var darkColors = map[string]string{
	"#000000": "#ffffff", "#000": "#ffffff",
	"#ffffff": "#13161c", "#fff": "#13161c",
}

// RenderView renders a PDF page together with the regions of all elements.
func (options Options) RenderView(raw []byte, dark bool) (*View, error) {
	fonts, err := options.pdfFonts()
	if err != nil {
		return nil, err
	}
	options.Fonts = fonts
	options.EmbedInter = false
	var found recorder
	body, err := options.compose(raw, &found)
	if err != nil {
		return nil, err
	}
	svg, err := options.svg(body)
	if err != nil {
		return nil, err
	}
	var colors map[string]string
	if dark {
		colors = darkColors
	}
	page, err := convertPDF(svg, fonts, colors)
	if err != nil {
		return nil, err
	}
	pdf, err := page.finish()
	if err != nil {
		return nil, err
	}
	area := body.viewport()
	scale := page.width / area.w
	for i := range found.regions {
		found.regions[i].toPage(area, scale)
	}
	return &View{PDF: pdf, Width: page.width, Height: page.height, Regions: found.regions}, nil
}

func (r *Region) toPage(area box, scale float64) {
	if r.Rect != nil {
		*r.Rect = Rect{(r.Rect.X - area.x) * scale, (r.Rect.Y - area.y) * scale, r.Rect.W * scale, r.Rect.H * scale}
	}
	for i, p := range r.Points {
		r.Points[i] = Point{(p.X - area.x) * scale, (p.Y - area.y) * scale}
	}
}

// HitTest returns the ID of the element at a point on the page, or an empty string.
// Members win over their node. A relationship within the tolerance wins over a
// container around it, but not over another node at that point.
func (v *View) HitTest(x, y, tolerance float64) string {
	p := point{x, y}
	var node *Region
	for i := range slices.Backward(v.Regions) {
		r := &v.Regions[i]
		if r.Rect == nil || !r.Rect.contains(p) {
			continue
		}
		if r.Kind == MemberRegion {
			return r.ID
		}
		if node == nil {
			node = r
		}
	}
	if node != nil && !v.isContainer(node) {
		return node.ID
	}
	id, nearest := "", tolerance
	for _, r := range v.Regions {
		if d := r.distance(p); d <= nearest {
			id, nearest = r.ID, d
		}
	}
	if id == "" && node != nil {
		id = node.ID
	}
	return id
}

func (r Rect) contains(p point) bool {
	return p.X >= r.X && p.X <= r.X+r.W && p.Y >= r.Y && p.Y <= r.Y+r.H
}

func (v *View) isContainer(outer *Region) bool {
	for i := range v.Regions {
		r := &v.Regions[i]
		if r != outer && r.Kind == NodeRegion && outer.Rect.contains(point{r.Rect.X, r.Rect.Y}) && outer.Rect.contains(point{r.Rect.X + r.Rect.W, r.Rect.Y + r.Rect.H}) {
			return true
		}
	}
	return false
}

// distance is infinite for everything but relationships.
func (r *Region) distance(p point) float64 {
	best := math.Inf(1)
	for i := 1; i < len(r.Points); i++ {
		a, b := r.Points[i-1], r.Points[i]
		dx, dy := b.X-a.X, b.Y-a.Y
		t := 0.
		if length := dx*dx + dy*dy; length > 0 {
			t = max(0, min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/length))
		}
		best = min(best, math.Hypot(p.X-a.X-t*dx, p.Y-a.Y-t*dy))
	}
	return best
}

func (c node) label() string {
	if c.Data.Name != "" {
		return c.Data.Name
	}
	return c.Data.Title
}
