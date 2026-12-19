import { Errors } from "../http/errors.js"

/**
 * Upper bounds for a model handed to the renderer. Real diagrams sit orders of
 * magnitude below every one of these; they exist so a malformed or generated
 * payload is rejected up front with a clear 422 instead of occupying a render
 * worker until its deadline.
 */
export const RENDER_LIMITS = {
  /** Nodes (v4) or elements (v2/v3) in a model. */
  maxNodes: 1_000,
  /** Edges (v4) or relationships (v2/v3) in a model. */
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

const isNumber = (v: unknown): v is number =>
  typeof v === "number" && Number.isFinite(v)

function tooLarge(what: string): never {
  throw Errors.invalidParams(`Diagram is too large to render: ${what}`)
}

/**
 * The renderer's importer accepts the model bare or wrapped under `model`, at
 * any depth, so limits must apply to every level it could end up reading from.
 */
function modelLevels(model: unknown): Record<string, unknown>[] {
  const levels: Record<string, unknown>[] = []
  let current = model
  while (isObject(current) && levels.length <= RENDER_LIMITS.maxDepth) {
    levels.push(current)
    current = current.model
  }
  return levels
}

const entries = (collection: unknown): unknown[] =>
  Array.isArray(collection)
    ? collection
    : isObject(collection)
      ? Object.values(collection)
      : []

type Box = {
  x: number | undefined
  y: number | undefined
  width: number | undefined
  height: number | undefined
}

const num = (v: unknown) => (isNumber(v) ? v : undefined)

/**
 * Every position/size an item could be read from: a v4 node carries `position`
 * plus `width`/`height`, a v2/v3 element carries `bounds`. Both are checked
 * whatever the format, since the importer, not this check, decides which applies.
 */
function boxesOf(item: Record<string, unknown>): Box[] {
  const boxes: Box[] = []
  const position = isObject(item.position) ? item.position : undefined
  boxes.push({
    x: num(position?.x),
    y: num(position?.y),
    width: num(item.width),
    height: num(item.height),
  })
  if (isObject(item.bounds)) {
    boxes.push({
      x: num(item.bounds.x),
      y: num(item.bounds.y),
      width: num(item.bounds.width),
      height: num(item.bounds.height),
    })
  }
  return boxes
}

function assertCollection(collection: unknown, max: number, label: string) {
  const items = entries(collection)
  if (items.length > max) tooLarge(`more than ${max} ${label}`)
  return items
}

/**
 * Cheap, shape-agnostic checks over the whole payload, followed by count and
 * geometry checks on every level the importer may read the model from.
 */
export function assertRenderableModel(model: unknown): void {
  // The value budget is enforced as children are queued, so a huge array is
  // rejected after at most `maxValues` entries instead of being copied whole.
  const stack: Array<{ value: unknown; depth: number }> = []
  let queued = 0
  const enqueue = (value: unknown, depth: number) => {
    if (++queued > RENDER_LIMITS.maxValues) tooLarge("too many values")
    stack.push({ value, depth })
  }
  enqueue(model, 0)
  while (stack.length > 0) {
    const { value, depth } = stack.pop()!
    if (typeof value === "string") {
      if (value.length > RENDER_LIMITS.maxStringLength) {
        tooLarge("a text value is too long")
      }
    } else if (typeof value === "object" && value !== null) {
      if (depth >= RENDER_LIMITS.maxDepth) tooLarge("nested too deeply")
      if (Array.isArray(value)) {
        for (const child of value) enqueue(child, depth + 1)
      } else {
        for (const key in value) {
          enqueue((value as Record<string, unknown>)[key], depth + 1)
        }
      }
    }
  }

  for (const level of modelLevels(model)) {
    // Each collection is checked on its own: which one the importer reads
    // depends on the format it detects, not on which field is present first.
    assertCollection(level.edges, RENDER_LIMITS.maxEdges, "edges")
    assertCollection(
      level.relationships,
      RENDER_LIMITS.maxEdges,
      "relationships"
    )
    const nodeLike = [
      ...assertCollection(level.nodes, RENDER_LIMITS.maxNodes, "nodes"),
      ...assertCollection(level.elements, RENDER_LIMITS.maxNodes, "elements"),
    ]

    let minX = Infinity
    let minY = Infinity
    let maxX = -Infinity
    let maxY = -Infinity
    for (const node of nodeLike) {
      if (!isObject(node)) continue
      for (const { x, y, width, height } of boxesOf(node)) {
        for (const size of [width, height]) {
          if (size !== undefined && size > RENDER_LIMITS.maxNodeSize) {
            tooLarge(
              `a node is wider or taller than ${RENDER_LIMITS.maxNodeSize}px`
            )
          }
        }
        if (x !== undefined) {
          minX = Math.min(minX, x)
          maxX = Math.max(maxX, x + (width ?? 0))
        }
        if (y !== undefined) {
          minY = Math.min(minY, y)
          maxY = Math.max(maxY, y + (height ?? 0))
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
}
