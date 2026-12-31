// Package diagram translates the renderer's own SVG operators to PDF graphics.
package diagram

import (
	"fmt"
	"html"
	"io"
	"math"
	"strconv"
	"strings"

	tokenize "github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/xml"
)

type svgStyle struct {
	hanging, overline    bool
	fill, stroke, anchor string
	size, weight, miter  float64
	cap, join            float64
	dashed, bold, italic bool
}

type svgElement struct {
	svgStyle
	tag, transform, viewBox, path string
	x, y, x2, y2, w, h, rx, ry    float64
}

// Only the closed vocabulary emitted by Render is accepted. This is not a
// parser for user-supplied SVG, stylesheets or external resources.
func (p *pdfPage) convert(svg []byte) error {
	lexer := xml.NewLexer(tokenize.NewInputBytes(svg))
	stack := make([]svgElement, 1, 16)
	stack[0].svgStyle = svgStyle{fill: "#000", stroke: "none", size: fontSize, weight: 1, miter: 4}
	var e svgElement
	var spans pdfSpans
	for {
		token, data := lexer.Next()
		switch token {
		case xml.ErrorToken:
			if lexer.Err() == io.EOF && len(stack) == 1 && p.width > 0 {
				return nil
			}
			return fmt.Errorf("invalid internal SVG: %w", lexer.Err())
		case xml.StartTagToken:
			e = svgElement{tag: string(lexer.Text()), svgStyle: stack[len(stack)-1].svgStyle}
		case xml.AttributeToken:
			val := lexer.AttrVal()
			if len(val) < 2 {
				return fmt.Errorf("malformed SVG attribute %s", lexer.Text())
			}
			if err := e.attribute(string(lexer.Text()), string(val[1:len(val)-1])); err != nil {
				return err
			}
		case xml.StartTagCloseToken, xml.StartTagCloseVoidToken:
			if err := p.draw(e); err != nil {
				return err
			}
			if token == xml.StartTagCloseToken {
				stack = append(stack, e)
			} else if e.transform != "" {
				p.WriteString("Q\n")
			}
		case xml.EndTagToken:
			current := &stack[len(stack)-1]
			if current.tag == "text" {
				if err := spans.paint(p); err != nil {
					return err
				}
			}
			if current.transform != "" {
				p.WriteString("Q\n")
			}
			stack = stack[:len(stack)-1]
		case xml.TextToken:
			current := &stack[len(stack)-1]
			switch current.tag {
			case "tspan":
				spans.add(current, html.UnescapeString(string(data)))
			case "text":
				text := svgText(html.UnescapeString(string(data)))
				if err := p.label(current.svgStyle, current.x, current.y, text); err != nil {
					return err
				}
			}
		}
	}
}

func (e *svgElement) attribute(key, value string) error {
	number := e.coordinate(key)
	if number == nil {
		switch key {
		case "transform":
			e.transform = value
		case "viewBox":
			e.viewBox = value
		case "fill":
			e.fill = value
		case "stroke":
			e.stroke = value
		case "stroke-width":
			number = &e.weight
		case "stroke-miterlimit":
			number = &e.miter
		case "stroke-linecap":
			e.cap = map[string]float64{"round": 1, "square": 2}[value]
		case "stroke-linejoin":
			e.join = map[string]float64{"round": 1, "bevel": 2}[value]
		case "stroke-dasharray":
			e.dashed = value == "10"
		case "font-weight":
			e.bold = value == "bold" || value == "600" || value == "700"
		case "font-style":
			e.italic = value == "italic"
		case "font-size":
			number = &e.size
			value = strings.TrimSuffix(value, "px")
		case "alignment-baseline":
			e.hanging = value == "hanging"
		case "text-decoration":
			e.overline = value == "overline"
		case "text-anchor":
			e.anchor = value
		case "points", "d":
			e.path = value
		case "id", "xmlns", "data-apollon-element-id", "shape-rendering", "font-family", "overflow":
		default:
			return fmt.Errorf("unsupported SVG attribute %q", key)
		}
	}
	if number != nil {
		v, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("invalid SVG number %q", value)
		}
		*number = v
	}
	return nil
}

// Coordinate aliases are valid only in the SVG vocabulary emitted by this renderer.
func (e *svgElement) coordinate(key string) *float64 {
	switch key {
	case "x", "x1", "cx":
		return &e.x
	case "y", "y1", "cy":
		return &e.y
	case "x2":
		return &e.x2
	case "y2":
		return &e.y2
	case "width":
		return &e.w
	case "height":
		return &e.h
	case "rx", "r":
		return &e.rx
	case "ry":
		return &e.ry
	}
	return nil
}

func (p *pdfPage) color(hex, op string) {
	if p.colors != nil {
		if themed, ok := p.colors[strings.ToLower(hex)]; ok {
			hex = themed
		}
	}
	if hex == "#000000" || hex == "#000" {
		p.WriteString("0 0 0 " + op + "\n")
		return
	}
	if hex == "#ffffff" || hex == "#fff" {
		p.WriteString("1 1 1 " + op + "\n")
		return
	}
	value, _ := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if len(hex) == 4 {
		p.numbers(op, float64(value>>8)/15, float64(value>>4&15)/15, float64(value&15)/15)
	} else {
		p.numbers(op, float64(value>>16)/255, float64(value>>8&255)/255, float64(value&255)/255)
	}
}

func (p *pdfPage) draw(e svgElement) error {
	if e.transform != "" {
		p.WriteString("q\n")
		if err := p.transform(e.transform); err != nil {
			return err
		}
	}
	switch e.tag {
	case "svg":
		// Nested node viewports use the same local units as the enclosing SVG.
		if p.width == 0 {
			v := pathData(e.viewBox)
			left, top, w, h := v.next(), v.next(), v.next(), v.next()
			if !(w > 0 && h > 0) {
				return fmt.Errorf("invalid PDF page")
			}
			scale := min(1., 14400/max(w, h))
			p.width, p.height = w*scale, h*scale
			if p.colors != nil {
				// PDF viewers assume white paper, so a theme needs its own background.
				p.color("#ffffff", "rg")
				p.numbers("re", 0, 0, p.width, p.height)
				p.WriteString("f\n")
			}
			p.numbers("cm", scale, 0, 0, -scale, -left*scale, (top+h)*scale)
		}
		return nil
	case "g", "text", "tspan":
		return nil
	case "line":
		e.fill = "none"
	}
	fill, stroke := e.fill != "none", e.stroke != "none" && e.weight > 0
	if !stroke && !fill {
		return nil
	}
	if fill {
		p.color(e.fill, "rg")
	}
	if stroke {
		p.color(e.stroke, "RG")
		p.numbers("w", e.weight)
		p.numbers("J", e.cap)
		p.numbers("j", e.join)
		p.numbers("M", e.miter)
		if e.dashed {
			p.WriteString("[10] 0 d\n")
		} else {
			p.WriteString("[] 0 d\n")
		}
	}
	if err := p.shapePath(e); err != nil {
		return err
	}
	switch {
	case fill && stroke:
		p.WriteString("B\n")
	case stroke:
		p.WriteString("S\n")
	default:
		p.WriteString("f\n")
	}
	return nil
}

func (p *pdfPage) shapePath(e svgElement) error {
	switch e.tag {
	case "rect":
		p.rectangle(e)
	case "circle", "ellipse":
		if e.tag == "circle" {
			e.ry = e.rx
		}
		p.numbers("m", e.x+e.rx, e.y)
		p.arc(e.x, e.y, e.rx, e.ry, 0, math.Pi*2)
		p.WriteString("h\n")
	case "line":
		p.numbers("m", e.x, e.y)
		p.numbers("l", e.x2, e.y2)
	case "path", "polyline", "polygon":
		path := e.path
		if e.tag != "path" {
			path = "M" + path
		}
		if err := p.path(path); err != nil {
			return err
		}
		if e.tag == "polygon" {
			p.WriteString("h\n")
		}
	default:
		return fmt.Errorf("unknown PDF shape %q", e.tag)
	}
	return nil
}
