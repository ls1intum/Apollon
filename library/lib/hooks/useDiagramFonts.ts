import { useEffect, useMemo } from "react"
import { diagramFontFaces, loadDiagramFace } from "@/fonts/diagramFont"
import { diagramFontNeeds } from "@/fonts/diagramFontNeeds"

type ElementLike = { type?: string; data?: unknown }

/**
 * Starts loading the Inter faces a diagram's text uses as soon as it is shown
 * or changes, so they are usually ready before the text is measured. Text that
 * is measured before then waits for its face through `useTextMeasurement`.
 */
export const useDiagramFonts = (
  nodes: readonly ElementLike[],
  edges: readonly ElementLike[]
): void => {
  const { italic } = useMemo(
    () => diagramFontNeeds(nodes, edges),
    [nodes, edges]
  )
  useEffect(() => {
    for (const face of diagramFontFaces(italic)) {
      void loadDiagramFace(face).catch(() => undefined)
    }
  }, [italic])
}
