package diagram

// Each editor edge component renders exactly one kind of annotation.
// Metadata for other kinds can be present in imported models.
type edgeAnnotation uint8

const (
	noAnnotation edgeAnnotation = iota + 1
	endpointLabels
	messageLabels
	flowCaption
	straightCaption
	petriWeight
	sfcCondition
)

type edgeMarker uint8

const (
	noMarker edgeMarker = iota + 1
	openArrow
	hollowTriangle
	filledTriangle
	hollowDiamond
	filledDiamond
	interfaceSocket
)

type edgeDefinition struct {
	diagram       string
	annotation    edgeAnnotation
	marker        edgeMarker
	dashed        bool
	sourceCircle  bool
	allowTouching bool // SFC steps can share a port with the next node.
	stereotype    string
}

// Mirror the editor's edges/types.tsx and edgeTypes components. Keep
// membership, label visibility, line style and marker geometry together so
// validation, viewport measurement and both output formats agree.
var edgeDefinitions = map[string]edgeDefinition{
	edgeClassAggregation:    {diagram: diagramClassDiagram, annotation: endpointLabels, marker: hollowDiamond},
	edgeClassComposition:    {diagram: diagramClassDiagram, annotation: endpointLabels, marker: filledDiamond},
	edgeClassInheritance:    {diagram: diagramClassDiagram, annotation: endpointLabels, marker: hollowTriangle},
	edgeClassRealization:    {diagram: diagramClassDiagram, annotation: endpointLabels, marker: hollowTriangle, dashed: true},
	edgeClassBidirectional:  {diagram: diagramClassDiagram, annotation: endpointLabels, marker: noMarker},
	edgeClassUnidirectional: {diagram: diagramClassDiagram, annotation: endpointLabels, marker: openArrow},
	edgeClassDependency:     {diagram: diagramClassDiagram, annotation: endpointLabels, marker: openArrow, dashed: true},

	edgeActivityControlFlow:  {diagram: diagramActivityDiagram, annotation: flowCaption, marker: openArrow},
	edgeObjectLink:           {diagram: diagramObjectDiagram, annotation: noAnnotation, marker: noMarker},
	edgeFlowChartFlowline:    {diagram: diagramFlowchart, annotation: flowCaption, marker: openArrow},
	edgeSyntaxTreeLink:       {diagram: diagramSyntaxTree, annotation: noAnnotation, marker: noMarker},
	edgeCommunicationLink:    {diagram: diagramCommunicationDiagram, annotation: messageLabels, marker: noMarker},
	edgePetriNetArc:          {diagram: diagramPetriNet, annotation: petriWeight, marker: filledTriangle},
	edgeSfcDiagramEdge:       {diagram: diagramSfc, annotation: sfcCondition, marker: noMarker, allowTouching: true},
	edgeReachabilityGraphArc: {diagram: diagramReachabilityGraph, annotation: flowCaption, marker: openArrow},

	edgeUseCaseAssociation:    {diagram: diagramUseCaseDiagram, annotation: straightCaption, marker: noMarker},
	edgeUseCaseInclude:        {diagram: diagramUseCaseDiagram, annotation: straightCaption, marker: openArrow, dashed: true, stereotype: "include"},
	edgeUseCaseExtend:         {diagram: diagramUseCaseDiagram, annotation: straightCaption, marker: openArrow, dashed: true, stereotype: "extend"},
	edgeUseCaseGeneralization: {diagram: diagramUseCaseDiagram, annotation: noAnnotation, marker: hollowTriangle},

	edgeComponentDependency:                    {diagram: diagramComponentDiagram, annotation: noAnnotation, marker: openArrow, dashed: true},
	edgeComponentProvidedInterface:             {diagram: diagramComponentDiagram, annotation: noAnnotation, marker: noMarker},
	edgeComponentRequiredInterface:             {diagram: diagramComponentDiagram, annotation: noAnnotation, marker: interfaceSocket},
	edgeComponentRequiredThreeQuarterInterface: {diagram: diagramComponentDiagram, annotation: noAnnotation, marker: interfaceSocket},
	edgeComponentRequiredQuarterInterface:      {diagram: diagramComponentDiagram, annotation: noAnnotation, marker: interfaceSocket},

	edgeDeploymentAssociation:                   {diagram: diagramDeploymentDiagram, annotation: flowCaption, marker: noMarker},
	edgeDeploymentDependency:                    {diagram: diagramDeploymentDiagram, annotation: noAnnotation, marker: openArrow, dashed: true},
	edgeDeploymentProvidedInterface:             {diagram: diagramDeploymentDiagram, annotation: noAnnotation, marker: noMarker},
	edgeDeploymentRequiredInterface:             {diagram: diagramDeploymentDiagram, annotation: noAnnotation, marker: interfaceSocket},
	edgeDeploymentRequiredThreeQuarterInterface: {diagram: diagramDeploymentDiagram, annotation: noAnnotation, marker: interfaceSocket},
	edgeDeploymentRequiredQuarterInterface:      {diagram: diagramDeploymentDiagram, annotation: noAnnotation, marker: interfaceSocket},

	edgeBPMNSequenceFlow:        {diagram: diagramBPMN, annotation: flowCaption, marker: filledTriangle},
	edgeBPMNMessageFlow:         {diagram: diagramBPMN, annotation: flowCaption, marker: hollowTriangle, dashed: true, sourceCircle: true},
	edgeBPMNAssociationFlow:     {diagram: diagramBPMN, annotation: flowCaption, marker: noMarker, dashed: true},
	edgeBPMNDataAssociationFlow: {diagram: diagramBPMN, annotation: flowCaption, marker: openArrow, dashed: true},
}
