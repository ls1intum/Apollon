import type { ApollonNode, UMLModel } from "../typings"
import type { SfcActionRow } from "../types/nodes/NodeProps"
import { importTransitionLabel } from "../edges/labelTypes/sfcCondition"

// Old imports can contain these lowercased v3 types even in files marked v4.
// Keep them out of the public v4 schema and repair them at the import boundary.
const laneType = "bpmnswimlane"
const rowType = "sfcactiontablerow"

function flattenPoolLanes(model: UMLModel) {
  const lanes = new Map(
    model.nodes
      .filter((n) => (n.type as string) === laneType)
      .map((n) => [n.id, n])
  )
  if (!lanes.size) return
  const pools = new Set(
    model.nodes.filter((n) => n.type === "bpmnPool").map((n) => n.id)
  )
  for (const lane of lanes.values()) {
    if (!lane.parentId || !pools.has(lane.parentId)) {
      throw new Error("BPMN swimlane must belong to a pool")
    }
  }
  // The v3 editor disallowed connectors to lanes. Never leave a dangling link.
  if (model.edges.some((e) => lanes.has(e.source) || lanes.has(e.target))) {
    throw new Error("BPMN swimlane cannot be a connector endpoint")
  }
  for (const node of model.nodes) {
    const lane = node.parentId && lanes.get(node.parentId)
    if (!lane) continue
    // v3 absolute bounds have already become parent-relative coordinates.
    // Compose both offsets exactly once, including on previously saved imports.
    node.position = {
      x: lane.position.x + node.position.x,
      y: lane.position.y + node.position.y,
    }
    node.parentId = lane.parentId
  }
  model.nodes = model.nodes.filter((node) => !lanes.has(node.id))
}

function actionRow({ id, data }: ApollonNode): SfcActionRow {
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
  // Only fold rows into their own table. If a v4 row was already edited, keep it.
  for (const node of rows.sort((a, b) => a.position.y - b.position.y)) {
    const table = node.parentId && tables.get(node.parentId)
    if (!table) throw new Error("SFC row must belong to an action table")
    const existing = (table.data.actionRows ??= [])
    if (!Array.isArray(existing)) throw new Error("Invalid SFC action rows")
    let ids = occupied.get(table.id)
    if (!ids) {
      ids = new Set(existing.map((row) => row.id))
      occupied.set(table.id, ids)
    }
    if (!ids.has(node.id)) {
      existing.push(actionRow(node))
      ids.add(node.id)
    }
  }
  model.nodes = model.nodes.filter((node) => (node.type as string) !== rowType)
}

export function normalizeLegacyDrawing(model: UMLModel): UMLModel {
  for (const node of model.nodes) {
    if ((node.type as string) === "colorlegend") node.type = "colorDescription"
  }
  if (model.type === "BPMN") flattenPoolLanes(model)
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
