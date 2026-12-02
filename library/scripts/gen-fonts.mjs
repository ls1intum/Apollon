// Regenerate the bundled Inter shipped in lib/assets/fonts/, plus the two files
// that describe it: lib/styles/fonts.css and lib/fonts/interFaces.ts.
//
// Subsets from the SAME Inter TTFs the visual-regression harness renders with
// (standalone/webapp/tests/fonts — Inter 4.001, git-9221beed3) so canvas
// measureText metrics stay byte-identical to what resvg draws — the basis of
// the determinism guarantee. Run: pnpm --filter @tumaet/apollon run gen:fonts
//
// Coverage: Latin + Greek + Cyrillic + Vietnamese (the scripts the server's
// full Inter TTF also renders, so editor and server agree), plus the
// punctuation Apollon emits (guillemets «», … ellipsis, en/em dashes). Labels in
// scripts Inter lacks (CJK, emoji, Arabic, Hebrew) fall back to a system font;
// the server warns on those (standalone server glyph-coverage.ts).
//
// Licensing: Inter's OFL header declares no Reserved Font Name, so these
// subsets keep the family name "Inter" (OFL clause 3 only restricts a declared
// RFN). The license text ships beside the font (LICENSE-InterFont, emitted by
// the Vite build) per OFL clause 2.

import subsetFont from "subset-font"
import * as prettier from "prettier"
import { readFile, writeFile } from "node:fs/promises"
import { dirname, resolve } from "node:path"
import { fileURLToPath } from "node:url"

const here = dirname(fileURLToPath(import.meta.url))
const SRC_DIR = resolve(here, "../../standalone/webapp/tests/fonts")
const LIB_DIR = resolve(here, "../lib")
const OUT_DIR = resolve(LIB_DIR, "assets/fonts")

// Every script Apollon supports stays in one file per face. Punctuation,
// guillemets and quotes belong to no script, so a browser shapes them in one
// run with the Greek or Cyrillic letters around them, and Inter kerns those
// pairs (Т. or «Т). A browser shapes each font file separately, so splitting
// the letters and the punctuation into two files would drop that kerning and
// make such labels measure differently from the server's single TTF. Keep these
// ranges in
// lockstep with isCoveredCodePoint in
// standalone/server/src/services/glyph-coverage.ts, which owns the authenticity
// rationale and warns on anything outside.
const RANGES = [
  [0x20, 0x7e], // Basic Latin
  [0xa0, 0xff], // Latin-1 Supplement (« » U+00AB/BB, ×, ÷, accented latin)
  [0x100, 0x17f], // Latin Extended-A
  [0x180, 0x24f], // Latin Extended-B (Vietnamese ư/ơ U+01AF/01A1, …)
  [0x300, 0x36f], // Combining diacritics (decomposed Vietnamese, accents)
  [0x370, 0x3ff], // Greek and Coptic (λ, Σ, α…)
  [0x400, 0x4ff], // Cyrillic (modern Russian/Ukrainian/…)
  [0x1e00, 0x1eff], // Latin Extended Additional (Vietnamese precomposed)
  [0x2013, 0x2014], // en / em dash
  [0x2018, 0x201f], // smart quotes
  [0x2026, 0x2026], // horizontal ellipsis … (overflow truncation marker)
]

// Holes in those ranges in the pinned Inter cmap, common to all four faces.
// CSS Font Loading matches declared ranges, so use the actual glyph coverage
// when deciding whether text needs a face at all.
const MISSING_GLYPHS = new Set(
  charsOfRanges([
    [0x00ad, 0x00ad],
    [0x0149, 0x0149],
    [0x01c4, 0x01c4],
    [0x0305, 0x0305],
    [0x030b, 0x030b],
    [0x030d, 0x030e],
    [0x0310, 0x0312],
    [0x0314, 0x0314],
    [0x0316, 0x031a],
    [0x031c, 0x0322],
    [0x0324, 0x0325],
    [0x0329, 0x032b],
    [0x032d, 0x0336],
    [0x0339, 0x0341],
    [0x0344, 0x0345],
    [0x0370, 0x0373],
    [0x0377, 0x0379],
    [0x0380, 0x0383],
    [0x038b, 0x038b],
    [0x038d, 0x038d],
    [0x03a2, 0x03a2],
    [0x03d8, 0x03db],
    [0x03de, 0x03ef],
    [0x03f7, 0x03f8],
    [0x03fb, 0x03fb],
    [0x047a, 0x047f],
    [0x049e, 0x049f],
    [0x1e9c, 0x1e9c],
  ])
)

// The faces: italic backs abstract classes and methods. Real faces, not a
// synthetic slant, so canvas measureText, the editor, resvg and jsPDF agree.
const FACES = [
  { source: "Inter-Regular", weight: 400, style: "normal" },
  { source: "Inter-Bold", weight: 700, style: "normal" },
  { source: "Inter-Italic", weight: 400, style: "italic" },
  { source: "Inter-BoldItalic", weight: 700, style: "italic" },
]

// OpenType features the woff2 keeps: what browsers apply by default, plus
// `tnum` for `font-variant-numeric: tabular-nums`. Dropping the stylistic sets
// and character variants nothing enables shrinks each file by about a quarter
// without changing a single default advance width.
const WOFF2_FEATURES = [
  "kern",
  "liga",
  "calt",
  "ccmp",
  "locl",
  "mark",
  "mkmk",
  "rlig",
  "rclt",
  "clig",
  "rvrn",
  "dist",
  "tnum",
]

function* charsOfRanges(ranges) {
  for (const [a, b] of ranges) {
    for (let c = a; c <= b; c++) yield c
  }
}

const subsetText = String.fromCodePoint(...charsOfRanges(RANGES))
const coveredRanges = []
for (const cp of charsOfRanges(RANGES)) {
  if (MISSING_GLYPHS.has(cp)) continue
  const last = coveredRanges.at(-1)
  if (last && last[1] === cp - 1) last[1] = cp
  else coveredRanges.push([cp, cp])
}
const escape = (cp) => `\\u${cp.toString(16).padStart(4, "0")}`
const glyphClass = coveredRanges
  .map(([a, b]) => (a === b ? escape(a) : `${escape(a)}-${escape(b)}`))
  .join("")

const woff2Name = (face) => `inter-${face.weight}-${face.style}.woff2`

const sources = new Map()
for (const face of FACES) {
  sources.set(face, await readFile(resolve(SRC_DIR, `${face.source}.ttf`)))
}

// The truetype faces feed @tumaet/apollon/export (resvg fontBuffers and the
// jsPDF VFS, neither of which reads woff2): one file per face, every group, all
// features, so exported PNG/PDF glyphs are identical to what the editor draws.
for (const face of FACES) {
  const ttf = await subsetFont(sources.get(face), subsetText, {
    targetFormat: "truetype",
  })
  await writeFile(resolve(OUT_DIR, `${face.source}.ttf`), ttf)
  // eslint-disable-next-line no-console
  console.log(`${face.source}.ttf: ${ttf.length} bytes`)
}

for (const face of FACES) {
  const woff2 = await subsetFont(sources.get(face), subsetText, {
    targetFormat: "woff2",
    keepFeatures: WOFF2_FEATURES,
  })
  await writeFile(resolve(OUT_DIR, woff2Name(face)), woff2)
  // eslint-disable-next-line no-console
  console.log(`${woff2Name(face)}: ${woff2.length} bytes`)
}

const GENERATED = "Generated by library/scripts/gen-fonts.mjs. Do not edit."

const css = `/* ${GENERATED}
 *
 * The bundled Inter as global @font-face rules under Apollon's own family name,
 * for hosts that load the editor's \`style.css\` and for the standalone web app,
 * which also sets its interface in it. The editor itself doesn't need them:
 * without these rules it loads the faces a diagram uses on demand
 * (lib/fonts/diagramFont.ts).
 */
${FACES.map(
  (face) => `
@font-face {
  font-family: "Apollon Inter";
  font-style: ${face.style};
  font-weight: ${face.weight};
  font-display: swap;
  src: url("../assets/fonts/${woff2Name(face)}") format("woff2");
}`
).join("\n")}
`

const ts = `// ${GENERATED}

// Unicode codepoints present in every bundled face.
export const DIAGRAM_GLYPHS =
  // Match combining marks individually as well as base characters.
  // eslint-disable-next-line no-misleading-character-class
  /[${glyphClass}]/

export type InterFace = {
  style: "normal" | "italic"
  weight: 400 | 700
  /** Resolves to the woff2's URL; a \`data:\` URL in the published build. */
  load: () => Promise<{ default: string }>
}

// One dynamic import per file, so the build emits each face as its own chunk
// and an editor fetches only the faces it registers.
export const INTER_FACES: readonly InterFace[] = [
${FACES.map(
  (face) => `  {
    style: ${JSON.stringify(face.style)},
    weight: ${face.weight},
    load: () => import("@/assets/fonts/${woff2Name(face)}?url"),
  },`
).join("\n")}
]
`

const write = async (path, source, parser) => {
  const options = (await prettier.resolveConfig(path)) ?? {}
  await writeFile(path, await prettier.format(source, { ...options, parser }))
  // eslint-disable-next-line no-console
  console.log(`wrote ${path}`)
}
await write(resolve(LIB_DIR, "styles/fonts.css"), css, "css")
await write(resolve(LIB_DIR, "fonts/interFaces.ts"), ts, "typescript")
