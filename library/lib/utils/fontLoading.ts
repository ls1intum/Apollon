import { diagramFaceOf, hasDiagramGlyph } from "@/fonts/diagramFace"
import {
  fontFaceSet,
  isDiagramFaceReady,
  loadDiagramFace,
} from "@/fonts/diagramFont"

export { getFontLoadVersion, subscribeToFontLoads } from "@/fonts/diagramFont"

/** Save fitted sizes only once the owned face for this measurement is ready. */
export const isMeasuredWithDiagramFont = (
  font: string,
  text: string
): boolean => {
  if (!fontFaceSet() || !hasDiagramGlyph(text)) return true
  const face = diagramFaceOf(font)
  return !!face && isDiagramFaceReady(face)
}

/** Starts the shared face operation from an effect. */
export const requestFont = (font: string, text: string): void => {
  if (!hasDiagramGlyph(text)) return
  const face = diagramFaceOf(font)
  if (!face || isDiagramFaceReady(face)) return
  void loadDiagramFace(face).catch(() => undefined)
}
