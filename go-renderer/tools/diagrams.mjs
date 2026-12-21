import assert from "node:assert/strict"

// The original coverage audit consumed a single PRNG stream in this order.
const fixtures = [
  "class-diagram",
  "object-diagram",
  "use-case-diagram",
  "activity-diagram",
  "communication-diagram",
  "component-diagram",
  "deployment-diagram",
  "bpmn",
  "flowchart",
  "petri-net",
  "reachability-graph",
  "syntax-tree",
  "sfc",
]
export function probes(original) {
  const cases = new Map()
  const labels = [
    "Review payment",
    "Überweisung prüfen",
    "W".repeat(20),
    "Approve\nrequest",
    "Order processing for international clients",
  ]
  const targets = [
    "class",
    "objectName",
    "useCase",
    "activityActionNode",
    "communicationObjectName",
    "component",
    "deploymentComponent",
    "bpmnTask",
    "flowchartProcess",
    "petriNetPlace",
    "reachabilityGraphMarking",
    "syntaxTreeTerminal",
    "sfcStep",
  ]
  let state = 118
  const delta = () => {
    state = (Math.imul(1664525, state) + 1013904223) >>> 0
    return ((state % 9) - 4) * 5
  }
  for (const id of fixtures) {
    for (let i = 0; i < 10; i++) {
      const m = structuredClone(original.get(id))
      if (i < 5) {
        for (const n of m.nodes)
          if (!n.parentId) {
            n.position.x += delta()
            n.position.y += delta()
          }
      } else {
        m.nodes.find((n) => n.data.name && targets.includes(n.type)).data.name =
          labels[i - 5]
      }
      cases.set(id + "-probe-" + i, m)
    }
  }
  return cases
}

// Canonicalize the emitted tree, ignoring IDs, orientation, sibling order,
// labels, geometry and even node and edge types. Two trees are isomorphic
// iff their least sorted parenthesization over all possible roots agrees.
function signature({ nodes, edges }) {
  const neighbors = new Map(nodes.map((n) => [n.id, []]))
  assert.equal(neighbors.size, nodes.length)
  assert.equal(edges.length, nodes.length - 1)
  for (const { source, target } of edges) {
    neighbors.get(source).push(target)
    neighbors.get(target).push(source)
  }
  function visit(id, parent, seen) {
    assert(!seen.has(id))
    seen.add(id)
    return (
      "(" +
      neighbors
        .get(id)
        .filter((n) => n !== parent)
        .map((n) => visit(n, id, seen))
        .sort()
        .join("") +
      ")"
    )
  }
  return nodes
    .map(({ id }) => {
      const seen = new Set()
      const key = visit(id, null, seen)
      assert.equal(seen.size, nodes.length)
      return key
    })
    .sort()[0]
}

// Grow reproducible trees by attaching one vertex at a time. Include a
// chain, forks, and wider hubs as well as uneven branches at several depths.
function* trees() {
  let state = 1979
  for (let i = 0; i < 2000; i++) {
    const children = [[]]
    const size = 5 + (i % 10)
    for (let j = 1; j < size; j++) {
      state = (Math.imul(state, 1664525) + 1013904223) >>> 0
      const parent =
        i === 0 ? j - 1 : i === 1 ? 0 : Math.floor((j * state) / 2 ** 32)
      children[parent].push(j)
      children.push([])
    }
    yield children
  }
}

// [edge type, internal node, optional leaf or alternating node]
const symbols = {
  ClassDiagram: ["ClassInheritance", "class"],
  ObjectDiagram: ["ObjectLink", "objectName"],
  ActivityDiagram: [
    "ActivityControlFlow",
    "activityActionNode",
    "activityObjectNode",
  ],
  UseCaseDiagram: ["UseCaseInclude", "useCase"],
  CommunicationDiagram: ["CommunicationLink", "communicationObjectName"],
  ComponentDiagram: ["ComponentDependency", "component"],
  DeploymentDiagram: [
    "DeploymentDependency",
    "deploymentComponent",
    "deploymentArtifact",
  ],
  Flowchart: ["FlowChartFlowline", "flowchartProcess", "flowchartTerminal"],
  BPMN: ["BPMNSequenceFlow", "bpmnTask", "bpmnEndEvent"],
  PetriNet: ["PetriNetArc", "petriNetPlace", "petriNetTransition"],
  ReachabilityGraph: ["ReachabilityGraphArc", "reachabilityGraphMarking"],
  SyntaxTree: ["SyntaxTreeLink", "syntaxTreeNonterminal", "syntaxTreeTerminal"],
  Sfc: ["SfcDiagramEdge", "sfcStep", "sfcTransitionBranch"],
}

function diagram(type, children, index) {
  const [edge, regular, other = regular] = symbols[type]
  const vertical = type === "Sfc" || type === "SyntaxTree"
  let leaves = 0
  const nodes = [],
    edges = []
  function place(i, depth) {
    const id = "n" + i
    const branch = children[i]
    const positions = branch.map((child) => place(child, depth + 1))
    const across = branch.length
      ? Math.round((positions[0] + positions.at(-1)) / 2)
      : leaves++ * 20
    const x = vertical ? across * 11 : depth * 290
    const y = vertical ? depth * 180 : across * 8
    let shape = branch.length ? regular : other
    if (type === "PetriNet" || type === "Sfc")
      shape = depth % 2 ? other : regular
    if (type === "Sfc" && !depth) shape = "sfcStart"
    if (type === "BPMN" && branch.length > 1) shape = "bpmnGateway"
    if (type === "Flowchart" && branch.length > 1) shape = "flowchartDecision"
    const [width, height] = {
      class: [160, 40],
      objectName: [160, 40],
      communicationObjectName: [160, 40],
      petriNetPlace: [60, 60],
      petriNetTransition: [30, 60],
      sfcTransitionBranch: [30, 30],
      bpmnGateway: [40, 40],
      bpmnEndEvent: [40, 40],
    }[shape] ?? [160, 80]
    const data = { name: "N" + i }
    if (
      shape === "class" ||
      shape === "objectName" ||
      shape === "communicationObjectName"
    )
      Object.assign(data, { attributes: [], methods: [] })
    if (shape === "sfcTransitionBranch") data.showHint = (i + index) % 2 === 0
    if (shape === "petriNetPlace") data.tokens = (i + index) % 7
    if (shape === "reachabilityGraphMarking") data.isInitialMarking = i === 0
    if (shape === "component" || shape === "deploymentComponent")
      data.isComponentHeaderShown = (index + i) % 2 === 0
    if (shape === "bpmnTask") data.taskType = "default"
    if (shape === "bpmnGateway") data.gatewayType = "exclusive"
    nodes.push({
      id,
      type: shape,
      width,
      height,
      measured: { width, height },
      position: { x: x - width / 2, y: y - height / 2 },
      data,
    })
    for (const child of branch) {
      const sourceHandle = vertical ? "bottom" : "right",
        targetHandle = vertical ? "top" : "left"
      const data = { points: [] }
      if (type === "CommunicationDiagram")
        data.messages = [
          {
            id: "m" + child,
            text: child + ": call()",
            direction: child % 2 ? "target" : "source",
          },
        ]
      edges.push({
        id: "e" + child,
        source: id,
        target: "n" + child,
        type: edge,
        sourceHandle,
        targetHandle,
        data,
      })
    }
    return across
  }
  place(0, 0)
  return {
    id: type + "-" + index,
    version: "4.2.0",
    title: type,
    type,
    nodes,
    edges,
    assessments: {},
  }
}

export function structures(types, validate) {
  const cases = new Map()
  assert.deepEqual(Object.keys(symbols).sort(), [...types].sort())
  for (const type of types) {
    const unique = new Set()
    for (const tree of trees()) {
      const model = diagram(type, tree, unique.size)
      const key = signature(model)
      if (unique.has(key)) continue
      assert(validate(model), model.id + " " + JSON.stringify(validate.errors))
      unique.add(key)
      cases.set(model.id, model)
      if (unique.size === 100) break
    }
    assert.equal(unique.size, 100, type)
  }
  return cases
}
