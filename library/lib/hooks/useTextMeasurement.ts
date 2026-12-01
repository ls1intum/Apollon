import { useMemo, useSyncExternalStore } from "react"
import {
  getFontLoadVersion,
  isFontSettled,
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
  isFontSettled: typeof isFontSettled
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
      isFontSettled,
    }),
    [fontLoadVersion]
  )
}

/** A text and the canvas `font` shorthand it renders in. */
export type MeasuredLabel = { text: string; font: string }

/**
 * Width of the widest label, and whether that width is final: measured with
 * the faces the labels name rather than a fallback, because they have loaded,
 * failed to load, or are not web fonts. A node may grow to fit `maxWidth`
 * either way, but should save a size derived from it only once `fontSettled`
 * is true; otherwise a slow font load writes the fallback's widths into the
 * diagram.
 */
export const useLabelWidth = (
  labels: readonly MeasuredLabel[]
): { maxWidth: number; fontSettled: boolean } => {
  const measurement = useTextMeasurement()
  return useMemo(
    () => ({
      maxWidth: labels.reduce(
        (widest, { text, font }) =>
          Math.max(widest, measurement.measureTextWidth(text, font)),
        0
      ),
      fontSettled: labels.every(({ text, font }) =>
        measurement.isFontSettled(font, text)
      ),
    }),
    [labels, measurement]
  )
}
