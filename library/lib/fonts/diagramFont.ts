import { DIAGRAM_FONT_FAMILY } from "@/fontStack"
import { diagramFaceOf, unquote } from "./diagramFace"
import { INTER_FACES, type InterFace } from "./interFaces"

/**
 * Loads the bundled Inter on demand, face by face, under its own family name.
 *
 * Diagram text is measured on a canvas and drawn in Inter, so the editor needs
 * the exact faces it measures with — the same ones the server and the exports
 * use. The ownership contract:
 *
 * - Apollon owns the family `Apollon Inter` (`DIAGRAM_FONT_FAMILY`). Only
 *   Apollon declares it, with the bundled faces: `style.css` declares all of
 *   them up front, and otherwise this module registers each face through the
 *   CSS Font Loading API the first time a diagram needs it, from a lazy chunk.
 * - A host's `Inter` is the host's. The editor never measures or draws diagram
 *   text with it, whichever build or faces it is, and never declares or
 *   overrides it.
 *
 * So a page that loads only `editor.css` downloads no font until an editor or
 * an export asks, and every page measures diagrams with the same faces.
 *
 * Dependency-free apart from the font stack and the generated face list:
 * `fontLoading` imports it at module init.
 */

type FaceStyle = InterFace["style"]

/** What the faces of a diagram must cover. */
export type DiagramFontNeeds = {
  /** Whether anything renders in italic. */
  italic: boolean
}

type Registration = { promise: Promise<void>; settled: boolean }

/** Faces this module registered or is fetching, by weight and style. */
const registrations = new Map<string, Registration>()
const ownFaces = new WeakSet<FontFace>()

const fontFaceSet = (): FontFaceSet | undefined =>
  typeof document === "undefined" || typeof FontFace === "undefined"
    ? undefined
    : document.fonts

const keyOf = (face: Pick<InterFace, "weight" | "style">) =>
  `${face.weight}/${face.style}`

/** Whether `style.css` (or the web app's copy of its rules) declares the faces. */
const stylesheetDeclaresFaces = (fonts: FontFaceSet): boolean => {
  for (const face of fonts) {
    if (!ownFaces.has(face) && unquote(face.family) === DIAGRAM_FONT_FAMILY)
      return true
  }
  return false
}

const register = (fonts: FontFaceSet, entry: InterFace): Registration => {
  const key = keyOf(entry)
  const existing = registrations.get(key)
  if (existing) return existing

  const registration: Registration = {
    settled: false,
    promise: entry
      .load()
      .then(({ default: url }) => {
        const face = new FontFace(
          DIAGRAM_FONT_FAMILY,
          `url("${url}") format("woff2")`,
          {
            style: entry.style,
            weight: String(entry.weight),
            display: "swap",
          }
        )
        ownFaces.add(face)
        fonts.add(face)
        return face.load()
      })
      // A face that fails to load stays in the set with status "error", where
      // `FontFaceSet.check` and `load` report it; callers need no rejection.
      .then(
        () => undefined,
        () => undefined
      )
      .finally(() => {
        registration.settled = true
      }),
  }
  registrations.set(key, registration)
  return registration
}

/**
 * Registers the bundled face `font`, a canvas `font` shorthand, draws with.
 * Returns a promise that settles (never rejects) once the face has loaded or
 * failed, or `undefined` when nothing is pending: it already has, `font`
 * doesn't lead with the diagram font, or the editor's stylesheet declares the
 * faces already.
 */
export const requestDiagramFace = (font: string): Promise<void> | undefined => {
  const fonts = fontFaceSet()
  if (!fonts) return undefined
  const face = diagramFaceOf(font)
  if (!face || stylesheetDeclaresFaces(fonts)) return undefined

  const entry = INTER_FACES.find(
    (candidate) =>
      candidate.style === face.style && candidate.weight === face.weight
  )
  if (!entry) return undefined
  const registration = register(fonts, entry)
  return registration.settled ? undefined : registration.promise
}

// Only the diagram font: loading the whole stack would also fetch a host's own
// `Inter`, which diagrams never use.
const shorthandsFor = (styles: readonly FaceStyle[]) =>
  styles.flatMap((style) =>
    [400, 700].map(
      (weight) => `${style} ${weight} 16px "${DIAGRAM_FONT_FAMILY}"`
    )
  )

/**
 * Loads every face a diagram needs before it is measured: regular and bold,
 * and italic when `needs.italic`. Works whether the faces come from this module
 * or from the page's own rules, and never rejects; a face that fails to load
 * leaves its text in a fallback.
 */
export const loadDiagramFonts = async (
  needs: DiagramFontNeeds
): Promise<void> => {
  const fonts = fontFaceSet()
  if (!fonts) return
  const styles: FaceStyle[] = needs.italic ? ["normal", "italic"] : ["normal"]
  await Promise.all(
    shorthandsFor(styles).map(async (font) => {
      await requestDiagramFace(font)
      await fonts.load(font)
    })
  ).catch(() => undefined)
}
