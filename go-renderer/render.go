// Package diagram converts Apollon v2, v3 and v4 models to SVG and PDF in pure Go.
package diagram

//go:generate go -C tools/layoutgen run .

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

const primaryFonts = `font-family="&quot;Apollon Inter&quot;, Inter, `
const font = primaryFonts + `system-ui, Avenir, Helvetica, Arial, sans-serif"`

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
	// EmbedInter includes the built-in Inter faces that the labels use in SVG exports.
	// PDF always embeds subsets and ignores this option.
	EmbedInter bool
	Fonts      *Fonts
	// StrictGlyphs reports an error instead of estimating an unsupported glyph's advance.
	StrictGlyphs bool
	// PixelAlignedInk includes outward-rounded glyph bounds in text extents, as on Linux Chromium.
	PixelAlignedInk bool
}

// Render converts an Apollon model using the selected fonts and measurement options.
func (options Options) Render(raw []byte) ([]byte, error) {
	body, err := options.compose(raw, nil)
	if err != nil {
		return nil, err
	}
	return options.svg(body)
}

// compose lays out and paints the model. Regions are collected only if the
// caller passes a recorder.
func (options Options) compose(raw []byte, regions *recorder) (*drawing, error) {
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
	body := &drawing{metrics: m, regions: regions, minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
	body.includeNodes(d.Nodes, boxes)
	if err := body.includeRoutes(d.Edges, routes); err != nil {
		return nil, err
	}
	for _, i := range paintOrder(d.Nodes) {
		c := d.Nodes[i]
		drawNode(body, c, boxes[c.ID])
	}
	body.WriteString("</g><g>")
	body.origin = point{}
	if err := drawEdges(body, d, routes); err != nil {
		return nil, err
	}
	body.WriteString("</g></svg>")
	return body, nil
}

// viewport is the exported area in model coordinates.
func (out *drawing) viewport() box {
	const margin = 60
	return box{out.minX - margin, out.minY - margin, out.maxX - out.minX + 2*margin, out.maxY - out.minY + 2*margin}
}

func (options Options) svg(body *drawing) ([]byte, error) {
	view := body.viewport()
	w, h := view.w, view.h
	if w*h > 40e6 || w > 50000 || h > 50000 {
		return nil, errors.New("diagram too large")
	}
	var out bytes.Buffer
	out.Grow(body.Len() + 180)
	fmt.Fprintf(&out, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="%g %g %g %g" width="%g" height="%g" shape-rendering="geometricPrecision"><g>`, view.x, view.y, w, h, w, h)
	// The body already contains all labels and closing tags. Check it before
	// embedding font CSS or inserting geometry-only underlines.
	if options.StrictGlyphs {
		svg := io.MultiReader(bytes.NewReader(out.Bytes()), bytes.NewReader(body.Bytes()))
		if err := body.metrics.checkCoverage(svg); err != nil {
			return nil, err
		}
	}
	if options.EmbedInter {
		if err := writeInterCSS(&out, body.Bytes()); err != nil {
			return nil, err
		}
	}
	body.writeBody(&out, w, h)
	if options.Fonts != nil && len(options.Fonts.families) > 0 {
		stack := primaryFonts + strings.Join(options.Fonts.families, ", ") + ", "
		return bytes.ReplaceAll(out.Bytes(), []byte(primaryFonts), []byte(stack)), nil
	}
	return out.Bytes(), nil
}
