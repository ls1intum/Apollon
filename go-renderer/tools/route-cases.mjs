import assert from "node:assert/strict"

const sides = ["top", "right", "bottom", "left"]

function loops(original, cases) {
  // At 20px from the node the obstacle intersects the preferred loop.
  // At 75px the same wall should leave the loop untouched.
  const obstacle = {
    top: (gap) => [465, 180 - gap],
    right: (gap) => [520 + gap, 275],
    bottom: (gap) => [310, 320 + gap],
    left: (gap) => [245 - gap, 180],
  }
  for (const from of sides)
    for (const to of sides) {
      for (const mode of [
        "free",
        "one-pin",
        "two-pins",
        "two-loops",
        "three-loops",
        "near",
        "far",
      ]) {
        const m = structuredClone(original.get("recursive-pinned"))
        m.version = "4.2.0"
        const e = m.edges[0]
        e.sourceHandle = from
        e.targetHandle = to
        e.data = { points: [] }
        if (mode !== "free") e.data.sourceAnchor = { side: from, ratio: 0.3 }
        if (mode !== "free" && mode !== "one-pin")
          e.data.targetAnchor = { side: to, ratio: 0.7 }
        const count = mode === "two-loops" ? 2 : mode === "three-loops" ? 3 : 1
        for (let i = 1; i < count; i++) {
          const next = structuredClone(e)
          next.id = "other" + i
          next.data.sourceAnchor.ratio -= i * 0.1
          next.data.targetAnchor.ratio += i * 0.1
          m.edges.push(next)
        }
        if (mode === "near" || mode === "far") {
          const [x, y] = obstacle[from](mode === "near" ? 20 : 75)
          const measured = { width: 115, height: 40 }
          m.nodes.push({
            id: "wall",
            type: "class",
            data: { name: "W", methods: [], attributes: [] },
            ...measured,
            measured,
            position: { x, y },
          })
        }
        cases.set([mode, from, to].join("-"), m)
      }
    }
}

function endpoint(m, type, id, x, y) {
  const n = structuredClone(m.nodes.find((n) => n.type === type))
  n.id = id
  n.position = { x, y }
  delete n.parentId
  delete n.extent
  if ("name" in n.data) n.data.name = id.toUpperCase()
  if (n.data.attributes) n.data.attributes = []
  if (n.data.methods) n.data.methods = []
  return n
}

function annotation(type, name) {
  if (!name) return {}
  if (type === "ClassBidirectional")
    return {
      sourceRole: name,
      targetRole: "customer",
      sourceMultiplicity: "1..*",
      targetMultiplicity: "0..1",
    }
  if (type === "CommunicationLink")
    return {
      messages: [name, "2: result", "3: collect", "4: result"].map(
        (text, i) => ({
          text,
          id: String(i),
          direction: i % 2 ? "target" : "source",
        })
      ),
    }
  return { label: name }
}

function edgeLabels(original, cases) {
  const offsets = [
    [360, 0],
    [-360, 0],
    [0, 295],
    [0, -295],
    [330, 135],
    [-175, 270],
  ]
  const names = [
    "",
    "Read",
    "Prepare invoice for customer and authorize payment",
    " Review   incoming   order ",
    "1: process(order, 2)",
    "Confirm\nshipment",
  ]
  for (const [fixture, type, source, target = source] of [
    ["class-diagram", "ClassBidirectional", "class"],
    ["communication-diagram", "CommunicationLink", "communicationObjectName"],
    ["activity-diagram", "ActivityControlFlow", "activityActionNode"],
    ["flowchart", "FlowChartFlowline", "flowchartProcess"],
    ["use-case-diagram", "UseCaseInclude", "useCase"],
    ["use-case-diagram", "UseCaseAssociation", "useCaseActor", "useCase"],
    ["bpmn", "BPMNSequenceFlow", "bpmnTask"],
    ["petri-net", "PetriNetArc", "petriNetPlace", "petriNetTransition"],
    ["sfc", "SfcDiagramEdge", "sfcStep"],
    ["reachability-graph", "ReachabilityGraphArc", "reachabilityGraphMarking"],
    ["deployment-diagram", "DeploymentAssociation", "deploymentNode"],
  ]) {
    for (const [i, [dx, dy]] of offsets.entries()) {
      const m = structuredClone(original.get(fixture))
      m.version = "4.2.0"
      m.assessments = {}
      m.nodes = [
        endpoint(m, source, "a", 400, 400),
        endpoint(m, target, "b", 400 + dx, 400 + dy),
      ]
      const side =
        Math.abs(dx) >= Math.abs(dy) ? (dx > 0 ? 1 : 3) : dy > 0 ? 2 : 0
      for (const [j, name] of names.entries()) {
        const edge = {
          id: "ab",
          type,
          source: "a",
          target: "b",
          sourceHandle: sides[side],
          targetHandle: sides[(side + 2) % 4],
          data: { points: [], ...annotation(type, name) },
        }
        cases.set([type, i, j].join("-"), { ...m, edges: [edge] })
      }
    }
  }
}

export function routeCases(original, validate) {
  const cases = new Map()
  loops(original, cases)
  edgeLabels(original, cases)
  assert.equal(cases.size, 508)
  for (const [name, model] of cases)
    assert(validate(model), name + " " + JSON.stringify(validate.errors))
  return cases
}
