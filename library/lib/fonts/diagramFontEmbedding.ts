import { DIAGRAM_FONT_FAMILY } from "@/fontStack"
import { INTER_FACES, type InterFace } from "./interFaces"
import type { DiagramFontNeeds } from "./diagramFont"

// Only standalone SVG exports embed the font, so this lives apart from the
// registry and loads with the export.

type FaceStyle = InterFace["style"]

const facesFor = (styles: readonly FaceStyle[]): InterFace[] =>
  INTER_FACES.filter((face) => styles.includes(face.style))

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
  // A face that fails to load is left out; the others are still embedded.
  const rules = await Promise.allSettled(
    facesFor(styles).map(
      async (face) => `@font-face {
  font-family: "${DIAGRAM_FONT_FAMILY}";
  font-style: ${face.style};
  font-weight: ${face.weight};
  font-display: swap;
  src: url(${await dataUrlOf(face)}) format("woff2");
}`
    )
  )
  return rules
    .flatMap((rule) => (rule.status === "fulfilled" ? [rule.value] : []))
    .join("\n")
}
