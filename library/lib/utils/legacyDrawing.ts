import type { ApollonNode, UMLModel } from "../typings"
import type { SfcActionRow } from "../types/nodes/NodeProps"
import { importTransitionLabel } from "../edges/labelTypes/sfcCondition"

// Old imports can contain these lowercased v3 types even in files marked v4.
// Keep them out of the public v4 schema and repair them at the import boundary.
// A repair must never reject a file that opens today, or drop an element that
// feedback and connectors refer to.
const laneType = "bpmnswimlane"
const rowType = "sfcactiontablerow"
// Both editors draw rows at this height. Importing the editor constants would
// pull its React components into the DOM-free model entry point.
const rowHeight = 30

// Point connectors at the shape that replaced a legacy element. Its placeholder
// had two unnamed ports, for targets at the top and for sources at the bottom.
function reconnect(model: UMLModel, replacements: Map<string, string>) {
  for (const edge of model.edges) {
    const source = replacements.get(edge.source)
    if (source !== undefined) {
      edge.source = source
      edge.sourceHandle ||= "bottom"
    }
    const target = replacements.get(edge.target)
    if (target !== undefined) {
      edge.target = target
      edge.targetHandle ||= "top"
    }
  }
}

// v3 drew a lane as a rectangle with its name rotated along the left side and
// saved its tasks as children. A pool within the pool is the same shape in v4.
function repairLanes(model: UMLModel) {
  const lanes = new Map<string, string>()
  for (const node of model.nodes) {
    if ((node.type as string) !== laneType) continue
    node.type = "bpmnPool"
    lanes.set(node.id, node.id)
  }
  if (lanes.size) reconnect(model, lanes)
}

function actionRow(node: ApollonNode): SfcActionRow {
  const { id } = node
  const data = node.data ?? {}
  let identifier = ""
  let name = typeof data.name === "string" ? data.name : ""
  try {
    const cells: unknown = JSON.parse(name)
    if (
      Array.isArray(cells) &&
      cells.length === 2 &&
      typeof cells[0] === "string" &&
      typeof cells[1] === "string"
    ) {
      identifier = cells[0]
      name = cells[1]
    }
  } catch {
    // Preserve unstructured labels verbatim.
  }
  const row: SfcActionRow = { id, identifier, name }
  for (const key of ["fillColor", "strokeColor", "textColor"] as const) {
    if (typeof data[key] === "string") row[key] = data[key]
  }
  return row
}

function foldActionRows(model: UMLModel) {
  const rows = model.nodes.filter((n) => (n.type as string) === rowType)
  if (!rows.length) return
  const tables = new Map(
    model.nodes.filter((n) => n.type === "sfcActionTable").map((n) => [n.id, n])
  )
  const occupied = new Map<string, Set<string>>()
  const replacements = new Map<string, string>()
  const folded = new Set<ApollonNode>()
  for (const node of rows.sort((a, b) => a.position.y - b.position.y)) {
    const table = node.parentId && tables.get(node.parentId)
    if (!table) {
      // Dragging a row out of its table detached it. Keep it where it was
      // dropped, under its own ID, as a table with a single row.
      const row = { ...actionRow(node), id: `${node.id}-row` }
      node.type = "sfcActionTable"
      node.data = { name: "", actionRows: [row] }
      node.height = rowHeight
      if (node.measured) node.measured.height = node.height
      replacements.set(node.id, node.id)
      continue
    }
    table.data ??= {}
    if (!Array.isArray(table.data.actionRows)) table.data.actionRows = []
    const existing = table.data.actionRows as SfcActionRow[]
    let ids = occupied.get(table.id)
    if (!ids) {
      ids = new Set(existing.map((row) => row.id))
      occupied.set(table.id, ids)
    }
    // If a v4 row was already edited, keep it.
    if (!ids.has(node.id)) {
      existing.push(actionRow(node))
      ids.add(node.id)
    }
    folded.add(node)
    replacements.set(node.id, table.id)
  }
  model.nodes = model.nodes.filter((node) => !folded.has(node))
  reconnect(model, replacements)
}

export function normalizeLegacyDrawing(model: UMLModel): UMLModel {
  for (const node of model.nodes) {
    if ((node.type as string) === "colorlegend") node.type = "colorDescription"
  }
  if (model.type === "BPMN") repairLanes(model)
  if (model.type === "Sfc") {
    foldActionRows(model)
    for (const edge of model.edges) {
      if ((edge.type as string) !== "SfcTransition") continue
      edge.type = "SfcDiagramEdge"
      if (typeof edge.data?.label === "string")
        edge.data.label = importTransitionLabel(edge.data.label)
    }
  }
  return model
}
