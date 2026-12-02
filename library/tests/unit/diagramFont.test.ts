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
  load() {
    this.status = "loaded"
    return Promise.resolve(this)
  }
}

class FakeFontFaceSet extends EventTarget {
  [Symbol.iterator]() {
    return this.faces[Symbol.iterator]()
  }
  faces: { family: string }[] = []
  add = vi.fn((face: { family: string }) => {
    this.faces.push(face)
    return this
  })
  load = vi.fn(() => Promise.resolve([]))
  check = vi.fn(() => true)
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

describe("requestDiagramFace", () => {
  it("registers the face a font draws with, once", async () => {
    const { requestDiagramFace } = await importRegistry()

    const pending = requestDiagramFace(`700 16px ${FONT_FAMILY}`)
    expect(pending).toBeInstanceOf(Promise)
    await pending
    expect(added()).toEqual(["normal 700"])

    // Loaded: nothing left to wait for, and nothing registered twice.
    expect(requestDiagramFace(`700 16px ${FONT_FAMILY}`)).toBeUndefined()
    expect(fonts.add).toHaveBeenCalledTimes(1)

    await requestDiagramFace(`italic 400 16px ${FONT_FAMILY}`)
    expect(added().sort()).toEqual(["italic 400", "normal 700"])
  })

  it("registers nothing when the editor's stylesheet declares the faces", async () => {
    fonts.faces.push({ family: '"Apollon Inter"' })
    const { requestDiagramFace } = await importRegistry()
    expect(requestDiagramFace(`400 16px ${FONT_FAMILY}`)).toBeUndefined()
    expect(fonts.add).not.toHaveBeenCalled()
  })

  it("ignores a host's own Inter and registers the bundled face", async () => {
    fonts.faces.push({ family: "Inter" })
    const { requestDiagramFace } = await importRegistry()
    await requestDiagramFace(`400 16px ${FONT_FAMILY}`)
    expect(added()).toEqual(["normal 400"])
    expect((fonts.add.mock.calls[0][0] as unknown as FakeFontFace).family).toBe(
      "Apollon Inter"
    )
  })

  it("registers nothing for a font that isn't the diagram font", async () => {
    const { requestDiagramFace } = await importRegistry()
    expect(requestDiagramFace("400 16px Arial")).toBeUndefined()
    expect(fonts.add).not.toHaveBeenCalled()
  })
})

describe("loadDiagramFonts", () => {
  it("loads regular and bold, and italic only when the diagram uses it", async () => {
    const { loadDiagramFonts } = await importRegistry()

    await loadDiagramFonts({ italic: false })
    expect(added().sort()).toEqual(["normal 400", "normal 700"])

    await loadDiagramFonts({ italic: true })
    expect(added().sort()).toEqual([
      "italic 400",
      "italic 700",
      "normal 400",
      "normal 700",
    ])
  })

  it("still asks the browser to load the faces the stylesheet declares", async () => {
    fonts.faces.push({ family: "Apollon Inter" })
    const { loadDiagramFonts } = await importRegistry()
    await loadDiagramFonts({ italic: false })
    expect(fonts.add).not.toHaveBeenCalled()
    expect(fonts.load).toHaveBeenCalledWith('normal 400 16px "Apollon Inter"')
  })

  it("never asks the browser for a host's own Inter", async () => {
    const { loadDiagramFonts } = await importRegistry()
    await loadDiagramFonts({ italic: true })
    expect(fonts.load).toHaveBeenCalledTimes(4)
    for (const [font] of fonts.load.mock.calls as unknown as [string][])
      expect(font).toMatch(/16px "Apollon Inter"$/)
  })
})

describe("embeddedDiagramFontCss", () => {
  it("embeds just the faces the diagram uses, as data URLs", async () => {
    // Vitest resolves `?url` to a path under the library root; serve it from
    // disk, as a host's server would.
    vi.stubGlobal("fetch", async (url: string) => {
      return new Response(readFileSync(join(import.meta.dirname, "../..", url)))
    })
    await importRegistry()
    const { embeddedDiagramFontCss } =
      await import("@/fonts/diagramFontEmbedding")
    const css = await embeddedDiagramFontCss({ italic: false })

    expect(css.match(/@font-face/g)).toHaveLength(2)
    expect(css).toContain("font-weight: 400")
    expect(css).toContain("font-weight: 700")
    expect(css).not.toContain("font-style: italic")
    expect(
      css.match(/url\(data:font\/woff2;base64,[A-Za-z0-9+/=]+\)/g)
    ).toHaveLength(2)

    const withItalic = await embeddedDiagramFontCss({ italic: true })
    expect(withItalic.match(/@font-face/g)).toHaveLength(4)
  })

  it("still embeds the faces that loaded when one fails", async () => {
    vi.stubGlobal("fetch", async (url: string) =>
      url.includes("700-italic")
        ? new Response(null, { status: 503 })
        : new Response(readFileSync(join(import.meta.dirname, "../..", url)))
    )
    await importRegistry()
    const { embeddedDiagramFontCss } =
      await import("@/fonts/diagramFontEmbedding")
    const css = await embeddedDiagramFontCss({ italic: true })
    expect(css.match(/@font-face/g)).toHaveLength(3)
    expect(css).not.toMatch(/font-style: italic;\s*font-weight: 700/)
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
