import { FONT_FAMILY } from "@/fontStack"

/**
 * Tracks when web fonts finish loading, so diagram text measured with a
 * fallback face can be measured again with the real one.
 *
 * Diagram text is measured on a canvas (`measureText`, @chenglou/pretext), and
 * a canvas never waits for a web font: until a face has loaded it silently
 * measures with the next family in the stack. Those fallback widths differ from
 * the diagram font's by several per cent and from one operating system to the
 * next. Hence the invariant the editor keeps: a size derived from text is
 * saved into a diagram only when the text was measured with the diagram font
 * itself. Anything else — a font still loading, one that failed, one that was
 * never declared — may be drawn, but never saved.
 *
 * - `isMeasuredWithDiagramFont` answers that question. It only reads, so it is
 *   safe to call while rendering.
 * - `requestFont` asks the browser to load a face. It starts a download, so it
 *   belongs in an effect.
 * - `subscribeToFontLoads` / `getFontLoadVersion` change whenever the
 *   document's fonts finish loading or fail to, which is when to measure again.
 *
 * Depends on nothing but the font stack: the text-layout utilities import it
 * at module init.
 */

type FontLoadListener = () => void

const listeners = new Set<FontLoadListener>()
/** Loads already requested, by font and text: each is asked for once. */
const requested = new Set<string>()
let version = 0

const unquote = (family: string) => family.trim().replace(/^["']|["']$/g, "")

/** The family diagram text is measured and drawn in: the stack's first. */
const DIAGRAM_FAMILY = unquote(FONT_FAMILY.split(",")[0])

const fontFaceSet = (): FontFaceSet | undefined =>
  typeof document === "undefined" ? undefined : document.fonts

const notifyFontLoad = (): void => {
  version += 1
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

export type DiagramFace = { style: "normal" | "italic"; weight: 400 | 700 }

/**
 * The face of the diagram font a canvas `font` shorthand
 * (`[style] [weight] size family`) draws with, or `undefined` when its first
 * family is another one. Weights snap the way CSS font matching does with only
 * the bundled 400 and 700 faces available.
 */
export const diagramFaceOf = (font: string): DiagramFace | undefined => {
  const match =
    /^\s*(.*?)\s*\d*\.?\d+(?:px|pt|em|rem|%)(?:\/\S+)?\s+(.+)$/.exec(font)
  if (!match) return undefined
  const [, prefix, families] = match
  if (unquote(families.split(",")[0]) !== DIAGRAM_FAMILY) return undefined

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

/** CSS `font-weight` descriptor of a face: one weight or a range. */
const coversWeight = (descriptor: string, weight: number): boolean => {
  const named = (value: string) =>
    value === "normal" ? 400 : value === "bold" ? 700 : Number(value)
  const [low, high = low] = descriptor.trim().split(/\s+/).map(named)
  return weight >= low && weight <= high
}

const hasLoadedFace = (fonts: FontFaceSet, face: DiagramFace): boolean => {
  for (const candidate of fonts) {
    if (
      candidate.status === "loaded" &&
      unquote(candidate.family) === DIAGRAM_FAMILY &&
      candidate.style === face.style &&
      coversWeight(candidate.weight, face.weight)
    )
      return true
  }
  return false
}

/**
 * Whether measuring `text` in `font` (a canvas `font` shorthand) now uses the
 * diagram font: `font` names it first, a face of it for that style and weight
 * has loaded, and nothing else `text` needs is still loading. Only then may a
 * size derived from the measurement be saved.
 *
 * A pure read. It changes after a font load, which `subscribeToFontLoads`
 * reports, and it never starts one: see `requestFont`.
 *
 * Without the CSS Font Loading API (jsdom, the conversion server) no web font
 * can load; the canvas measures with the fonts the environment registered, so
 * the answer is `true`.
 */
export const isMeasuredWithDiagramFont = (font: string, text = ""): boolean => {
  const fonts = fontFaceSet()
  if (!fonts || typeof fonts.check !== "function") return true
  const face = diagramFaceOf(font)
  if (!face) return false
  try {
    return fonts.check(font, text) && hasLoadedFace(fonts, face)
  } catch {
    // `check` throws on a font shorthand it can't parse.
    return false
  }
}

/**
 * Asks the browser to load the faces `text` in `font` needs: a canvas
 * measurement alone does not reliably start a font load. Each font and text is
 * requested once; a face that fails stays failed for the page, and its text
 * keeps the fallback on screen without being saved. Starts a download, so call
 * it from an effect, not while rendering.
 */
export const requestFont = (font: string, text = ""): void => {
  const fonts = fontFaceSet()
  if (!fonts || typeof fonts.load !== "function") return
  const key = `${font}\u001f${text}`
  if (requested.has(key)) return
  requested.add(key)
  // A failed load fires `loadingerror`, which already notifies subscribers.
  fonts.load(font, text).catch(() => undefined)
}
