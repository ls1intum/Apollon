// Package diagram resolves nested node positions and sizes class compartments from their contents.
package diagram

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Only allow literal CSS hex colors in presentation attributes.
func paint(s, fallback string) string {
	if s == "" {
		return fallback
	}
	if (len(s) != 4 && len(s) != 7) || s[0] != '#' || strings.Trim(s[1:], "0123456789abcdefABCDEF") != "" {
		return ""
	}
	return s
}

// Advances come from the same Inter files as the headless renderer. Text
// outside the table uses a conservative estimate. The SVG retains Unicode.
func widthOf(s string, style string) float64 {
	widths := &advancesRegular
	kern := kernRegular
	switch style {
	case "italic":
		widths = &advancesItalic
		kern = kernItalic
	case "bold":
		widths = &advancesBold
		kern = kernBold
	}
	total := 0
	var last rune
	for i, r := range s {
		if r >= 32 && r <= 126 && last >= 32 && last <= 126 {
			total += int(kern[uint16(256*last+r)])
			// Inter's contextual colon.case changes the T/colon pair by
			// -12 units in all three faces. The base pair tables disable
			// contextual alternates because they depend on the next rune.
			if last == 'T' && r == ':' && (i+1 == len(s) || s[i+1] < 'a' || s[i+1] > 'z') {
				total -= 12
			}
		}
		last = r
		if r >= 32 && r <= 255 {
			total += int(widths[r-32])
		} else {
			total += 2048
		}
	}
	return float64(total) * fontSize / 2048
}

func (c node) bounds() (box, error) {
	if c.metrics == nil {
		c.metrics = &typography{}
	}
	b := box{c.Position.X, c.Position.Y, c.Width, c.Height}
	if c.ID == "" || b.w < 2 || b.h <= 0 || b.w > 20000 || b.h > 20000 || math.Abs(b.x) > 1e6 || math.Abs(b.y) > 1e6 {
		return box{}, errors.New("invalid node geometry")
	}
	d := c.Data
	for _, s := range []string{d.StrokeColor, d.FillColor, d.TextColor} {
		if paint(s, "#000") == "" {
			return box{}, errors.New("invalid node color")
		}
	}
	switch c.Type {
	case "class", "objectName", "communicationObjectName":
		b.h = c.header() + attributeHeight*float64(len(d.Attributes)) + methodHeight*float64(len(d.Methods))
		style := face(d.IsAbstract)
		widest := c.metrics.width(d.Name, style)
		if d.Stereotype != "" {
			widest = max(widest, c.metrics.width("«"+d.Stereotype+"»", "normal"))
		}
		for _, rows := range [][]member{d.Attributes, d.Methods} {
			for _, m := range rows {
				if paint(m.FillColor, "#ffffff") == "" || paint(m.TextColor, "#000000") == "" {
					return box{}, fmt.Errorf("invalid color on member %q", m.ID)
				}
				widest = max(widest, c.metrics.width(m.Name, face(m.IsAbstract)))
			}
		}
		b.w = max(b.w, extension*math.Ceil((widest+2*padding)/extension))
	case "sfcActionTable":
		for _, row := range d.ActionRows {
			if paint(row.FillColor, "#fff") == "" || paint(row.StrokeColor, "#000") == "" || paint(row.TextColor, "#000") == "" {
				return box{}, errors.New("invalid action row color")
			}
		}
		b.h = 30 * float64(max(1, len(d.ActionRows)))
	case "sfcJump":
		b.h = 32
		b.w = 10*math.Ceil((c.metrics.width(d.Name, "normal")+8+2*padding)/10) + 12
	case "componentInterface", "deploymentInterface", "sfcTransitionBranch", "bpmnStartEvent", "bpmnIntermediateEvent", "bpmnEndEvent", "bpmnGateway", "petriNetPlace", "petriNetTransition", "activityForkNode", "activityForkNodeHorizontal", "activityInitialNode", "activityFinalNode":
		if d.Tokens < 0 {
			return box{}, errors.New("negative token count")
		}
		if b.w < 4 || b.h < 4 {
			return box{}, errors.New("symbol too small")
		}
	case "component", "componentSubsystem", "deploymentNode", "deploymentComponent", "deploymentArtifact", "sfcStart", "sfcStep", "bpmnDataObject", "bpmnDataStore", "bpmnPool", "bpmnTask", "bpmnAnnotation", "bpmnSubprocess", "bpmnCallActivity", "bpmnTransaction", "bpmnGroup", "titleAndDesctiption", "flowchartProcess", "flowchartTerminal", "flowchartFunctionCall", "flowchartDecision", "flowchartInputOutput", "syntaxTreeTerminal", "syntaxTreeNonterminal", "reachabilityGraphMarking", "package", "colorDescription", "useCase", "useCaseActor", "useCaseSystem", "activity", "activityActionNode", "activityObjectNode", "activityMergeNode", "activitySwimlane":
		if b.h < 20 || b.w < 40 {
			return box{}, errors.New("shape too small")
		}
	default:
		return box{}, fmt.Errorf("unsupported node %q", c.Type)
	}
	return b, nil
}

// Resolve parents independently of serialization order. Model coordinates
// inside a package are relative to its upper left corner.
func layout(nodes []node) (map[string]box, error) {
	index := make(map[string]int, len(nodes))
	for i, n := range nodes {
		if _, ok := index[n.ID]; ok {
			return nil, errors.New("duplicate node")
		}
		index[n.ID] = i
	}
	boxes := make(map[string]box, len(nodes))
	active := make([]bool, len(nodes))
	var place func(int) (box, error)
	place = func(i int) (box, error) {
		c := &nodes[i]
		if b, ok := boxes[c.ID]; ok {
			return b, nil
		}
		if active[i] {
			return box{}, errors.New("cyclic package hierarchy")
		}
		active[i] = true
		b, err := c.bounds()
		if err != nil {
			return box{}, err
		}
		if c.ParentID != "" {
			j, ok := index[c.ParentID]
			if !ok || (!frame(nodes[j].Type) && nodes[j].Type != "component") {
				return box{}, errors.New("missing or unsupported parent node")
			}
			parent, err := place(j)
			if err != nil {
				return box{}, err
			}
			b.x += parent.x
			b.y += parent.y
		}
		active[i] = false
		boxes[c.ID] = b
		return b, nil
	}
	for i := range nodes {
		if _, err := place(i); err != nil {
			return nil, err
		}
	}
	return boxes, nil
}

// Keep the editor's paint order for overlapping siblings and their
// neighbours. Only move a parent forward when its child precedes it.
func paintOrder(nodes []node) []int {
	index := make(map[string]int, len(nodes))
	for i, n := range nodes {
		index[n.ID] = i
	}
	order := make([]int, 0, len(nodes))
	seen := make([]bool, len(nodes))
	var add func(int)
	add = func(i int) {
		if seen[i] {
			return
		}
		seen[i] = true
		if parent := nodes[i].ParentID; parent != "" {
			add(index[parent])
		}
		order = append(order, i)
	}
	for i := range nodes {
		add(i)
	}
	return order
}

// Chromium serializes CSS translations with six significant digits.
func cssPosition(x float64) float64 {
	if x == math.Trunc(x) {
		return x
	}
	value, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'g', 6, 64), 64)
	return value
}

func drawNode(out *drawing, c node, b box) {
	out.origin = point{b.x, b.y}
	height := b.h
	if c.Type == "sfcTransitionBranch" || c.Type == "petriNetPlace" || c.Type == "petriNetTransition" {
		height += attributeHeight
	}

	fmt.Fprintf(out, `<g transform="translate(%g, %g)"><svg width="%g" height="%g" viewBox="0 0 %g %g" overflow="visible">`, b.x, b.y, b.w, height, b.w, height)
	stroke, fill, ink := paint(c.Data.StrokeColor, "#000000"), paint(c.Data.FillColor, "#ffffff"), paint(c.Data.TextColor, "#000000")
	switch c.Type {
	case "class", "objectName", "communicationObjectName":
		drawClass(out, c, b, stroke, fill, ink)
	case "petriNetPlace", "petriNetTransition":
		drawPetri(out, c, b, stroke, fill, ink)
	case "flowchartProcess", "flowchartTerminal", "flowchartFunctionCall", "flowchartDecision", "flowchartInputOutput", "syntaxTreeTerminal", "syntaxTreeNonterminal", "reachabilityGraphMarking":
		drawBlock(out, c, b, stroke, fill, ink)
	case "package":
		fmt.Fprintf(out, `<rect x="0" y="0" width="40" height="10" stroke-width="2" stroke="%s" fill="%s"/><rect x="0" y="10" width="%g" height="%g" stroke-width="2" stroke="%s" fill="%s"/>`, stroke, fill, b.w, b.h-10, stroke, fill)
		centered(out, b.w/2, 22, []string{c.Data.Name}, ink)
	case "colorDescription":
		fmt.Fprintf(out, `<path d="M 0 0 H %g V 15 H %g V %g H 0 Z" stroke-width="2" stroke="%s" fill="%s"/><path d="M %g 0 v 15 h 15 Z" stroke-width="2" stroke="%s" fill="%s"/>`, b.w-15, b.w, b.h, stroke, fill, b.w-15, stroke, fill)
		centered(out, b.w/2, b.h/2, []string{c.Data.Name}, ink)
	case "useCase":
		fmt.Fprintf(out, `<ellipse cx="%g" cy="%g" rx="%g" ry="%g" stroke="%s" fill="%s" stroke-width="2"/>`, b.w/2, b.h/2, b.w/2, b.h/2, stroke, fill)
		centered(out, b.w/2, b.h/2, c.metrics.ellipseLines(c.Data.Name, b), ink)
	case "component", "componentSubsystem", "componentInterface", "deploymentNode", "deploymentComponent", "deploymentInterface", "deploymentArtifact":
		drawComponent(out, c, b, stroke, fill, ink)
	case "sfcStep", "sfcJump", "sfcTransitionBranch", "sfcStart", "sfcActionTable":
		drawSFC(out, c, b, stroke, fill, ink)
	case "titleAndDesctiption":
		drawTitle(out, c, b)
	default:
		if strings.HasPrefix(c.Type, "bpmn") {
			drawBPMN(out, c, b, stroke, fill, ink)
		} else {
			drawSymbol(out, c, b, stroke, fill, ink)
		}
	}
	out.WriteString("</svg></g>")
}

const lineHeight = 19

func centered(out *drawing, x, y float64, lines []string, ink string) {
	fmt.Fprintf(out, `<text x="%g" y="%g" text-anchor="middle" font-size="%dpx" font-weight="600" %s fill="%s">`, x, y, fontSize, font, ink)
	for i, l := range lines {
		out.textBounds(strings.TrimSpace(l), x, y+float64(2*i+1-len(lines))*lineHeight/2, fontSize, "middle", "bold", 0)
		fmt.Fprintf(out, `<tspan x="%g" y="%g">%s</tspan>`, x, y+5.6+float64(2*i+1-len(lines))*lineHeight/2, esc(l))
	}
	out.WriteString("</text>")
}
func drawClass(out *drawing, c node, b box, stroke, fill, ink string) {
	head := c.header()
	fmt.Fprintf(out, `<g data-apollon-element-id="%s"><rect stroke="%s" fill="#ffffff" stroke-width="2" x="0" y="0" width="%g" height="%g"/><rect x="1" y="1" width="%g" height="%g" fill="%s"/>`, esc(c.ID), stroke, b.w, b.h, b.w-2, head-1, fill)
	fmt.Fprintf(out, `<text x="%g" y="%g" fill="%s" text-anchor="middle" font-weight="bold" %s font-size="%dpx">`, b.w/2, head/2, ink, font, fontSize)
	y := head/2 + 5.6
	if st := c.Data.Stereotype; st != "" {
		out.textBounds("«"+st+"»", b.w/2, 16, 13.6, "middle", "bold", 0)
		fmt.Fprintf(out, `<tspan x="%g" font-size="13.6px" y="20.76">«%s»</tspan>`, b.w/2, esc(st))
		y = 39.6
	}
	out.textBounds(c.Data.Name, b.w/2, y-5.6, fontSize, "middle", "bold", 0)
	fmt.Fprintf(out, `<tspan x="%g" font-style="%s" y="%g">%s</tspan></text>`, b.w/2, face(c.Data.IsAbstract), y, esc(c.Data.Name))
	if c.Type != "class" && c.Data.Name != "" {
		out.underlines = append(out.underlines, underline{out.Len(), b.w / 2, y + 4, c.Data.Name, ink})
	}
	out.WriteString("</g>")
	for k, rows := range [][]member{c.Data.Attributes, c.Data.Methods} {
		if c.Type != "class" && len(rows) == 0 {
			continue
		}
		h := []int{attributeHeight, methodHeight}[k]
		fmt.Fprintf(out, `<line x1="0" x2="%g" y1="%g" y2="%g" stroke="%s" stroke-width="2"/><g transform="translate(0, %g)">`, b.w, head, head, stroke, head)
		for i, m := range rows {
			out.textBounds(m.Name, padding, head+float64(h*i)+float64(h)/2, fontSize, "start", face(m.IsAbstract), 0)
			fmt.Fprintf(out, `<g data-apollon-element-id="%s"><rect x="1" y="%d" width="%g" height="%d" fill="%s"/>`, esc(m.ID), h*i+1, b.w-2, h-2, paint(m.FillColor, "#ffffff"))
			fmt.Fprintf(out, `<text x="%d" y="%g" fill="%s" text-anchor="start" font-weight="400" %s font-style="%s" font-size="%dpx">%s</text></g>`, padding, float64(h*i)+float64(h)/2+5.6, paint(m.TextColor, "#000000"), font, face(m.IsAbstract), fontSize, esc(m.Name))
		}
		out.WriteString("</g>")
		head += float64(h * len(rows))
	}
}

func drawTitle(out *drawing, c node, b box) {
	fmt.Fprintf(out, `<rect x="5" y="5" width="%g" height="%g" stroke="#000000" stroke-width="2" fill="#ffffff"/><line x1="5" x2="%g" y1="40" y2="40" stroke="#000000" stroke-width="2"/>`, b.w-10, b.h-10, b.w-5)
	out.text(c.Data.Title, b.w/2, 25, 16, "bold", "middle", "#000000")
	for i, line := range c.metrics.wrap(c.Data.Description, (b.w-20)*16/14, max(1, int((b.h-62)/18)), "normal") {
		y := 52 + 18*i
		out.textBounds(line, 10, float64(y)+6.3, 14, "start", "normal", 0)
		fmt.Fprintf(out, `<text x="10" y="%d" font-size="14px" fill="#000000" alignment-baseline="hanging" font-weight="400" %s>%s</text>`, y, font, esc(line))
	}
}
