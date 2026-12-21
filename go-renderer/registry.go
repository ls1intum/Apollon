package diagram

// One entry ties a node's geometry to its renderer. Measurement validates
// size and data before routing. An optional extent accounts for ink outside
// the measured box. The default connection surface is rectangular.
type nodeDefinition struct {
	measure    func(node, box) (box, error)
	draw       func(out *drawing, n node, b box, stroke, fill, ink string)
	ports      portShape
	extent     func(node, box) box
	labelBelow bool
	shared     bool // annotations allowed in every diagram
}

type portShape uint8

const (
	_ portShape = iota // standard rectangle
	fourPorts
	tabbed  // package tab is outside the connection surface
	ellipse // use cases have named handles on an ellipse
	circle  // round Petri places have four ports
	slanted // flowchart input/output
)

var nodeDefinitions = map[string]nodeDefinition{
	nodePackage:                    {measure: measureBlock, draw: drawPackage, ports: tabbed},
	nodeClass:                      {measure: measureClass, draw: drawClass},
	nodeObjectName:                 {measure: measureClass, draw: drawClass},
	nodeCommunicationObjectName:    {measure: measureClass, draw: drawClass},
	nodeColorDescription:           {measure: measureBlock, draw: drawColorKey, shared: true},
	nodeTitleAndDesctiption:        {measure: measureBlock, draw: drawTitle, extent: titleExtent, shared: true},
	nodeActivity:                   {measure: measureBlock, draw: drawSymbol},
	nodeActivityInitialNode:        {measure: measureSymbol, draw: drawSymbol, ports: fourPorts},
	nodeActivityFinalNode:          {measure: measureSymbol, draw: drawSymbol, ports: fourPorts},
	nodeActivityActionNode:         {measure: measureBlock, draw: drawSymbol},
	nodeActivityObjectNode:         {measure: measureBlock, draw: drawSymbol},
	nodeActivityMergeNode:          {measure: measureBlock, draw: drawSymbol, ports: fourPorts},
	nodeActivityForkNode:           {measure: measureSymbol, draw: drawSymbol},
	nodeActivityForkNodeHorizontal: {measure: measureSymbol, draw: drawSymbol},
	nodeActivitySwimlane:           {measure: measureBlock, draw: drawSymbol},
	nodeUseCase:                    {measure: measureBlock, draw: drawUseCase, ports: ellipse},
	nodeUseCaseActor:               {measure: measureBlock, draw: drawSymbol, extent: actorExtent},
	nodeUseCaseSystem:              {measure: measureBlock, draw: drawSymbol},
	nodeComponent:                  {measure: measureBlock, draw: drawComponent},
	nodeComponentInterface:         {measure: measureSymbol, draw: drawComponent, ports: fourPorts},
	nodeComponentSubsystem:         {measure: measureBlock, draw: drawComponent},
	nodeDeploymentNode:             {measure: measureBlock, draw: drawComponent},
	nodeDeploymentComponent:        {measure: measureBlock, draw: drawComponent},
	nodeDeploymentArtifact:         {measure: measureBlock, draw: drawComponent},
	nodeDeploymentInterface:        {measure: measureSymbol, draw: drawComponent, ports: fourPorts},
	nodeFlowchartTerminal:          {measure: measureBlock, draw: drawBlock},
	nodeFlowchartProcess:           {measure: measureBlock, draw: drawBlock},
	nodeFlowchartDecision:          {measure: measureBlock, draw: drawBlock, ports: fourPorts},
	nodeFlowchartInputOutput:       {measure: measureBlock, draw: drawBlock, ports: slanted},
	nodeFlowchartFunctionCall:      {measure: measureBlock, draw: drawBlock},
	nodeSyntaxTreeTerminal:         {measure: measureBlock, draw: drawBlock},
	nodeSyntaxTreeNonterminal:      {measure: measureBlock, draw: drawBlock},
	nodePetriNetTransition:         {measure: measureSymbol, draw: drawPetri, ports: fourPorts, extent: petriExtent, labelBelow: true},
	nodePetriNetPlace:              {measure: measureSymbol, draw: drawPetri, ports: circle, extent: petriExtent, labelBelow: true},
	nodeBpmnTask:                   {measure: measureBlock, draw: drawBPMN},
	nodeBpmnStartEvent:             {measure: measureSymbol, draw: drawBPMN, ports: fourPorts},
	nodeBpmnIntermediateEvent:      {measure: measureSymbol, draw: drawBPMN, ports: fourPorts},
	nodeBpmnEndEvent:               {measure: measureSymbol, draw: drawBPMN, ports: fourPorts},
	nodeBpmnGateway:                {measure: measureSymbol, draw: drawBPMN, ports: fourPorts},
	nodeBpmnSubprocess:             {measure: measureBlock, draw: drawBPMN},
	nodeBpmnTransaction:            {measure: measureBlock, draw: drawBPMN},
	nodeBpmnCallActivity:           {measure: measureBlock, draw: drawBPMN},
	nodeBpmnAnnotation:             {measure: measureBlock, draw: drawBPMN, extent: annotationExtent},
	nodeBpmnDataObject:             {measure: measureBlock, draw: drawBPMN},
	nodeBpmnDataStore:              {measure: measureBlock, draw: drawBPMN},
	nodeBpmnPool:                   {measure: measureBlock, draw: drawBPMN},
	nodeBpmnGroup:                  {measure: measureBlock, draw: drawBPMN},
	nodeReachabilityGraphMarking:   {measure: measureBlock, draw: drawBlock, extent: markingExtent},
	nodeSfcStart:                   {measure: measureBlock, draw: drawSFC},
	nodeSfcStep:                    {measure: measureBlock, draw: drawSFC},
	nodeSfcActionTable:             {measure: measureTable, draw: drawSFC},
	nodeSfcTransitionBranch:        {measure: measureSymbol, draw: drawSFC, ports: fourPorts, labelBelow: true},
	nodeSfcJump:                    {measure: measureJump, draw: drawSFC},
}
