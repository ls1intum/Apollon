import type { DiagramFontNeeds } from "./diagramFont"

/** Edge types whose «include» / «extend» keyword renders in italic. */
const ITALIC_LABEL_EDGE_TYPES = new Set(["UseCaseInclude", "UseCaseExtend"])

type ElementLike = { type?: string; data?: unknown }

/** Whether `value` holds `isAbstract: true` at any depth. */
const hasAbstract = (value: unknown): boolean => {
  if (Array.isArray(value)) return value.some(hasAbstract)
  if (!value || typeof value !== "object") return false
  return Object.entries(value).some(
    ([key, item]) =>
      (key === "isAbstract" && item === true) || hasAbstract(item)
  )
}

/**
 * What a diagram's text needs from the font: whether any of it renders in
 * italic. Abstract classes and members render their name in italic, and so do
 * the «include» / «extend» keywords.
 */
export const diagramFontNeeds = (
  nodes: readonly ElementLike[],
  edges: readonly ElementLike[]
): DiagramFontNeeds => ({
  italic:
    nodes.some((node) => hasAbstract(node.data)) ||
    edges.some(
      (edge) =>
        ITALIC_LABEL_EDGE_TYPES.has(edge.type ?? "") || hasAbstract(edge.data)
    ),
})
