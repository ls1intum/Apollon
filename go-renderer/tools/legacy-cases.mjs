import assert from "node:assert/strict"
import { readFileSync, readdirSync } from "node:fs"
import { join } from "node:path"
import { historicalModels } from "../../library/tests/fixtures/historicalModels.ts"

export const artemisHelpers =
  "src/test/javascript/spec/helpers/sample/modeling/test-models"

export function* artemisInputs(base) {
  const compass =
    "src/test/resources/de/tum/cit/aet/artemis/modeling/compass/umlmodel"
  const paths = readdirSync(join(base, compass), { recursive: true })
    .filter((n) => n.endsWith(".json"))
    .sort()
    .map((n) => join(compass, n))
  paths.push(join(artemisHelpers, "class-diagram.json"))
  assert.equal(
    paths.length,
    56,
    "Use the Artemis revision pinned in go-renderer.yml"
  )
  for (const path of paths) {
    const raw = JSON.parse(readFileSync(join(base, path), "utf8"))
    yield [path, raw]
  }
}

// Inputs outside the pinned Artemis set. Keep original wire shapes here:
// both the editor and Go must import them independently.
export function legacyCases() {
  const element = (id, type, name, x, y, width, height, extra = {}) => ({
    id,
    type,
    name,
    owner: null,
    bounds: { x, y, width, height },
    ...extra,
  })
  const edge = (type, name) => ({
    id: "edge",
    type,
    name,
    source: { element: "a", direction: "Down" },
    target: { element: "b", direction: "Up" },
    bounds: { x: 100, y: 70, width: 0, height: 100 },
    path: [
      { x: 0, y: 0 },
      { x: 0, y: 100 },
    ],
  })
  const v3 = (type, elements, link) => ({
    version: "3.0.0",
    type,
    size: { width: 600, height: 400 },
    elements: Object.fromEntries(elements.map((e) => [e.id, e])),
    relationships: link ? { edge: link } : {},
    interactive: { elements: {}, relationships: {} },
    assessments: {},
  })
  const row = (id, y, name) =>
    element(id, "SfcActionTableRow", name, 260, y, 180, 30, { owner: "table" })
  return new Map([
    ...Object.entries(historicalModels()),
    [
      "sfc",
      v3(
        "Sfc",
        [
          element("a", "SfcStart", "Init", 20, 0, 160, 70),
          element("b", "SfcStep", "Run", 20, 170, 160, 70),
          element("table", "SfcActionTable", "", 260, 170, 180, 60),
          row("second", 200, '["R","Release"]'),
          row("first", 170, '["N","Start pump"]'),
        ],
        edge("SfcTransition", "ready")
      ),
    ],
    [
      "reachability-legend",
      v3(
        "ReachabilityGraph",
        [
          element("a", "ReachabilityGraphMarking", "(1,0)", 20, 0, 160, 70, {
            isInitialMarking: true,
          }),
          element("b", "ReachabilityGraphMarking", "(0,1)", 20, 170, 160, 70),
          element("key", "ColorLegend", "Ready", 240, 0, 160, 60, {
            fillColor: "#ccffee",
          }),
        ],
        edge("ReachabilityGraphArc", "move")
      ),
    ],
    [
      "paint-order",
      {
        version: "2.0.0",
        type: "ClassDiagram",
        size: { width: 400, height: 200 },
        elements: [
          element("2", "Class", "Above", 20, 20, 160, 90, {
            fillColor: "#00ff00",
          }),
          element("1", "Class", "Below", 0, 0, 160, 90, {
            fillColor: "#ff0000",
          }),
        ],
        relationships: [],
        assessments: [],
        interactive: { elements: [], relationships: [] },
      },
    ],
    [
      "capacities",
      v3(
        "PetriNet",
        ["12 units", "1_000", "+.25e2x"].map((capacity, i) =>
          element("place" + i, "PetriNetPlace", "P" + i, i * 160, 40, 60, 60, {
            capacity,
            amountOfTokens: 2,
          })
        )
      ),
    ],
  ])
}
