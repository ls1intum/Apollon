import { FONT_FAMILY } from "@/fontStack"
import {
  INTER_FACES,
  INTER_GROUPS,
  type InterFace,
  type InterGroup,
} from "./interFaces"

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
  /** All text of the diagram, to pick the character groups it uses. */
  text: string
  /** Whether anything renders in italic. */
  italic: boolean
}

type Registration = { promise: Promise<void>; settled: boolean }

/** Faces this module registered or is fetching, by group, weight and style. */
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

/** The character groups `text` draws from. Latin is always included. */
export const interGroupsOf = (text: string): InterGroup[] => {
  const groups = new Set<InterGroup>(["latin"])
  for (const char of text) {
    const codePoint = char.codePointAt(0) ?? 0
    for (const [group, { ranges }] of Object.entries(INTER_GROUPS)) {
      if (
        ranges.some(([first, last]) => codePoint >= first && codePoint <= last)
      )
        groups.add(group as InterGroup)
    }
  }
  return [...groups]
}

const keyOf = (face: Pick<InterFace, "group" | "weight" | "style">) =>
  `${face.group}/${face.weight}/${face.style}`

const facesFor = (styles: readonly FaceStyle[], text: string): InterFace[] => {
  const groups = interGroupsOf(text)
  return INTER_FACES.filter(
    (face) => styles.includes(face.style) && groups.includes(face.group)
  )
}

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
          unicodeRange: INTER_GROUPS[entry.group].unicodeRange,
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
 * Registers the Inter faces needed to draw `text` in `font`, a canvas `font`
 * shorthand. Returns a promise that settles (never rejects) once those faces
 * have loaded or failed, or `undefined` when nothing is pending: they already
 * have, `font` isn't Inter, or the page declares Inter itself.
 */
export const requestDiagramFaces = (
  font: string,
  text: string
): Promise<void> | undefined => {
  const fonts = fontFaceSet()
  if (!fonts) return undefined
  const face = interFaceOf(font)
  if (!face || pageDeclaresInter(fonts)) return undefined

  const groups = interGroupsOf(text)
  const pending = INTER_FACES.filter(
    (entry) =>
      entry.style === face.style &&
      entry.weight === face.weight &&
      groups.includes(entry.group)
  )
    .map((entry) => register(fonts, entry))
    .filter((registration) => !registration.settled)
  return pending.length === 0
    ? undefined
    : Promise.all(pending.map(({ promise }) => promise)).then(() => undefined)
}

const shorthandsFor = (styles: readonly FaceStyle[]) =>
  styles.flatMap((style) =>
    [400, 700].map((weight) => `${style} ${weight} 16px ${FONT_FAMILY}`)
  )

/**
 * Loads every face a diagram needs before it is measured: regular and bold,
 * italic when `needs.italic`, in each character group its text uses. Works
 * whether the faces come from this module or from the page's own rules, and
 * never rejects; a face that fails to load leaves its text in a fallback.
 */
export const loadDiagramFonts = async (
  needs: DiagramFontNeeds
): Promise<void> => {
  const fonts = fontFaceSet()
  if (!fonts) return
  const styles: FaceStyle[] = needs.italic ? ["normal", "italic"] : ["normal"]
  await Promise.all(
    shorthandsFor(styles).map(async (font) => {
      await requestDiagramFaces(font, needs.text)
      await fonts.load(font, needs.text)
    })
  ).catch(() => undefined)
}

const toBase64 = (bytes: Uint8Array): string => {
  let binary = ""
  const chunk = 0x8000
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk))
  }
  return btoa(binary)
}

/** The face's file as a `data:` URL, fetching it when the build emitted a file. */
const dataUrlOf = async (face: InterFace): Promise<string> => {
  const { default: url } = await face.load()
  if (url.startsWith("data:")) return url
  const response = await fetch(url)
  if (!response.ok) throw new Error(`Failed to load font ${url}`)
  const bytes = new Uint8Array(await response.arrayBuffer())
  return `data:font/woff2;base64,${toBase64(bytes)}`
}

/**
 * `@font-face` rules embedding the faces a diagram needs as `data:` URLs, so a
 * standalone SVG renders in Inter wherever it is opened.
 */
export const embeddedDiagramFontCss = async (
  needs: DiagramFontNeeds
): Promise<string> => {
  const styles: FaceStyle[] = needs.italic ? ["normal", "italic"] : ["normal"]
  const rules = await Promise.all(
    facesFor(styles, needs.text).map(
      async (face) => `@font-face {
  font-family: "${FAMILY}";
  font-style: ${face.style};
  font-weight: ${face.weight};
  font-display: swap;
  src: url(${await dataUrlOf(face)}) format("woff2");
  unicode-range: ${INTER_GROUPS[face.group].unicodeRange};
}`
    )
  )
  return rules.join("\n")
}
