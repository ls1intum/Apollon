import type { NodeHandle } from "@xyflow/system"
import { Position, type Edge, type Node } from "@xyflow/react"
import type { ApollonNode, UMLModel } from "@/typings"
import { HandleId } from "@/nodes/wrappers/DefaultNodeWrapper"
import {
  getDistributedHandleOffsets,
  getEllipseHandlePosition,
} from "@/utils/edgeUtils"
import { getConnectionMode } from "@/utils/connectionModes"
import { getNodeConnectionRect } from "@/utils/geometry/nodeGeometry"

// DefaultNodeWrapper declares nine slots per side in clockwise order.
// A simulated DOM cannot measure the hidden slots. Supply the actual 8px
// boxes for referenced handles only, leaving explicit measurements intact.
const slots = new Map<string, number>(
  Object.values(HandleId).map((id, i) => [id, i % 9])
)

const suppliedHandles = (node?: ApollonNode) =>
  (node as { handles?: NodeHandle[] } | undefined)?.handles

// React Flow attaches a connector without a named handle to the first handle of
// the node. The editor saves such a handle as an empty string.
function resolveHandle(
  handle: string | null | undefined,
  type: "source" | "target",
  node?: ApollonNode
): string {
  if (handle) return handle
  const supplied = suppliedHandles(node)
  const first = supplied?.find((h) => h.type === type) ?? supplied?.[0]
  // A supplied handle may have no name either. It keeps its position.
  if (first) return first.id ?? ""
  // Models that never passed through the editor may omit the handle.
  if (handle !== "") return type === "source" ? HandleId.Right : HandleId.Left
  // These nodes do not mount the corner handles that come before the top one.
  const mode = getConnectionMode(node?.type)
  return mode === "four-center" ||
    mode === "parallelogram" ||
    node?.type === "activityForkNode"
    ? HandleId.Top
    : HandleId.TopLeft
}

export function withHeadlessHandles(model: UMLModel) {
  const nodesById = new Map(
    model.nodes
      .filter((node) => !(node as Node).hidden)
      .map((node) => [node.id, node])
  )
  // The editor draws neither hidden connectors nor those to a deleted or hidden
  // node. Leave them out here, so any other missing connector is an error.
  const edges = model.edges
    .filter(
      (edge) =>
        nodesById.has(edge.source) &&
        nodesById.has(edge.target) &&
        !(edge as Edge).hidden
    )
    .map((edge) => ({
      ...edge,
      sourceHandle: resolveHandle(
        edge.sourceHandle,
        "source",
        nodesById.get(edge.source)
      ),
      targetHandle: resolveHandle(
        edge.targetHandle,
        "target",
        nodesById.get(edge.target)
      ),
    }))
  const required = new Map<string, Set<string>>()
  function add(node: string, id: string) {
    const ids = required.get(node) ?? new Set<string>()
    ids.add(id)
    required.set(node, ids)
  }
  for (const edge of edges) {
    add(edge.source, edge.sourceHandle)
    add(edge.target, edge.targetHandle)
  }
  const nodes = model.nodes.map((node) => {
    const ids = required.get(node.id)
    const supplied = suppliedHandles(node)
    const handles = [...(supplied ?? [])]
    // Even isolated nodes need initialized handle bounds before the solver
    // can settle. React Flow treats an absent array as unmeasured.
    if (!ids) return { ...node, handles }
    const rect = getNodeConnectionRect(node.type, {
      x: 0,
      y: 0,
      width: node.width,
      height: node.height,
    })
    const xs = getDistributedHandleOffsets(rect.width)
    const ys = getDistributedHandleOffsets(rect.height)
    for (const id of ids) {
      // In loose connection mode either type can serve both ends. Preserve
      // the caller's coordinates if React Flow prefers the opposite type.
      const measured = supplied?.find((h) => (h.id ?? "") === id)
      if (measured) {
        const opposite = measured.type === "source" ? "target" : "source"
        if (
          !supplied?.some((h) => (h.id ?? "") === id && h.type === opposite)
        ) {
          // React Flow finds an unnamed handle only as the first of its type.
          if (id) handles.push({ ...measured, type: opposite })
          else handles.unshift({ ...measured, type: opposite })
        }
        continue
      }
      const slot = slots.get(id)
      if (slot === undefined) continue
      const position = id.split("-", 1)[0] as Position
      let x: number, y: number
      if (node.type === "useCase" && slot % 2 === 0) {
        // UseCaseHandles insets the positive edge by half a pixel.
        const rx = rect.width / 2 - 0.25,
          ry = rect.height / 2 - 0.25
        const point = getEllipseHandlePosition(rx, ry, rx, ry, id)
        x = point.x
        y = point.y
      } else if (node.type === "flowchartInputOutput" && id === position) {
        // Its handles sit unsnapped at the middle of each side. The slanted
        // sides are 10px inside the bounds at that height.
        x = rect.width / 2
        y = rect.height / 2
        if (position === Position.Top) y = 0
        else if (position === Position.Bottom) y = rect.height
        else x = position === Position.Left ? 10 : rect.width - 10
      } else if (position === Position.Top || position === Position.Bottom) {
        x = xs[position === Position.Top ? slot : 8 - slot]
        y = rect.y + (position === Position.Top ? 0 : rect.height)
      } else {
        x = position === Position.Left ? 0 : rect.width
        y = rect.y + ys[position === Position.Right ? slot : 8 - slot]
      }
      for (const type of ["source", "target"] as const) {
        handles.push({
          id,
          type,
          position,
          x: x - 4,
          y: y - 4,
          width: 8,
          height: 8,
        })
      }
    }
    return { ...node, handles }
  })
  return { nodes, edges }
}
