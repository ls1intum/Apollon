import { DIAGRAM_FONT_FAMILY } from "@/fontStack"
import { unquote, type DiagramFace } from "./diagramFace"
import { INTER_FACES, type InterFace } from "./interFaces"

/** The set to preload before the editor has rendered the diagram's labels. */
export const diagramFontFaces = (italic: boolean) =>
  INTER_FACES.filter((face) => face.style === "normal" || italic)

const FONT_TIMEOUT_MS = 5000

class DiagramFontError extends Error {
  constructor(message: string, cause?: unknown) {
    super(message, { cause })
    this.name = "DiagramFontError"
  }
}

export const fontFaceSet = (): FontFaceSet | undefined => {
  if (typeof document === "undefined" || typeof FontFace !== "function") return
  const fonts = document.fonts
  if (
    typeof fonts?.load === "function" &&
    typeof fonts[Symbol.iterator] === "function"
  )
    return fonts
}

/** Makes canvas measurements and SVG layouts refresh when a face settles. */
type FontLoadListener = () => void

const listeners = new Set<FontLoadListener>()
let version = 0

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

const sources = new Map<InterFace, Promise<string>>()
const sourceOf = (entry: InterFace): Promise<string> => {
  let source = sources.get(entry)
  if (!source) {
    source = entry.load().then(({ default: url }) => url)
    sources.set(entry, source)
    void source.catch(() => sources.delete(entry))
  }
  return source
}

type FaceLoad = { promise: Promise<void>; failed: boolean }

const loadings = new WeakMap<FontFaceSet, Map<InterFace, FaceLoad>>()

const coversWeight = (descriptor: string, weight: number): boolean => {
  const named = (value: string) =>
    value === "normal" ? 400 : value === "bold" ? 700 : Number(value)
  const [low, high = low] = descriptor.trim().split(/\s+/).map(named)
  return weight >= low && weight <= high
}

const findFace = (fonts: FontFaceSet, entry: DiagramFace) => {
  let match: FontFace | undefined
  for (const face of fonts) {
    if (
      unquote(face.family) === DIAGRAM_FONT_FAMILY &&
      face.style === entry.style &&
      coversWeight(face.weight, entry.weight)
    )
      // Programmatically registered faces follow stylesheet faces in the set.
      // A replacement for a failed CSS face must be the one we measure with.
      match = face
  }
  return match
}

/** A pure read for measurements made during render. */
export const isDiagramFaceReady = (entry: DiagramFace): boolean => {
  const fonts = fontFaceSet()
  return !fonts || findFace(fonts, entry)?.status === "loaded"
}

/**
 * The same face operation serves live measurement and export. A face may be
 * declared by style.css, or registered from its lazy chunk when using editor.css.
 * Only query the owned family: fallback glyphs and host fonts have no bearing
 * on its readiness.
 */
export const loadDiagramFace = (
  entry: DiagramFace,
  retryFailed = false
): Promise<void> => {
  const fonts = fontFaceSet()
  const descriptor = INTER_FACES.find(
    (face) => face.style === entry.style && face.weight === entry.weight
  )
  if (!fonts || !descriptor) return Promise.resolve()

  let entries = loadings.get(fonts)
  if (!entries) {
    entries = new Map()
    loadings.set(fonts, entries)
  }
  const cached = entries.get(descriptor)
  // Measurement effects can run again when a face fails. Keep their attempt
  // cached and let the next export retry a failed face explicitly.
  if (cached && (!cached.failed || !retryFailed)) return cached.promise

  const load = (async () => {
    let face = findFace(fonts, entry)
    if (face?.status === "error" && !retryFailed) {
      throw new Error("Missing required Apollon Inter face")
    }
    if (!face || face.status === "error") {
      const failedFace = face
      const url = await sourceOf(descriptor)
      face = new FontFace(
        DIAGRAM_FONT_FAMILY,
        `url("${url}") format("woff2")`,
        {
          weight: String(entry.weight),
          style: entry.style,
          display: "swap",
        }
      )
      if (failedFace) {
        // A FontFace in the error state cannot be loaded again, and CSS faces
        // cannot be removed. Load just the replacement before registering it.
        await face.load()
        fonts.delete(failedFace)
        fonts.add(face)
        return
      }
      fonts.add(face)
    }
    if (face.status === "loaded") return
    const loaded = await fonts.load(
      `${entry.style} ${entry.weight} 16px "${DIAGRAM_FONT_FAMILY}"`
    )
    // An empty result can also be success from the browser's perspective.
    if (!loaded.some((item) => item === face && item.status === "loaded")) {
      throw new Error("Missing required Apollon Inter face")
    }
  })()
  const attempt = { promise: load, failed: false }
  entries.set(descriptor, attempt)
  void load.then(notifyFontLoad, () => {
    attempt.failed = true
    notifyFontLoad()
  })
  return load
}

/**
 * Wait for the required faces and, for compat output, their embeddable bytes.
 * One deadline covers both, including lazy chunks and builds that emit URLs.
 */
export const prepareDiagramFonts = async (
  faces: readonly DiagramFace[],
  embed: boolean
): Promise<string | undefined> => {
  const entries = INTER_FACES.filter((entry) =>
    faces.some(
      (face) => entry.style === face.style && entry.weight === face.weight
    )
  )
  if (!entries.length) return
  let timer: ReturnType<typeof setTimeout> | undefined
  try {
    return await Promise.race([
      (async () => {
        await Promise.all(entries.map((entry) => loadDiagramFace(entry, true)))
        if (embed) {
          const { embeddedDiagramFontCss } =
            await import("./diagramFontEmbedding")
          return embeddedDiagramFontCss(entries, sourceOf)
        }
      })(),
      new Promise<never>((_, reject) => {
        timer = setTimeout(
          () =>
            reject(
              new DiagramFontError(
                "The diagram font took too long to load. Please try again."
              )
            ),
          FONT_TIMEOUT_MS
        )
      }),
    ])
  } catch (error) {
    if (error instanceof DiagramFontError) throw error
    throw new DiagramFontError(
      "The diagram font could not be loaded. Please try again.",
      error
    )
  } finally {
    clearTimeout(timer)
  }
}
