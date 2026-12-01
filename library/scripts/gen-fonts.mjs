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

// The editor's woff2 is split into two groups, each a separate file per face,
// so a diagram downloads only what its text uses. Every Latin-script language
// stays in one group: a browser does not kern across two font files, so a word
// that mixed groups would measure differently from the server's single TTF.
// Greek and Cyrillic don't kern against Latin, so splitting them off is free.
// Keep the union in lockstep with isCoveredCodePoint in
// standalone/server/src/services/glyph-coverage.ts, which owns the authenticity
// rationale and warns on anything outside.
const GROUPS = {
  latin: [
    [0x20, 0x7e], // Basic Latin
    [0xa0, 0xff], // Latin-1 Supplement (« » U+00AB/BB, ×, ÷, accented latin)
    [0x100, 0x17f], // Latin Extended-A
    [0x180, 0x24f], // Latin Extended-B (Vietnamese ư/ơ U+01AF/01A1, …)
    [0x300, 0x36f], // Combining diacritics (decomposed Vietnamese, accents)
    [0x1e00, 0x1eff], // Latin Extended Additional (Vietnamese precomposed)
    [0x2013, 0x2014], // en / em dash
    [0x2018, 0x201f], // smart quotes
    [0x2026, 0x2026], // horizontal ellipsis … (overflow truncation marker)
  ],
  "greek-cyrillic": [
    [0x370, 0x3ff], // Greek and Coptic (λ, Σ, α…)
    [0x400, 0x4ff], // Cyrillic (modern Russian/Ukrainian/…)
  ],
}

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

const charsOf = (ranges) => {
  let chars = ""
  for (const [a, b] of ranges) {
    for (let c = a; c <= b; c++) chars += String.fromCodePoint(c)
  }
  return chars
}

const hex = (n) => n.toString(16).toUpperCase().padStart(4, "0")
const unicodeRange = (ranges) =>
  ranges
    .map(([a, b]) => (a === b ? `U+${hex(a)}` : `U+${hex(a)}-${hex(b)}`))
    .join(", ")

const woff2Name = (group, face) =>
  `inter-${group}-${face.weight}-${face.style}.woff2`

const sources = new Map()
for (const face of FACES) {
  sources.set(face, await readFile(resolve(SRC_DIR, `${face.source}.ttf`)))
}

// The truetype faces feed @tumaet/apollon/export (resvg fontBuffers and the
// jsPDF VFS, neither of which reads woff2): one file per face, every group, all
// features, so exported PNG/PDF glyphs are identical to what the editor draws.
const allRanges = Object.values(GROUPS).flat()
for (const face of FACES) {
  const ttf = await subsetFont(sources.get(face), charsOf(allRanges), {
    targetFormat: "truetype",
  })
  await writeFile(resolve(OUT_DIR, `${face.source}.ttf`), ttf)
  // eslint-disable-next-line no-console
  console.log(`${face.source}.ttf: ${ttf.length} bytes`)
}

for (const [group, ranges] of Object.entries(GROUPS)) {
  for (const face of FACES) {
    const woff2 = await subsetFont(sources.get(face), charsOf(ranges), {
      targetFormat: "woff2",
      keepFeatures: WOFF2_FEATURES,
    })
    await writeFile(resolve(OUT_DIR, woff2Name(group, face)), woff2)
    // eslint-disable-next-line no-console
    console.log(`${woff2Name(group, face)}: ${woff2.length} bytes`)
  }
}

const GENERATED = "Generated by library/scripts/gen-fonts.mjs. Do not edit."

const css = `/* ${GENERATED}
 *
 * Inter as global @font-face rules, for hosts that load the editor's
 * \`style.css\` and for the standalone web app, which also sets its interface
 * in Inter. The editor itself doesn't need them: without these rules it loads
 * the faces a diagram uses on demand (lib/fonts/diagramFont.ts).
 */
${Object.entries(GROUPS)
  .flatMap(([group, ranges]) =>
    FACES.map(
      (face) => `
@font-face {
  font-family: "Inter";
  font-style: ${face.style};
  font-weight: ${face.weight};
  font-display: swap;
  src: url("../assets/fonts/${woff2Name(group, face)}") format("woff2");
  unicode-range: ${unicodeRange(ranges)};
}`
    )
  )
  .join("\n")}
`

const ts = `// ${GENERATED}

/** A Unicode block range, inclusive on both ends. */
export type CodePointRange = readonly [first: number, last: number]

/** The character groups the bundled Inter is split into, one file per face each. */
export const INTER_GROUPS = {
${Object.entries(GROUPS)
  .map(
    ([group, ranges]) => `  ${JSON.stringify(group)}: {
    ranges: [${ranges.map(([a, b]) => `[0x${hex(a)}, 0x${hex(b)}]`).join(", ")}] as readonly CodePointRange[],
    unicodeRange: ${JSON.stringify(unicodeRange(ranges))},
  },`
  )
  .join("\n")}
} as const

export type InterGroup = keyof typeof INTER_GROUPS

export type InterFace = {
  group: InterGroup
  style: "normal" | "italic"
  weight: 400 | 700
  /** Resolves to the woff2's URL; a \`data:\` URL in the published build. */
  load: () => Promise<{ default: string }>
}

// One dynamic import per file, so the build emits each face as its own chunk
// and an editor fetches only the faces it registers.
export const INTER_FACES: readonly InterFace[] = [
${Object.keys(GROUPS)
  .flatMap((group) =>
    FACES.map(
      (face) => `  {
    group: ${JSON.stringify(group)},
    style: ${JSON.stringify(face.style)},
    weight: ${face.weight},
    load: () => import("@/assets/fonts/${woff2Name(group, face)}?url"),
  },`
    )
  )
  .join("\n")}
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
