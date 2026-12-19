import { Errors } from "../http/errors.js"

/**
 * Upper bounds for a model handed to the renderer. Real diagrams sit orders of
 * magnitude below every one of these; they exist so a malformed or generated
 * payload is rejected up front with a clear 422 instead of occupying a render
 * worker until its deadline.
 */
export const RENDER_LIMITS = {
  /** Nodes in a v4 model. */
  maxNodes: 1_000,
  /** Edges in a v4 model. */
  maxEdges: 2_000,
  /** JSON nesting depth. */
  maxDepth: 32,
  /** Every value (object, array, string, number) in the whole model. */
  maxValues: 250_000,
  /** Length of any single string, e.g. a label or an attribute name. */
  maxStringLength: 100_000,
  /** Width or height of a single node, in px. */
  maxNodeSize: 20_000,
  /** Largest coordinate or extent the diagram may span along one axis, in px. */
  maxExtent: 50_000,
  /** Rendered area (px²) at scale 1; PNG scale is lowered to fit it. */
  maxPixels: Number(process.env.CONVERTER_MAX_PIXELS ?? 40_000_000),
} as const

const isObject = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v)

function tooLarge(what: string): never {
  throw Errors.invalidParams(`Diagram is too large to render: ${what}`)
}

/**
 * Cheap, shape-agnostic checks over the whole payload (so they also cover the
 * v2/v3 formats that `importDiagram` normalises later), followed by
 * geometry checks for v4 nodes.
 */
export function assertRenderableModel(model: unknown): void {
  const stack: Array<{ value: unknown; depth: number }> = [
    { value: model, depth: 0 },
  ]
  let seen = 0
  while (stack.length > 0) {
    const { value, depth } = stack.pop()!
    if (++seen > RENDER_LIMITS.maxValues) tooLarge("too many values")
    if (typeof value === "string") {
      if (value.length > RENDER_LIMITS.maxStringLength) {
        tooLarge("a text value is too long")
      }
    } else if (typeof value === "object" && value !== null) {
      if (depth >= RENDER_LIMITS.maxDepth) tooLarge("nested too deeply")
      const children = Array.isArray(value) ? value : Object.values(value)
      for (const child of children)
        stack.push({ value: child, depth: depth + 1 })
    }
  }

  if (!isObject(model)) return
  const { nodes, edges } = model
  if (Array.isArray(edges) && edges.length > RENDER_LIMITS.maxEdges) {
    tooLarge(`more than ${RENDER_LIMITS.maxEdges} edges`)
  }
  if (!Array.isArray(nodes)) return
  if (nodes.length > RENDER_LIMITS.maxNodes) {
    tooLarge(`more than ${RENDER_LIMITS.maxNodes} nodes`)
  }

  let minX = Infinity
  let minY = Infinity
  let maxX = -Infinity
  let maxY = -Infinity
  for (const node of nodes) {
    if (!isObject(node)) continue
    const { width, height, position } = node
    for (const size of [width, height]) {
      if (typeof size === "number" && size > RENDER_LIMITS.maxNodeSize) {
        tooLarge(
          `a node is wider or taller than ${RENDER_LIMITS.maxNodeSize}px`
        )
      }
    }
    if (isObject(position)) {
      const { x, y } = position
      if (typeof x === "number" && Number.isFinite(x)) {
        minX = Math.min(minX, x)
        maxX = Math.max(maxX, x + (typeof width === "number" ? width : 0))
      }
      if (typeof y === "number" && Number.isFinite(y)) {
        minY = Math.min(minY, y)
        maxY = Math.max(maxY, y + (typeof height === "number" ? height : 0))
      }
    }
  }
  if (
    maxX - minX > RENDER_LIMITS.maxExtent ||
    maxY - minY > RENDER_LIMITS.maxExtent
  ) {
    tooLarge(`the diagram spans more than ${RENDER_LIMITS.maxExtent}px`)
  }
}
