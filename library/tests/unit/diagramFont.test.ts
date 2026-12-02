import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { readFileSync, readdirSync } from "node:fs"
import { join } from "node:path"
import { FONT_FAMILY } from "@/fontStack"
import { diagramFontNeeds } from "@/fonts/diagramFontNeeds"
import { __testing } from "@/utils/exportUtils"

// jsdom implements neither `document.fonts` nor `FontFace`. These stand-ins
// record what the registry adds; a face "loads" when the test settles it.

class FakeFontFace {
  status: FontFaceLoadStatus = "unloaded"
  constructor(
    readonly family: string,
    readonly source: string,
    readonly descriptors: FontFaceDescriptors
  ) {}

  get style() {
    return this.descriptors.style
  }

  get weight() {
    return this.descriptors.weight
  }
}

class FakeFontFaceSet extends EventTarget {
  [Symbol.iterator]() {
    return this.faces[Symbol.iterator]()
  }
  faces: FakeFontFace[] = []
  add = vi.fn((face: FakeFontFace) => {
    this.faces.push(face)
    return this
  })
  load = vi.fn(async (font: string) => {
    const matches = this.faces.filter(
      ({ family, style, weight }) =>
        font === `${style} ${weight} 16px "${family}"`
    )
    for (const face of matches) face.status = "loaded"
    return matches
  })
}

let fonts: FakeFontFaceSet

async function importRegistry() {
  vi.resetModules()
  Object.defineProperty(document, "fonts", {
    configurable: true,
    get: () => fonts,
  })
  vi.stubGlobal("FontFace", FakeFontFace)
  return import("@/fonts/diagramFont")
}

const added = () =>
  fonts.add.mock.calls.map(([face]) => {
    const { style, weight } = (face as unknown as FakeFontFace).descriptors
    return `${style} ${weight}`
  })

beforeEach(() => {
  fonts = new FakeFontFaceSet()
})

afterEach(() => {
  delete (document as { fonts?: unknown }).fonts
  vi.unstubAllGlobals()
})

describe("diagramFaceOf", () => {
  it("resolves a canvas font shorthand to the bundled face it draws with", async () => {
    const { diagramFaceOf } = await import("@/fonts/diagramFace")
    expect(diagramFaceOf(`400 16px ${FONT_FAMILY}`)).toEqual({
      style: "normal",
      weight: 400,
    })
    expect(diagramFaceOf(`italic 700 16px ${FONT_FAMILY}`)).toEqual({
      style: "italic",
      weight: 700,
    })
    // CSS matching with only 400 and 700: 500 takes 400, 600 takes 700.
    expect(diagramFaceOf(`500 12px ${FONT_FAMILY}`)?.weight).toBe(400)
    expect(diagramFaceOf(`600 12px ${FONT_FAMILY}`)?.weight).toBe(700)
    expect(diagramFaceOf(`bold 12px "Apollon Inter", Inter`)?.weight).toBe(700)
  })

  it("ignores fonts that don't lead with the diagram font, Inter included", async () => {
    const { diagramFaceOf } = await import("@/fonts/diagramFace")
    expect(diagramFaceOf("400 16px Inter, sans-serif")).toBeUndefined()
    expect(diagramFaceOf("400 16px Arial")).toBeUndefined()
    expect(diagramFaceOf("not a font")).toBeUndefined()
  })
})

describe("loadDiagramFace", () => {
  it("uses the same load for live text measurement and export", async () => {
    const { loadDiagramFace, diagramFontFaces, prepareDiagramFonts } =
      await importRegistry()
    const bold = { weight: 700, style: "normal" } as const
    const loading = loadDiagramFace(bold)
    await Promise.all([
      loading,
      prepareDiagramFonts(diagramFontFaces(false), false),
    ])
    expect(added().sort()).toEqual(["normal 400", "normal 700"])
    expect(fonts.load).toHaveBeenCalledTimes(2)
  })

  it("loads faces declared by the stylesheet and ignores host faces", async () => {
    const host = new FakeFontFace("inter", "", {
      style: "normal",
      weight: "400",
    })
    const declared = new FakeFontFace("Apollon Inter", "", {
      style: "normal",
      weight: "400",
    })
    fonts.faces.push(host, declared)
    const { loadDiagramFace } = await importRegistry()
    await loadDiagramFace({ style: "normal", weight: 400 })
    expect(fonts.add).not.toHaveBeenCalled()
    expect(declared.status).toBe("loaded")
    expect(host.status).toBe("unloaded")
  })
})

describe("prepareDiagramFonts", () => {
  it("embeds regular and bold, and italic only where needed", async () => {
    // Serve the emitted asset URL as a host would.
    vi.stubGlobal("fetch", async (url: string) => {
      return new Response(readFileSync(join(import.meta.dirname, "../..", url)))
    })
    const { diagramFontFaces, prepareDiagramFonts } = await importRegistry()
    const css = await prepareDiagramFonts(diagramFontFaces(false), true)

    expect(css?.match(/@font-face/g)).toHaveLength(2)
    expect(css).toContain("font-weight: 400")
    expect(css).toContain("font-weight: 700")
    expect(css).not.toContain("font-style: italic")
    expect(
      css?.match(/url\(data:font\/woff2;base64,[A-Za-z0-9+/=]+\)/g)
    ).toHaveLength(2)

    const withItalic = await prepareDiagramFonts(diagramFontFaces(true), true)
    expect(withItalic?.match(/@font-face/g)).toHaveLength(4)
  })

  it("reports failure when the font set returns no required face", async () => {
    fonts.load.mockResolvedValue([])
    const { diagramFontFaces, prepareDiagramFonts } = await importRegistry()
    await expect(
      prepareDiagramFonts(diagramFontFaces(false), false)
    ).rejects.toThrow("The diagram font could not be loaded")
  })

  it("rejects rather than embedding a partial set of faces", async () => {
    vi.stubGlobal("fetch", async (url: string) =>
      url.includes("700-italic")
        ? new Response(null, { status: 503 })
        : new Response(readFileSync(join(import.meta.dirname, "../..", url)))
    )
    const { diagramFontFaces, prepareDiagramFonts } = await importRegistry()
    await expect(
      prepareDiagramFonts(diagramFontFaces(true), true)
    ).rejects.toThrow("The diagram font could not be loaded")
  })
})

describe("diagramFontNeeds", () => {
  it("needs no italic for a diagram without abstract elements", () => {
    const needs = diagramFontNeeds(
      [
        {
          type: "class",
          data: {
            name: "Student",
            methods: [{ name: "+ enroll()", isAbstract: false }],
          },
        },
      ],
      [{ type: "ClassBidirectional", data: { label: "attends" } }]
    )
    expect(needs.italic).toBe(false)
  })

  it("needs italic for abstract members and «include» / «extend»", () => {
    expect(
      diagramFontNeeds(
        [{ data: { methods: [{ name: "run()", isAbstract: true }] } }],
        []
      ).italic
    ).toBe(true)
    expect(diagramFontNeeds([], [{ type: "UseCaseExtend" }]).italic).toBe(true)
  })
})

describe("embedFontFaceCss", () => {
  const { embedFontFaceCss } = __testing
  const SVG_NS = "http://www.w3.org/2000/svg"
  const makeSvg = () => {
    const svg = document.createElementNS(SVG_NS, "svg")
    svg.appendChild(document.createElementNS(SVG_NS, "g"))
    return svg
  }
  const CSS = '@font-face { font-family: "Apollon Inter"; }'

  it("inserts the @font-face style as the first child (before any <text>)", () => {
    const svg = makeSvg()
    embedFontFaceCss(svg, CSS)
    const first = svg.firstElementChild
    expect(first?.tagName).toBe("style")
    expect(first?.getAttribute("data-apollon-fonts")).toBe("")
  })

  it("is idempotent", () => {
    const svg = makeSvg()
    embedFontFaceCss(svg, CSS)
    embedFontFaceCss(svg, CSS)
    expect(svg.querySelectorAll("style[data-apollon-fonts]")).toHaveLength(1)
  })
})

// The woff2 files ship base64-inlined in lazy chunks (and in the legacy
// style.css), where size-limit's webpack preset can't measure them, so budget
// the source bytes here. The ceilings guard against re-adding CJK, the full
// ~410 KB TTF, or the stylistic features the subset drops.
describe("bundled woff2 budget", () => {
  const dir = join(import.meta.dirname, "../../lib/assets/fonts")
  const files = readdirSync(dir).filter((name) => name.endsWith(".woff2"))

  // One file per face holds every supported script: a browser doesn't kern
  // across two font files, so splitting scripts would change label widths.
  it("ships one file per face", () => {
    expect(files.sort()).toEqual([
      "inter-400-italic.woff2",
      "inter-400-normal.woff2",
      "inter-700-italic.woff2",
      "inter-700-normal.woff2",
    ])
  })

  it.each(files)("%s stays within budget (< 80 KB)", (name) => {
    const bytes = readFileSync(join(dir, name)).byteLength
    expect(bytes).toBeGreaterThan(40_000)
    expect(bytes).toBeLessThan(80_000)
  })
})
