import { fileURLToPath } from "node:url"

/**
 * The Inter faces the server measures and draws diagram text with, by pdfmake
 * style. They are Inter 4.001, the build the library's bundled subset is cut
 * from, so a width measured here matches the editor's.
 */
export const INTER_FACES = {
  normal: "Inter-Regular.ttf",
  bold: "Inter-Bold.ttf",
  italics: "Inter-Italic.ttf",
  bolditalics: "Inter-BoldItalic.ttf",
} as const

export const interFacePath = (file: string): string =>
  fileURLToPath(new URL(`../../assets/fonts/${file}`, import.meta.url))
