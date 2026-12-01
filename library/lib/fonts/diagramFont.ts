import { FONT_FAMILY } from "@/fontStack"
import { INTER_FACES, type InterFace } from "./interFaces"

/**
 * Loads the bundled Inter on demand, face by face.
 *
 * Diagram text is measured on a canvas and drawn in Inter, so the editor needs
 * the exact faces it measures with. It used to get them from global
 * `@font-face` rules in `style.css`, which every page of a host downloaded
 * whether it showed a diagram or not. Now the editor registers a face through
 * the CSS Font Loading API the first time its text needs it: only that face's
 * file (a lazy chunk in the published build) is fetched, and only once an
 * editor or an export asks.
 *
 * A page that declares Inter itself — `style.css`, or a host's own rules — keeps
 * full control: this module then registers nothing and the browser loads the
 * declared faces as usual.
 *
 * Dependency-free apart from the generated face list: `fontLoading` imports it
 * at module init.
 */

const FAMILY = "Inter"

type FaceStyle = InterFace["style"]
type FaceWeight = InterFace["weight"]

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

const unquote = (family: string) => family.trim().replace(/^["']|["']$/g, "")

/**
 * The Inter face a canvas `font` shorthand (`[style] [weight] size family`)
 * resolves to, or `undefined` if its first family is not Inter. Weights snap
 * the way CSS font matching does with only 400 and 700 available.
 */
export const interFaceOf = (
  font: string
): { style: FaceStyle; weight: FaceWeight } | undefined => {
  const match =
    /^\s*(.*?)\s*\d*\.?\d+(?:px|pt|em|rem|%)(?:\/\S+)?\s+(.+)$/.exec(font)
  if (!match) return undefined
  const [, prefix, families] = match
  if (unquote(families.split(",")[0]) !== FAMILY) return undefined

  const tokens = prefix.split(/\s+/)
  const style: FaceStyle = tokens.some((t) => t === "italic" || t === "oblique")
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

const keyOf = (face: Pick<InterFace, "weight" | "style">) =>
  `${face.weight}/${face.style}`

/** Whether a face of Inter is declared by anything but this module. */
const pageDeclaresInter = (fonts: FontFaceSet): boolean => {
  for (const face of fonts) {
    if (!ownFaces.has(face) && unquote(face.family) === FAMILY) return true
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
        const face = new FontFace(FAMILY, `url("${url}") format("woff2")`, {
          style: entry.style,
          weight: String(entry.weight),
          display: "swap",
        })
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
 * Registers the Inter face `font`, a canvas `font` shorthand, draws with.
 * Returns a promise that settles (never rejects) once the face has loaded or
 * failed, or `undefined` when nothing is pending: it already has, `font` isn't
 * Inter, or the page declares Inter itself.
 */
export const requestDiagramFace = (font: string): Promise<void> | undefined => {
  const fonts = fontFaceSet()
  if (!fonts) return undefined
  const face = interFaceOf(font)
  if (!face || pageDeclaresInter(fonts)) return undefined

  const entry = INTER_FACES.find(
    (candidate) =>
      candidate.style === face.style && candidate.weight === face.weight
  )
  if (!entry) return undefined
  const registration = register(fonts, entry)
  return registration.settled ? undefined : registration.promise
}

const shorthandsFor = (styles: readonly FaceStyle[]) =>
  styles.flatMap((style) =>
    [400, 700].map((weight) => `${style} ${weight} 16px ${FONT_FAMILY}`)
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
