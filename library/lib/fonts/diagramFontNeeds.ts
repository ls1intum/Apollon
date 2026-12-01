import type { DiagramFontNeeds } from "./diagramFont"

/** Edge types whose «include» / «extend» keyword renders in italic. */
const ITALIC_LABEL_EDGE_TYPES = new Set(["UseCaseInclude", "UseCaseExtend"])

type ElementLike = { type?: string; data?: unknown }

const collect = (
  value: unknown,
  text: string[],
  italic: { found: boolean }
) => {
  if (typeof value === "string") {
    text.push(value)
  } else if (Array.isArray(value)) {
    for (const item of value) collect(item, text, italic)
  } else if (value && typeof value === "object") {
    for (const [key, item] of Object.entries(value)) {
      // Abstract classes and members render their name in italic.
      if (key === "isAbstract" && item === true) italic.found = true
      collect(item, text, italic)
    }
  }
}

/**
 * What a diagram's text needs from the font: its characters, and whether any
 * of it renders in italic. Reads node and edge data, which holds every label.
 */
export const diagramFontNeeds = (
  nodes: readonly ElementLike[],
  edges: readonly ElementLike[]
): DiagramFontNeeds => {
  const text: string[] = []
  const italic = { found: false }
  for (const element of [...nodes, ...edges])
    collect(element.data, text, italic)
  if (edges.some((edge) => ITALIC_LABEL_EDGE_TYPES.has(edge.type ?? "")))
    italic.found = true
  return { text: text.join("\n"), italic: italic.found }
}
