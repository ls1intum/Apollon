import { DIAGRAM_FONT_FAMILY } from "@/fontStack"
import { DIAGRAM_GLYPHS } from "./interFaces"

/** A family name without the quotes CSS allows around it. */
export const unquote = (family: string): string =>
  family.trim().replace(/^["']|["']$/g, "")

export const hasDiagramGlyph = (text: string): boolean =>
  DIAGRAM_GLYPHS.test(text.trim())

export type DiagramFace = { style: "normal" | "italic"; weight: 400 | 700 }

/** A canvas `font` shorthand: `[style] [weight]`, size, family list. */
const SHORTHAND = /^\s*(.*?)\s*(\d*\.?\d+(?:px|pt|em|rem|%)(?:\/\S+)?)\s+(.+)$/

/**
 * The face of the diagram font a canvas `font` shorthand
 * (`[style] [weight] size family`) draws with, or `undefined` when its first
 * family is another one. Weights snap the way CSS font matching does with only
 * the bundled 400 and 700 faces available.
 */
export const diagramFaceOf = (font: string): DiagramFace | undefined => {
  const match = SHORTHAND.exec(font)
  if (!match) return undefined
  const [, prefix, , families] = match
  if (unquote(families.split(",")[0]) !== DIAGRAM_FONT_FAMILY) return undefined

  const tokens = prefix.split(/\s+/)
  const style = tokens.some((t) => t === "italic" || t === "oblique")
    ? "italic"
    : "normal"
  const weightToken = tokens.find((t) => /^\d+$/.test(t) || t === "bold")
  const weight =
    weightToken === undefined
      ? 400
      : weightToken === "bold"
        ? 700
        : +weightToken
  return { style, weight: weight > 500 ? 700 : 400 }
}
