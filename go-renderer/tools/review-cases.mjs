import assert from "node:assert/strict"

// Surround the source with four solids. With no open route, a retry must
// never attach to an empty (0,0) terminal left by candidate deduplication.
function enclosure(type, kind, relationship, overlap) {
  function node(id, x, y, width, height) {
    const data = { name: id }
    if (kind === "class") {
      data.methods = []
      data.attributes = height === 70 ? [{ id: id + "-field", name: "x" }] : []
    }
    return {
      id,
      type: kind,
      width,
      height,
      measured: { width, height },
      position: { x, y },
      data,
    }
  }
  return {
    id: "enclosure",
    version: "4.2.0",
    title: "Enclosed source",
    type,
    nodes: [
      node("a", 300, 300, 160, 40),
      node("b", 800, 300, 160, 40),
      node("t", 200, 245 + overlap, 360, 40),
      node("bottom", 200, 355 - overlap, 360, 40),
      node("l", 210, 285, 80, 70),
      node("r", 470, 285, 80, 70),
    ],
    edges: [
      {
        id: "ab",
        type: relationship,
        source: "a",
        target: "b",
        sourceHandle: "right",
        targetHandle: "left",
        data: { points: [] },
      },
    ],
    assessments: {},
  }
}

export function reviewCases(fixtures, validate) {
  const cases = new Map()
  for (const [type, node, edge] of [
    ["ActivityDiagram", "activityActionNode", "ActivityControlFlow"],
    ["ClassDiagram", "class", "ClassDependency"],
    ["Flowchart", "flowchartProcess", "FlowChartFlowline"],
  ])
    for (const overlap of [0, 5]) {
      cases.set(
        "enclosed-" + type + "-" + overlap,
        enclosure(type, node, edge, overlap)
      )
    }
  for (const ratio of [0.5, 0.6]) {
    const m = structuredClone(fixtures.get("edge-obstacle-drag"))
    m.version = "4.2.0"
    m.nodes[2].position.y = 400
    m.edges[0].data.sourceAnchor = { side: "right", ratio: 0.5 }
    m.edges[0].data.targetAnchor = { side: "left", ratio }
    cases.set("blocked-pins-" + ratio, m)
  }
  for (const base of [
    "single-class",
    "object-diagram",
    "communication-diagram",
  ]) {
    const m = structuredClone(fixtures.get(base))
    const { attributes, methods = [] } = m.nodes[0].data
    for (const item of [...attributes, ...methods])
      Object.assign(item, { fillColor: "#fedcba", textColor: "#305274" })
    cases.set("member-colors-" + base, m)
  }
  for (const pair of ["AV", "ÄV"]) {
    const m = structuredClone(fixtures.get("single-class"))
    Object.assign(m.nodes[0].data, {
      name: pair.repeat(8),
      methods: [],
      attributes: [],
    })
    cases.set("kerning-" + pair, m)
  }
  const m = structuredClone(fixtures.get("single-class"))
  Object.assign(m.nodes[0].data.methods[0], {
    fillColor: "var(--apollon-swatch-amber)",
    textColor: "var(--apollon-swatch-blue)",
  })
  cases.set("member-swatches", m)
  assert.equal(cases.size, 14)
  for (const [name, model] of cases) {
    assert(validate(model), name + " " + JSON.stringify(validate.errors))
  }
  return cases
}
