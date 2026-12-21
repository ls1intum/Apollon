// Package diagram validates each model against the node and relationship types of its notation.
package diagram

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type notation struct {
	nodes, edges []string
	straight     bool // Straight links store only interior waypoints.
}

var notations = map[string]notation{
	diagramCommunicationDiagram: {
		nodes: []string{nodeCommunicationObjectName},
		edges: []string{edgeCommunicationLink},
	},
	diagramComponentDiagram: {
		nodes: []string{nodeComponent, nodeComponentInterface, nodeComponentSubsystem},
		edges: []string{edgeComponentDependency, edgeComponentProvidedInterface, edgeComponentRequiredInterface, edgeComponentRequiredQuarterInterface, edgeComponentRequiredThreeQuarterInterface},
	},
	diagramDeploymentDiagram: {
		nodes: []string{nodeDeploymentNode, nodeDeploymentComponent, nodeDeploymentArtifact, nodeDeploymentInterface},
		edges: []string{edgeDeploymentDependency, edgeDeploymentAssociation, edgeDeploymentProvidedInterface, edgeDeploymentRequiredInterface, edgeDeploymentRequiredQuarterInterface, edgeDeploymentRequiredThreeQuarterInterface},
	},
	diagramBPMN: {
		nodes: []string{nodeBpmnPool, nodeBpmnTask, nodeBpmnStartEvent, nodeBpmnIntermediateEvent, nodeBpmnEndEvent, nodeBpmnGateway, nodeBpmnAnnotation, nodeBpmnGroup, nodeBpmnDataObject, nodeBpmnDataStore, nodeBpmnTransaction, nodeBpmnCallActivity, nodeBpmnSubprocess},
		edges: []string{edgeBPMNSequenceFlow, edgeBPMNMessageFlow, edgeBPMNAssociationFlow, edgeBPMNDataAssociationFlow},
	},
	diagramSfc: {
		nodes: []string{nodeSfcStart, nodeSfcStep, nodeSfcActionTable, nodeSfcTransitionBranch, nodeSfcJump},
		edges: []string{edgeSfcDiagramEdge},
	},
	diagramClassDiagram: {
		nodes: []string{nodeClass, nodePackage, nodeUseCase},
		edges: []string{edgeClassAggregation, edgeClassInheritance, edgeClassRealization, edgeClassComposition, edgeClassBidirectional, edgeClassUnidirectional, edgeClassDependency},
	},
	diagramObjectDiagram: {
		nodes: []string{nodeObjectName},
		edges: []string{edgeObjectLink},
	},
	diagramActivityDiagram: {
		nodes: []string{nodeActivity, nodeActivityActionNode, nodeActivityObjectNode, nodeActivityInitialNode, nodeActivityFinalNode, nodeActivityForkNode, nodeActivityForkNodeHorizontal, nodeActivityMergeNode, nodeActivitySwimlane},
		edges: []string{edgeActivityControlFlow},
	},
	diagramUseCaseDiagram: {
		nodes:    []string{nodeUseCase, nodeUseCaseActor, nodeUseCaseSystem},
		edges:    []string{edgeUseCaseAssociation, edgeUseCaseGeneralization, edgeUseCaseExtend, edgeUseCaseInclude},
		straight: true,
	},
	diagramSyntaxTree: {
		nodes:    []string{nodeSyntaxTreeTerminal, nodeSyntaxTreeNonterminal},
		edges:    []string{edgeSyntaxTreeLink},
		straight: true,
	},
	diagramPetriNet: {
		nodes:    []string{nodePetriNetPlace, nodePetriNetTransition},
		edges:    []string{edgePetriNetArc},
		straight: true,
	},
	diagramFlowchart: {
		nodes: []string{nodeFlowchartProcess, nodeFlowchartDecision, nodeFlowchartFunctionCall, nodeFlowchartInputOutput, nodeFlowchartTerminal},
		edges: []string{edgeFlowChartFlowline},
	},
	diagramReachabilityGraph: {
		nodes: []string{nodeReachabilityGraphMarking},
		edges: []string{edgeReachabilityGraphArc},
	},
}

func drawBlock(out *drawing, c node, b box, stroke, fill, ink string) {
	w, h := b.w, b.h
	weight := "600"
	if strings.HasPrefix(c.Type, "syntaxTree") {
		weight = "bold"
	}
	limit := max(1, int((h-16)/nameLineHeight))
	width := w - 16
	switch c.Type {
	case nodeFlowchartDecision:
		fmt.Fprintf(out, `<polygon points="%g,0 %g,%g %g,%g 0,%g" fill="%s" stroke="%s" stroke-width="2"/>`, w/2, w, h/2, w/2, h, h/2, fill, stroke)
		label(out, c.metrics.diamondLines(c.Data.Name, b), w/2, h/2, weight, ink, false)
		return
	case nodeFlowchartInputOutput:
		fmt.Fprintf(out, `<path d="M20,0 L%g,0 L%g,%g L0,%g Z" stroke="%s" fill="%s" stroke-width="2"/>`, w, w-20, h, h, stroke, fill)
		width = w - 48
	default:
		rounded := ""
		if c.Type == nodeFlowchartTerminal || c.Type == nodeSyntaxTreeNonterminal || c.Type == nodeReachabilityGraphMarking {
			rounded = ` rx="10" ry="10"`
		}
		fmt.Fprintf(out, `<rect width="%g" height="%g"%s stroke="%s" stroke-width="2" fill="%s"/>`, w, h, rounded, stroke, fill)
		if c.Type == nodeFlowchartTerminal {
			width = w - 24
		}
		if c.Type == nodeFlowchartFunctionCall {
			width = w - 36
			for _, x := range []float64{10, w - 10} {
				fmt.Fprintf(out, `<line x1="%g" y1="0" x2="%g" y2="%g" stroke="%s" stroke-width="2"/>`, x, x, h, stroke)
			}
		}
	}
	label(out, c.metrics.linesFor(c.Data.Name, width, limit), w/2, h/2, weight, ink, false)
	if c.Type == nodeReachabilityGraphMarking && c.Data.IsInitialMarking {
		tip := 10 - 10/math.Sqrt2
		fmt.Fprintf(out, `<line x1="-50" y1="-50" x2="%g" y2="%g" stroke="%s" stroke-width="2"/>`, tip, tip, stroke)
		// The initial marking uses the same open arrow as a reachability arc.
		_ = drawMarker(out, edgeReachabilityGraphArc, segment{point{-50, -50}, point{tip, tip}}, stroke)
	}
}

// Token centres follow the fixed 60px place notation in PetriNetPlaceSVG.
var tokenCenters = [][]point{
	nil, {{30, 30}}, {{30, 13.25}, {30, 46.75}},
	{{15.06, 21.37}, {44.93, 21.37}, {30, 47.25}},
	{{30, 12.25}, {30, 47.75}, {12.25, 30}, {47.75, 30}},
	{{19.27, 15.24}, {40.72, 15.24}, {47.35, 35.64}, {12.65, 35.64}, {30, 48.25}},
}

func drawPetri(out *drawing, c node, b box, stroke, fill, ink string) {
	text := func(x, y float64, value, weight string) {
		style := "bold"
		if weight == "400" {
			style = "normal"
		}
		out.textBounds(value, x, y, fontSize, "middle", style, 0)
		fmt.Fprintf(out, `<text x="%g" y="%g" fill="%s" text-anchor="middle" font-weight="%s" %s font-size="16px">%s</text>`, x, y+5.6, ink, weight, font, esc(value))
	}
	place := c.Type == nodePetriNetPlace
	if place {
		fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="%g" fill="%s" stroke="%s" stroke-width="2"/>`, b.w/2, b.h/2, b.w/2, fill, stroke)
		if capacity := c.capacity(); capacity != "" {
			text(b.w+8, -8, capacity, "400")
		}
	} else {
		fmt.Fprintf(out, `<rect width="%g" height="%g" fill="%s" stroke="%s" stroke-width="2"/>`, b.w, b.h, fill, stroke)
	}
	text(b.w/2, b.h+attributeHeight/2, c.Data.Name, "600")
	if !place {
		return
	}
	n := c.Data.Tokens
	if n >= len(tokenCenters) {
		text(b.w/2, b.h/2, strconv.Itoa(n), "bold")
		return
	}
	for _, p := range tokenCenters[n] {
		if p.X == 30 {
			p.X = b.w / 2
		}
		if p.Y == 30 {
			p.Y = b.h / 2
		}
		fmt.Fprintf(out, `<circle cx="%g" cy="%g" r="9.25" fill="%s"/>`, p.X, p.Y, stroke)
	}
}

func (c node) capacity() string {
	value := string(c.Data.Capacity)
	if c.Type == nodePetriNetPlace && len(value) > 0 && value[0] >= '0' && value[0] <= '9' {
		return "C=" + value
	}
	return ""
}
