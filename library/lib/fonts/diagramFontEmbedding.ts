import { DIAGRAM_FONT_FAMILY } from "@/fontStack"
import type { InterFace } from "./interFaces"

const toBase64 = (bytes: Uint8Array): string => {
  let binary = ""
  const chunk = 0x8000
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk))
  }
  return btoa(binary)
}

/** The face's file as a `data:` URL, fetching it when the build emitted a file. */
const dataUrlOf = async (url: string): Promise<string> => {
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
  faces: readonly InterFace[],
  sourceOf: (face: InterFace) => Promise<string>
): Promise<string> => {
  const rules = await Promise.all(
    faces.map(
      async (face) => `@font-face {
  font-family: "${DIAGRAM_FONT_FAMILY}";
  font-style: ${face.style};
  font-weight: ${face.weight};
  font-display: swap;
  src: url(${await dataUrlOf(await sourceOf(face))}) format("woff2");
}`
    )
  )
  return rules.join("\n")
}
