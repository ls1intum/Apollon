import { useEffect, useMemo, useSyncExternalStore } from "react"
import {
  getFontLoadVersion,
  isMeasuredWithDiagramFont,
  requestFont,
  subscribeToFontLoads,
} from "@/utils/fontLoading"
import { measureTextWidth } from "@/utils/textUtils"
import {
  layoutTextInDiamond,
  layoutTextInEllipse,
  wrapTextInRect,
} from "@/utils/svgTextLayout"

/**
 * The text measurement functions, as of the document's current fonts. A new
 * object is returned once a font finishes loading, so a component that measures
 * inside `useMemo` lists it as a dependency and measures again with the real
 * face instead of keeping the fallback's widths.
 */
export type TextMeasurement = {
  /** Increases each time a font finished loading. */
  fontLoadVersion: number
  measureTextWidth: typeof measureTextWidth
  wrapTextInRect: typeof wrapTextInRect
  layoutTextInEllipse: typeof layoutTextInEllipse
  layoutTextInDiamond: typeof layoutTextInDiamond
  isMeasuredWithDiagramFont: typeof isMeasuredWithDiagramFont
}

const getServerFontLoadVersion = () => 0

/** The text measurement functions; a new object after every font load. */
export const useTextMeasurement = (): TextMeasurement => {
  const fontLoadVersion = useSyncExternalStore(
    subscribeToFontLoads,
    getFontLoadVersion,
    getServerFontLoadVersion
  )
  return useMemo(
    () => ({
      fontLoadVersion,
      measureTextWidth,
      wrapTextInRect,
      layoutTextInEllipse,
      layoutTextInDiamond,
      isMeasuredWithDiagramFont,
    }),
    [fontLoadVersion]
  )
}

/** A text and the canvas `font` shorthand it renders in. */
export type MeasuredLabel = { text: string; font: string }

/**
 * Width of the widest label, and whether it was measured with the diagram font
 * (see `isMeasuredWithDiagramFont`). A node may draw itself at least
 * `maxWidth` wide either way, but may save a size derived from it only when
 * `measuredWithDiagramFont` is true: a width measured with a font still
 * loading, a failed one or a fallback would put the browser's and operating
 * system's metrics into a diagram everyone shares. Asks for the faces the
 * labels need while they are missing.
 */
export const useLabelWidth = (
  labels: readonly MeasuredLabel[]
): { maxWidth: number; measuredWithDiagramFont: boolean } => {
  const measurement = useTextMeasurement()
  const result = useMemo(
    () => ({
      maxWidth: labels.reduce(
        (widest, { text, font }) =>
          Math.max(widest, measurement.measureTextWidth(text, font)),
        0
      ),
      measuredWithDiagramFont: labels.every(({ text, font }) =>
        measurement.isMeasuredWithDiagramFont(font, text)
      ),
    }),
    [labels, measurement]
  )
  useEffect(() => {
    if (result.measuredWithDiagramFont) return
    for (const { text, font } of labels) requestFont(font, text)
  }, [labels, result.measuredWithDiagramFont])
  return result
}
