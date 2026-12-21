import assert from "node:assert/strict"
import { isolated } from "./label-cases.mjs"

const headers = [
  ["component-diagram", "component", 150, 80],
  ["component-diagram", "componentSubsystem", 150, 110],
  ["deployment-diagram", "deploymentNode", 150, 120],
  ["deployment-diagram", "deploymentComponent", 150, 80],
]

function single(original, fixture, type, width, height) {
  const m = isolated(original, fixture, type)
  m.version = "4.2.0"
  const n = m.nodes[0]
  n.position = { x: 40, y: 60 }
  if (width) n.width = n.measured.width = width
  if (height) n.height = n.measured.height = height
  return m
}

function caption(node, name) {
  const { type, data } = node
  if (type === "titleAndDesctiption")
    Object.assign(data, { title: "Title", description: name })
  else if (type === "activitySwimlane") data.lanes[0].name = name
  else if (type === "sfcActionTable") data.actionRows[0].name = name
  else data.name = name
}

function nodeLabels(original, cases) {
  const names = [
    "Pending approval",
    "Verify   incoming    data",
    "Approve & ship",
    "Prepare invoice for customer and authorize payment",
    "A/B/C Cancel/modify booking",
    "Confirm\nshipment",
    " Confirm order ",
    "ÅVÄV".repeat(5),
    "one two three four five six seven eight nine ten",
  ]
  for (const spec of [
    ...headers,
    ["deployment-diagram", "deploymentArtifact", 150, 75],
    ["bpmn", "bpmnTask", 150, 75],
    ["bpmn", "bpmnAnnotation", 150, 75],
    ["bpmn", "bpmnGroup", 150, 75],
    ["bpmn", "bpmnPool", 250, 150],
    ["bpmn", "bpmnStartEvent", 40, 40],
    ["bpmn", "bpmnSubprocess", 150, 75],
    ["bpmn", "bpmnDataStore", 70, 70],
    ["sfc", "sfcJump", 90, 32],
    ["sfc", "sfcStep", 150, 70],
    ["sfc", "sfcActionTable", 160, 60],
    ["activity-columns", "activitySwimlane", 220, 180],
    ["title-description", "titleAndDesctiption", 180, 125],
    ["petri-net", "petriNetPlace", 60, 60],
    ["object-diagram", "objectName", 150, 80],
    ["communication-diagram", "communicationObjectName", 150, 80],
    ["use-case-diagram", "useCaseActor", 100, 160],
  ]) {
    for (const [i, name] of names.entries()) {
      const m = single(original, ...spec)
      caption(m.nodes[0], name)
      cases.set(spec[1] + "-" + i, m)
    }
  }
  for (const [fixture, type] of [
    ["use-case-diagram", "useCaseActor"],
    ["bpmn", "bpmnAnnotation"],
    ["component-diagram", "componentInterface"],
    ["sfc", "sfcJump"],
    ["sfc", "sfcActionTable"],
  ]) {
    const spaces = [
      "Account holder",
      "Approve & ship",
      "Review   loan",
      "Review loan",
      "Customer  address",
      "Approve    ",
    ]
    for (const [i, name] of spaces.entries()) {
      const m = single(original, fixture, type)
      caption(m.nodes[0], name)
      cases.set(["whitespace", type, i].join("-"), m)
    }
  }
}

function headerCases(original, cases) {
  for (const [fixture, type, width, baseHeight] of headers) {
    const flag =
      type === "componentSubsystem"
        ? "isComponentSubsystemHeaderShown"
        : "isComponentHeaderShown"
    for (const height of [60, 70, 80, 85, 90, 100, 110, 120]) {
      for (const shown of [true, false]) {
        const titles = [
          "Approve & ship",
          "Verify customer profile",
          "Order processing for international clients",
          "Client request",
        ]
        for (const [i, name] of titles.entries()) {
          // The visible default header with this label is already in nodeLabels.
          if (shown && height === baseHeight && name === "Approve & ship")
            continue
          const m = single(original, fixture, type, width, height)
          Object.assign(m.nodes[0].data, { name, [flag]: shown })
          cases.set([type, height, shown, i].join("-"), m)
        }
      }
    }
  }
  for (const height of [50, 65, 75, 79, 80, 81, 99, 120, 190]) {
    const m = single(
      original,
      "title-description",
      "titleAndDesctiption",
      220,
      height
    )
    cases.set("title-height-" + height, m)
  }
}

function lanes(original, cases) {
  const names = [
    ["ABC", "XYZ"],
    ["Approve", "Back office", "Delivery"],
    ["Release", "Release test", "QA", "Testing and approval"],
  ]
  const layouts = [[], [40], [80, 40, 60, 55], [17, 150]]
  for (const [i, labels] of names.entries()) {
    for (const [j, sizes] of layouts.entries()) {
      for (const orientation of ["horizontal", "vertical"]) {
        const m = single(
          original,
          "activity-columns",
          "activitySwimlane",
          220,
          170
        )
        const lanes = labels.map((name, k) => ({
          id: String(k),
          name,
          size: sizes[k],
        }))
        Object.assign(m.nodes[0].data, { orientation, lanes })
        cases.set(["lane", orientation, i, j].join("-"), m)
      }
    }
  }
}

function relationships(original, cases) {
  for (const fixture of [
    "class-diagram",
    "component-diagram",
    "flowchart",
    "activity-diagram",
    "communication-diagram",
    "use-case-diagram",
    "bpmn",
    "object-diagram",
    "petri-net",
    "syntax-tree",
    "sfc",
  ]) {
    for (const field of ["name", "label", "assessment"]) {
      const m = structuredClone(original.get(fixture))
      const edge = m.edges[0]
      if (field === "assessment") {
        m.assessments = {}
        for (const { id, type } of [m.nodes[0], edge])
          m.assessments[id] = {
            modelElementId: id,
            elementType: type,
            score: 1,
          }
      } else edge.data[field] = "Approve"
      cases.set(["meta", field, fixture].join("-"), m)
    }
  }
  const conditions = [
    "true",
    "false",
    "1",
    "0",
    '"Ready"',
    "null",
    "[]",
    '{"displayName":"Ready","isNegated":true}',
    '{"DisplayName":"Approve","IsNegated":true}',
    '{"displayName":"true","isNegated":false,"showBar":true}',
  ]
  for (const index of [0, 1]) {
    const labels = [...conditions]
    if (index === 0) labels.push('{"displayName":"Ready","showBar":false}')
    for (const [i, label] of labels.entries()) {
      const m = structuredClone(original.get("sfc"))
      m.edges[index].data.label = label
      cases.set(["condition", index, i].join("-"), m)
    }
  }
}

export function layoutCases(original, validate) {
  const cases = new Map()
  nodeLabels(original, cases)
  headerCases(original, cases)
  lanes(original, cases)
  relationships(original, cases)
  assert.equal(cases.size, 558)
  assert.equal(
    new Set([...cases.values()].map((m) => JSON.stringify(m))).size,
    cases.size,
    "Duplicate layout model"
  )
  for (const [name, model] of cases)
    assert(validate(model), name + " " + JSON.stringify(validate.errors))
  return cases
}
