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
    const { style, weight, unicodeRange } = (face as unknown as FakeFontFace)
      .descriptors
    return `${style} ${weight} ${unicodeRange?.startsWith("U+0020") ? "latin" : "greek-cyrillic"}`
  })

beforeEach(() => {
  fonts = new FakeFontFaceSet()
})

afterEach(() => {
  delete (document as { fonts?: unknown }).fonts
  vi.unstubAllGlobals()
})

describe("interFaceOf", () => {
  it("resolves a canvas font shorthand to the Inter face it draws with", async () => {
    const { interFaceOf } = await importRegistry()
    expect(interFaceOf(`400 16px ${FONT_FAMILY}`)).toEqual({
      style: "normal",
      weight: 400,
    })
    expect(interFaceOf(`italic 700 16px ${FONT_FAMILY}`)).toEqual({
      style: "italic",
      weight: 700,
    })
    // CSS matching with only 400 and 700: 500 takes 400, 600 takes 700.
    expect(interFaceOf(`500 12px ${FONT_FAMILY}`)?.weight).toBe(400)
    expect(interFaceOf(`600 12px ${FONT_FAMILY}`)?.weight).toBe(700)
    expect(interFaceOf(`bold 12px "Inter", sans-serif`)?.weight).toBe(700)
  })

  it("ignores fonts that don't lead with Inter", async () => {
    const { interFaceOf } = await importRegistry()
    expect(interFaceOf("400 16px Arial, Inter")).toBeUndefined()
    expect(interFaceOf("not a font")).toBeUndefined()
  })
})

describe("interGroupsOf", () => {
  it("always includes Latin and adds Greek/Cyrillic only for their letters", async () => {
    const { interGroupsOf } = await importRegistry()
    expect(interGroupsOf("Prüfungsverwaltung – Ærø")).toEqual(["latin"])
    expect(interGroupsOf("Tiếng Việt")).toEqual(["latin"])
    expect(interGroupsOf("λ-calculus")).toEqual(["latin", "greek-cyrillic"])
    expect(interGroupsOf("Студент")).toEqual(["latin", "greek-cyrillic"])
  })
})

describe("requestDiagramFaces", () => {
  it("registers only the face and groups the text needs, once", async () => {
    const { requestDiagramFaces } = await importRegistry()

    const pending = requestDiagramFaces(`700 16px ${FONT_FAMILY}`, "Student")
    expect(pending).toBeInstanceOf(Promise)
    await pending
    expect(added()).toEqual(["normal 700 latin"])

    // Loaded: nothing left to wait for, and nothing registered twice.
    expect(
      requestDiagramFaces(`700 16px ${FONT_FAMILY}`, "Student")
    ).toBeUndefined()
    expect(fonts.add).toHaveBeenCalledTimes(1)

    await requestDiagramFaces(`italic 400 16px ${FONT_FAMILY}`, "λ")
    expect(added().sort()).toEqual([
      "italic 400 greek-cyrillic",
      "italic 400 latin",
      "normal 700 latin",
    ])
  })

  it("registers nothing when the page declares Inter itself", async () => {
    fonts.faces.push({ family: '"Inter"' })
    const { requestDiagramFaces } = await importRegistry()
    expect(
      requestDiagramFaces(`400 16px ${FONT_FAMILY}`, "Student")
    ).toBeUndefined()
    expect(fonts.add).not.toHaveBeenCalled()
  })

  it("registers nothing for a font that isn't Inter", async () => {
    const { requestDiagramFaces } = await importRegistry()
    expect(requestDiagramFaces("400 16px Arial", "Student")).toBeUndefined()
    expect(fonts.add).not.toHaveBeenCalled()
  })
})

describe("loadDiagramFonts", () => {
  it("loads regular and bold, and italic only when the diagram uses it", async () => {
    const { loadDiagramFonts } = await importRegistry()

    await loadDiagramFonts({ text: "Student", italic: false })
    expect(added().sort()).toEqual(["normal 400 latin", "normal 700 latin"])

    await loadDiagramFonts({ text: "Student", italic: true })
    expect(added().sort()).toEqual([
      "italic 400 latin",
      "italic 700 latin",
      "normal 400 latin",
      "normal 700 latin",
    ])
  })

  it("still asks the browser to load the faces a page declares itself", async () => {
    fonts.faces.push({ family: "Inter" })
    const { loadDiagramFonts } = await importRegistry()
    await loadDiagramFonts({ text: "Student", italic: false })
    expect(fonts.add).not.toHaveBeenCalled()
    expect(fonts.load).toHaveBeenCalledWith(
      `normal 400 16px ${FONT_FAMILY}`,
      "Student"
    )
  })
})

describe("embeddedDiagramFontCss", () => {
  it("embeds just the faces the diagram uses, as data URLs", async () => {
    // Vitest resolves `?url` to a path under the library root; serve it from
    // disk, as a host's server would.
    vi.stubGlobal("fetch", async (url: string) => {
      return new Response(readFileSync(join(import.meta.dirname, "../..", url)))
    })
    const { embeddedDiagramFontCss } = await importRegistry()
    const css = await embeddedDiagramFontCss({ text: "Student", italic: false })

    expect(css.match(/@font-face/g)).toHaveLength(2)
    expect(css).toContain("font-weight: 400")
    expect(css).toContain("font-weight: 700")
    expect(css).not.toContain("font-style: italic")
    expect(
      css.match(/url\(data:font\/woff2;base64,[A-Za-z0-9+/=]+\)/g)
    ).toHaveLength(2)

    const withItalic = await embeddedDiagramFontCss({
      text: "Σ",
      italic: true,
    })
    expect(withItalic.match(/@font-face/g)).toHaveLength(8)
  })
})

describe("diagramFontNeeds", () => {
  it("collects every label and spots text that renders in italic", () => {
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
    expect(needs.text).toContain("Student")
    expect(needs.text).toContain("+ enroll()")
    expect(needs.text).toContain("attends")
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
  const CSS = '@font-face { font-family: "Inter"; }'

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

  it("ships one file per face for each character group", () => {
    expect(files.sort()).toEqual(
      ["greek-cyrillic", "latin"]
        .flatMap((group) =>
          ["400-italic", "400-normal", "700-italic", "700-normal"].map(
            (face) => `inter-${group}-${face}.woff2`
          )
        )
        .sort()
    )
  })

  it.each(files)("%s stays within budget", (name) => {
    const bytes = readFileSync(join(dir, name)).byteLength
    const budget = name.includes("latin") ? 55_000 : 30_000
    expect(bytes).toBeGreaterThan(10_000)
    expect(bytes).toBeLessThan(budget)
  })
})
