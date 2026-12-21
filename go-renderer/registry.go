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
	"package":                    {measure: measureBlock, draw: drawPackage, ports: tabbed},
	"class":                      {measure: measureClass, draw: drawClass},
	"objectName":                 {measure: measureClass, draw: drawClass},
	"communicationObjectName":    {measure: measureClass, draw: drawClass},
	"colorDescription":           {measure: measureBlock, draw: drawColorKey, shared: true},
	"titleAndDesctiption":        {measure: measureBlock, draw: drawTitle, extent: titleExtent, shared: true},
	"activity":                   {measure: measureBlock, draw: drawSymbol},
	"activityInitialNode":        {measure: measureSymbol, draw: drawSymbol, ports: fourPorts},
	"activityFinalNode":          {measure: measureSymbol, draw: drawSymbol, ports: fourPorts},
	"activityActionNode":         {measure: measureBlock, draw: drawSymbol},
	"activityObjectNode":         {measure: measureBlock, draw: drawSymbol},
	"activityMergeNode":          {measure: measureBlock, draw: drawSymbol, ports: fourPorts},
	"activityForkNode":           {measure: measureSymbol, draw: drawSymbol},
	"activityForkNodeHorizontal": {measure: measureSymbol, draw: drawSymbol},
	"activitySwimlane":           {measure: measureBlock, draw: drawSymbol, extent: swimlaneExtent},
	"useCase":                    {measure: measureBlock, draw: drawUseCase, ports: ellipse},
	"useCaseActor":               {measure: measureBlock, draw: drawSymbol, extent: actorExtent},
	"useCaseSystem":              {measure: measureBlock, draw: drawSymbol},
	"component":                  {measure: measureBlock, draw: drawComponent},
	"componentInterface":         {measure: measureSymbol, draw: drawComponent, ports: fourPorts},
	"componentSubsystem":         {measure: measureBlock, draw: drawComponent},
	"deploymentNode":             {measure: measureBlock, draw: drawComponent},
	"deploymentComponent":        {measure: measureBlock, draw: drawComponent},
	"deploymentArtifact":         {measure: measureBlock, draw: drawComponent},
	"deploymentInterface":        {measure: measureSymbol, draw: drawComponent, ports: fourPorts},
	"flowchartTerminal":          {measure: measureBlock, draw: drawBlock},
	"flowchartProcess":           {measure: measureBlock, draw: drawBlock},
	"flowchartDecision":          {measure: measureBlock, draw: drawBlock, ports: fourPorts},
	"flowchartInputOutput":       {measure: measureBlock, draw: drawBlock, ports: slanted},
	"flowchartFunctionCall":      {measure: measureBlock, draw: drawBlock},
	"syntaxTreeTerminal":         {measure: measureBlock, draw: drawBlock},
	"syntaxTreeNonterminal":      {measure: measureBlock, draw: drawBlock},
	"petriNetTransition":         {measure: measureSymbol, draw: drawPetri, ports: fourPorts, extent: petriExtent, labelBelow: true},
	"petriNetPlace":              {measure: measureSymbol, draw: drawPetri, ports: circle, extent: petriExtent, labelBelow: true},
	"bpmnTask":                   {measure: measureBlock, draw: drawBPMN},
	"bpmnStartEvent":             {measure: measureSymbol, draw: drawBPMN, ports: fourPorts},
	"bpmnIntermediateEvent":      {measure: measureSymbol, draw: drawBPMN, ports: fourPorts},
	"bpmnEndEvent":               {measure: measureSymbol, draw: drawBPMN, ports: fourPorts},
	"bpmnGateway":                {measure: measureSymbol, draw: drawBPMN, ports: fourPorts},
	"bpmnSubprocess":             {measure: measureBlock, draw: drawBPMN},
	"bpmnTransaction":            {measure: measureBlock, draw: drawBPMN},
	"bpmnCallActivity":           {measure: measureBlock, draw: drawBPMN},
	"bpmnAnnotation":             {measure: measureBlock, draw: drawBPMN},
	"bpmnDataObject":             {measure: measureBlock, draw: drawBPMN},
	"bpmnDataStore":              {measure: measureBlock, draw: drawBPMN},
	"bpmnPool":                   {measure: measureBlock, draw: drawBPMN},
	"bpmnGroup":                  {measure: measureBlock, draw: drawBPMN},
	"reachabilityGraphMarking":   {measure: measureBlock, draw: drawBlock, extent: markingExtent},
	"sfcStart":                   {measure: measureBlock, draw: drawSFC},
	"sfcStep":                    {measure: measureBlock, draw: drawSFC},
	"sfcActionTable":             {measure: measureTable, draw: drawSFC},
	"sfcTransitionBranch":        {measure: measureSymbol, draw: drawSFC, ports: fourPorts, labelBelow: true},
	"sfcJump":                    {measure: measureJump, draw: drawSFC},
}
