// Package diagram converts Apollon v4 models to SVG and PDF in pure Go.
package diagram

//go:generate go -C tools/layoutgen run .

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

type point struct{ X, Y float64 }
type member struct {
	ID, Name, FillColor, TextColor string
	IsAbstract                     bool
}
type lane struct {
	ID, Name string
	Size     float64
}
type actionRow struct{ Identifier, Name, FillColor, StrokeColor, TextColor string }
type message struct{ Text, Direction string }
type node struct {
	labelSide          string
	metrics            *typography
	ID, Type, ParentID string
	Position           point
	Width, Height      float64
	Data               struct {
		Tokens                                                  int
		EventType, GatewayType, TaskType, Marker                string
		Title, Description                                      string
		IsComponentHeaderShown, IsComponentSubsystemHeaderShown bool
		ActionRows                                              []actionRow
		Capacity                                                json.RawMessage
		IsInitialMarking, ShowHint                              bool
		Name, Stereotype, Orientation                           string
		Lanes                                                   []lane
		IsAbstract                                              bool
		Attributes, Methods                                     []member
		FillColor, StrokeColor, TextColor                       string
	}
}
type anchor struct {
	Side  string
	Ratio float64
}
type edge struct {
	socketRadius                                         float64
	reducedSocket                                        bool
	ID, Type, Source, Target, SourceHandle, TargetHandle string
	Data                                                 struct {
		IsManuallyLayouted                                                   *bool
		Messages                                                             []message
		Points                                                               []point
		Label, StrokeColor, TextColor                                        string
		SourceAnchor, TargetAnchor                                           *anchor
		Name, SourceRole, TargetRole, SourceMultiplicity, TargetMultiplicity string
	}
}
type diagram struct {
	Type, Version string
	Nodes         []node
	Edges         []edge
}
type box struct{ x, y, w, h float64 }

const font = `font-family="&quot;Apollon Inter&quot;, Inter, system-ui, Avenir, Helvetica, Arial, sans-serif"`

func parse(raw []byte) (diagram, error) {
	var d diagram
	if len(raw) > 4194304 {
		return d, errors.New("input exceeds 4 MiB")
	}
	var outer struct{ Model json.RawMessage }
	if err := json.Unmarshal(raw, &outer); err != nil {
		return d, err
	}
	if body := outer.Model; len(body) > 0 {
		if body[0] == '"' {
			var s string
			if err := json.Unmarshal(body, &s); err != nil {
				return d, err
			}
			raw = []byte(s)
		} else {
			raw = body
		}
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return d, err
	}
	spec, ok := notations[d.Type]
	if !ok || !strings.HasPrefix(d.Version, "4.") {
		return d, errors.New("unsupported Apollon diagram type or version")
	}
	if len(d.Nodes) == 0 || len(d.Nodes) > 1000 || len(d.Edges) > 2000 {
		return d, errors.New("unsupported node or edge count")
	}
	if d.Type == "BPMN" {
		if err := d.removePoolMetadata(); err != nil {
			return d, err
		}
	}
	// Older Artemis imports use the object notation for communication nodes.
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if d.Type == "CommunicationDiagram" && n.Type == "objectName" {
			n.Type = "communicationObjectName"
		}
		if n.Type != "titleAndDesctiption" && n.Type != "colorDescription" && !slices.Contains(spec.nodes, n.Type) {
			return d, fmt.Errorf("unsupported %s node %q", d.Type, n.Type)
		}
	}
	for i := range d.Edges {
		e := &d.Edges[i]
		if !slices.Contains(spec.edges, e.Type) {
			return d, fmt.Errorf("unsupported %s edge %q", d.Type, e.Type)
		}
		if spec.straight && (strings.HasPrefix(d.Version, "4.0.") || strings.HasPrefix(d.Version, "4.1.")) {
			e.Data.Points = nil
		}
	}
	// Early v4 exports used capitalized keywords and encoded abstractness as a stereotype.
	for i := range d.Nodes {
		c := &d.Nodes[i].Data
		if d.Nodes[i].Type == "deploymentNode" {
			continue
		}
		switch c.Stereotype {
		case "Abstract":
			c.IsAbstract = true
			c.Stereotype = ""
		case "Interface", "Enumeration", "interface", "enumeration":
			c.IsAbstract = false
			c.Stereotype = strings.ToLower(c.Stereotype)
		case "":
		default:
			return d, errors.New("unsupported stereotype")
		}
	}
	return d, nil
}

func esc(s string) string {
	var out bytes.Buffer
	_ = xml.EscapeText(&out, []byte(s))
	return out.String()
}
func face(italic bool) string {
	if italic {
		return "italic"
	}
	return "normal"
}
func (c node) header() float64 {
	if c.Data.Stereotype != "" {
		return stereotypeHeight
	}
	return headerHeight
}

// Render accepts raw model JSON, {"model":{...}} or Artemis' {"model":"..."}.
// It exports a standalone SVG with external Inter fonts, equivalent in intent to embedFonts=false.
func Render(raw []byte) ([]byte, error) { return Options{}.Render(raw) }

// Options configures font selection for one independent rendering.
type Options struct {
	Fonts *Fonts
	// StrictGlyphs reports an error instead of estimating an unsupported glyph's advance.
	StrictGlyphs bool
	// PixelAlignedInk includes outward-rounded glyph bounds in text extents, as on Linux Chromium.
	PixelAlignedInk bool
}

// Render converts a v4 model using the selected fonts and measurement options.
func (options Options) Render(raw []byte) ([]byte, error) {
	d, err := parse(raw)
	if err != nil {
		return nil, err
	}

	m := &typography{fonts: options.Fonts, pixelAlignedInk: options.PixelAlignedInk}
	for i := range d.Nodes {
		d.Nodes[i].metrics = m
	}
	boxes, err := layout(d.Nodes)
	if err != nil {
		return nil, err
	}
	routes, err := plan(d, boxes)
	if err != nil {
		return nil, err
	}
	resolveInterfaces(d, boxes, routes)
	// React Flow routes with the model's dimensions. Its nested SVGs
	// paint at the measured integer size and the serialized CSS offset.
	for id, b := range boxes {
		boxes[id] = box{cssPosition(b.x), cssPosition(b.y), rounded(b.w), rounded(b.h)}
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, c := range d.Nodes {
		b := boxes[c.ID]
		if c.Type == "reachabilityGraphMarking" && c.Data.IsInitialMarking {
			minX = min(minX, b.x-50)
			minY = min(minY, b.y-50)
		}
		if c.Type == "petriNetPlace" || c.Type == "petriNetTransition" {
			maxY = max(maxY, b.y+b.h+25)
			if capacity := c.capacity(); capacity != "" {
				minY = min(minY, b.y-18)
				_, right := m.centeredBounds(capacity, "normal")
				maxX = max(maxX, b.x+b.w+8+right)
			}
		}
		if c.Type == "titleAndDesctiption" {
			// The title card's visible border is inset by five on every side.
			b = box{b.x + 5, b.y + 5, b.w - 10, b.h - 10}
		}
		if c.Type == "useCaseActor" {
			b = m.actorBounds(b, c.Data.Name)
		}
		if c.Type == "activitySwimlane" && c.Data.Orientation == "horizontal" {
			for _, l := range c.Data.Lanes {
				left, _ := m.centeredBounds(l.Name, "normal")
				minX = min(minX, b.x+15+left)
			}
		}
		minX = math.Min(minX, b.x)
		minY = math.Min(minY, b.y)
		maxX = math.Max(maxX, b.x+b.w)
		maxY = math.Max(maxY, b.y+b.h)
	}
	for i, r := range routes {
		if len(r) < 2 {
			return nil, fmt.Errorf("collapsed route %q", d.Edges[i].ID)
		}
		// A short final leg can leave its arrowhead outside the node and
		// bend extents. Include the same painted points as the editor.
		expand := func(p point) {
			minX = min(minX, p.X-1)
			minY = min(minY, p.Y-1)
			maxX = max(maxX, p.X+1)
			maxY = max(maxY, p.Y+1)
		}
		for _, p := range r[1 : len(r)-1] {
			expand(p)
		}
		last := len(r) - 1
		for _, p := range markerPoints(d.Edges[i].Type, segment{r[last-1], r[last]}) {
			expand(p)
		}
	}
	// Frame interiors may host labels. Only solid nodes obstruct them.
	obstacles := make([]box, 0, len(d.Nodes))
	for _, n := range d.Nodes {
		if !frame(n.Type) {
			obstacles = append(obstacles, boxes[n.ID])
		}
	}
	body := drawing{metrics: m, obstacles: obstacles, minX: minX, minY: minY, maxX: maxX, maxY: maxY}
	for _, i := range paintOrder(d.Nodes) {
		c := d.Nodes[i]
		drawNode(&body, c, boxes[c.ID])
	}
	body.WriteString("</g><g>")
	body.origin = point{}
	if err := drawEdges(&body, d.Edges, routes); err != nil {
		return nil, err
	}
	body.WriteString("</g></svg>")
	minX, minY, maxX, maxY = body.minX, body.minY, body.maxX, body.maxY
	const margin = 60
	w, h := maxX-minX+2*margin, maxY-minY+2*margin
	if w*h > 40e6 || w > 50000 || h > 50000 {
		return nil, errors.New("diagram too large")
	}
	var out bytes.Buffer
	out.Grow(body.Len() + 180)
	fmt.Fprintf(&out, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="%g %g %g %g" width="%g" height="%g" shape-rendering="geometricPrecision"><g>`, minX-margin, minY-margin, w, h, w, h)
	body.writeBody(&out, w, h)
	if options.StrictGlyphs {
		if err := m.checkCoverage(out.Bytes()); err != nil {
			return nil, err
		}
	}
	if options.Fonts != nil && len(options.Fonts.families) > 0 {
		stack := strings.Join(options.Fonts.families, ", ")
		return bytes.ReplaceAll(out.Bytes(), []byte(font), []byte(`font-family="`+stack+`, `+strings.TrimPrefix(font, `font-family="`))), nil
	}
	return out.Bytes(), nil
}
