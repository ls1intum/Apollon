/**
 * Tracks when web fonts finish loading, so diagram text measured with a
 * fallback face can be measured again with the real one.
 *
 * Diagram text is measured on a canvas (`measureText`, @chenglou/pretext), and
 * a canvas never waits for a web font: until the face has loaded it silently
 * measures with the next family in the stack. Those fallback widths differ from
 * Inter's by several per cent, so a measurement is only final once the font it
 * names has loaded. This module tells the editor two things:
 *
 * - when to measure again: `subscribeToFontLoads` / `getFontLoadVersion` change
 *   whenever the document's fonts finish loading (or fail to);
 * - whether a measurement is final: `isFontSettled` is true once the font has
 *   loaded, failed to load, or was never declared (no web font is coming).
 *
 * Leaf module on purpose: the text-layout utilities import it at module init.
 */

type FontLoadListener = () => void

const listeners = new Set<FontLoadListener>()
/** Fonts whose load failed. Their fallback measurement is as final as it gets. */
const failedFonts = new Set<string>()
/** Load requests already issued since the last font load, by font and text. */
const requestedFonts = new Set<string>()
let version = 0

const fontFaceSet = (): FontFaceSet | undefined =>
  typeof document === "undefined" ? undefined : document.fonts

const notifyFontLoad = (): void => {
  version += 1
  requestedFonts.clear()
  for (const listener of [...listeners]) listener()
}

const watched = fontFaceSet()
if (watched && typeof watched.addEventListener === "function") {
  watched.addEventListener("loadingdone", notifyFontLoad)
  watched.addEventListener("loadingerror", notifyFontLoad)
}

/**
 * Calls `listener` after the document's fonts finished loading or failed to
 * load. Returns the function that removes it.
 */
export const subscribeToFontLoads = (
  listener: FontLoadListener
): (() => void) => {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

/** Increases each time the document's fonts finished loading or failed to. */
export const getFontLoadVersion = (): number => version

/**
 * Whether measuring `text` in `font` (a canvas `font` shorthand) now gives its
 * final width: the faces it needs have loaded, failed to load, or none is
 * declared, so no web font is coming that would change the result.
 *
 * When a face is still missing, this also asks the browser to load it: a canvas
 * measurement alone does not reliably start a font load. The answer changes
 * after a font load, which `subscribeToFontLoads` reports.
 */
export const isFontSettled = (font: string, text = ""): boolean => {
  const fonts = fontFaceSet()
  if (!fonts || typeof fonts.check !== "function") return true
  if (failedFonts.has(font)) return true

  let loaded: boolean
  try {
    loaded = fonts.check(font, text)
  } catch {
    // An unparsable font shorthand matches no web font at all.
    return true
  }
  if (loaded) return true

  const request = `${font}\u001f${text}`
  if (!requestedFonts.has(request) && typeof fonts.load === "function") {
    requestedFonts.add(request)
    fonts.load(font, text).catch(() => {
      failedFonts.add(font)
      notifyFontLoad()
    })
  }
  return false
}
