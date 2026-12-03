import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { act, renderHook } from "@testing-library/react"
import { FONT_FAMILY } from "@/fontStack"

// Diagram text is measured on a canvas, which measures with a fallback face
// until the web font has loaded. These tests stand in for the browser's
// `document.fonts` (jsdom has none) and check the invariant the editor keeps:
// a measurement counts as made with the diagram font only once that font's
// face has loaded — never because it failed or was never declared — and
// reading that answer never starts a download.

const REGULAR = `400 16px ${FONT_FAMILY}`
const ITALIC = `italic 400 16px ${FONT_FAMILY}`

type Face = { family: string; style: string; weight: string; status: string }

class FakeFontFaceSet extends EventTarget {
  [Symbol.iterator]() {
    return this.faces[Symbol.iterator]()
  }
  faces: Face[] = []
  load = vi.fn((_font: string) => Promise.resolve(this.faces))

  declare(style = "normal", weight = "400", status = "unloaded") {
    const face = { family: '"Apollon Inter"', style, weight, status }
    this.faces.push(face)
    return face
  }

  /** Every declared face finishes, as `status` says. */
  finish(status: "loaded" | "error") {
    for (const face of this.faces) face.status = status
    this.dispatchEvent(
      new Event(status === "loaded" ? "loadingdone" : "loadingerror")
    )
  }
}

let fonts: FakeFontFaceSet

/** Import fresh modules that see `fonts` as the document's font set. */
async function importWithFonts() {
  vi.resetModules()
  Object.defineProperty(document, "fonts", {
    configurable: true,
    get: () => fonts,
  })
  vi.stubGlobal("FontFace", class {})
  return {
    ...(await import("@/utils/fontLoading")),
    ...(await import("@/utils/svgTextLayout")),
    ...(await import("@/hooks/useTextMeasurement")),
  }
}

beforeEach(() => {
  fonts = new FakeFontFaceSet()
})

afterEach(() => {
  delete (document as { fonts?: unknown }).fonts
  vi.unstubAllGlobals()
})

describe("isMeasuredWithDiagramFont", () => {
  it("is true without a font loading API, where no web font can load", async () => {
    vi.resetModules()
    const { isMeasuredWithDiagramFont } = await import("@/utils/fontLoading")
    expect(isMeasuredWithDiagramFont(REGULAR, "Student")).toBe(true)
  })

  it("becomes true once the face has loaded, and never starts a load itself", async () => {
    fonts.declare()
    const { isMeasuredWithDiagramFont } = await importWithFonts()

    expect(isMeasuredWithDiagramFont(REGULAR, "Student")).toBe(false)
    fonts.finish("loaded")
    expect(isMeasuredWithDiagramFont(REGULAR, "Student")).toBe(true)
    expect(fonts.load).not.toHaveBeenCalled()
  })

  it("stays false when the face failed to load", async () => {
    fonts.declare()
    const { isMeasuredWithDiagramFont } = await importWithFonts()
    fonts.finish("error")
    expect(isMeasuredWithDiagramFont(REGULAR, "Student")).toBe(false)
  })

  it("stays false when the page declares no diagram font at all", async () => {
    // `FontFaceSet.check` is true when no face matches: the fallback is all
    // there is, but its widths depend on the system, so they don't count.
    const { isMeasuredWithDiagramFont } = await importWithFonts()
    expect(isMeasuredWithDiagramFont(REGULAR, "Student")).toBe(false)
  })

  it("needs the face of the measured style and weight", async () => {
    fonts.declare("normal", "400", "loaded")
    const { isMeasuredWithDiagramFont } = await importWithFonts()
    expect(isMeasuredWithDiagramFont(REGULAR, "Student")).toBe(true)
    expect(isMeasuredWithDiagramFont(ITALIC, "Student")).toBe(false)
    expect(
      isMeasuredWithDiagramFont(`700 16px ${FONT_FAMILY}`, "Student")
    ).toBe(false)
  })

  it("accepts a face whose weight range covers the measured weight", async () => {
    fonts.declare("normal", "100 900", "loaded")
    const { isMeasuredWithDiagramFont } = await importWithFonts()
    expect(
      isMeasuredWithDiagramFont(`600 12px ${FONT_FAMILY}`, "Student")
    ).toBe(true)
  })

  it("counts widths while unrelated host fonts are loading or failed", async () => {
    fonts.declare("normal", "400", "loaded")
    fonts.faces.push(
      { family: "Inter", style: "normal", weight: "400", status: "loading" },
      { family: "inter", style: "normal", weight: "700", status: "error" }
    )
    const { isMeasuredWithDiagramFont } = await importWithFonts()
    expect(isMeasuredWithDiagramFont(REGULAR, "Student")).toBe(true)
  })

  it("is false for a font that doesn't lead with the diagram font", async () => {
    fonts.declare("normal", "400", "loaded")
    const { isMeasuredWithDiagramFont } = await importWithFonts()
    expect(isMeasuredWithDiagramFont("400 16px Arial", "Student")).toBe(false)
  })
})

describe("requestFont", () => {
  it("asks the browser for each owned face once", async () => {
    const regular = fonts.declare()
    fonts.declare("italic", "400")
    const { requestFont } = await importWithFonts()
    const { loadDiagramFace } = await import("@/fonts/diagramFont")
    requestFont(REGULAR, "Student")
    requestFont(REGULAR, "Student")
    const loading = loadDiagramFace({ style: "normal", weight: 400 })
    regular.status = "error"
    await expect(loading).rejects.toThrow("Missing required Apollon Inter face")
    requestFont(REGULAR, "Student")
    expect(fonts.load).toHaveBeenCalledTimes(1)
    expect(fonts.load).toHaveBeenCalledWith('normal 400 16px "Apollon Inter"')

    requestFont(ITALIC, "Student")
    expect(fonts.load).toHaveBeenCalledTimes(2)
  })
})

describe("font loads", () => {
  it("notify subscribers and advance the version", async () => {
    const { getFontLoadVersion, subscribeToFontLoads } = await importWithFonts()
    const listener = vi.fn()
    const unsubscribe = subscribeToFontLoads(listener)
    const before = getFontLoadVersion()

    fonts.finish("loaded")
    expect(listener).toHaveBeenCalledTimes(1)
    expect(getFontLoadVersion()).toBe(before + 1)

    unsubscribe()
    fonts.dispatchEvent(new Event("loadingerror"))
    expect(listener).toHaveBeenCalledTimes(1)
    expect(getFontLoadVersion()).toBe(before + 2)
  })

  it("discard text layouts measured with the fallback face", async () => {
    // The canvas mock measures every character `charWidth` wide; the web font
    // arriving makes characters narrower, so the same text needs fewer lines.
    let charWidth = 12
    const getContext = HTMLCanvasElement.prototype.getContext
    HTMLCanvasElement.prototype.getContext = function () {
      return {
        font: "",
        measureText: (text: string) => ({ width: text.length * charWidth }),
      } as unknown as CanvasRenderingContext2D
    } as unknown as typeof getContext

    try {
      const { wrapTextInRect } = await importWithFonts()
      const text = "Register a student for the final examination"
      const fallback = wrapTextInRect(text, 200, { fontSize: 16 })

      charWidth = 6
      fonts.finish("loaded")
      const loaded = wrapTextInRect(text, 200, { fontSize: 16 })

      expect(loaded.lines.length).toBeLessThan(fallback.lines.length)
    } finally {
      HTMLCanvasElement.prototype.getContext = getContext
    }
  })
})

describe("useTextMeasurement", () => {
  it("returns a new measurement after a font load, so memoized layouts rerun", async () => {
    const { useTextMeasurement } = await importWithFonts()
    const { result } = renderHook(() => useTextMeasurement())
    const before = result.current

    act(() => fonts.finish("loaded"))

    expect(result.current).not.toBe(before)
    expect(result.current.fontLoadVersion).toBe(before.fontLoadVersion + 1)
  })
})

describe("useLabelWidth", () => {
  it("reports the widest label, requests its faces, and counts it once they load", async () => {
    fonts.declare("normal")
    fonts.declare("italic")
    const { useLabelWidth } = await importWithFonts()
    const labels = [
      { text: "Student", font: REGULAR },
      { text: "+ enroll(course: Course)", font: ITALIC },
    ]
    const { result } = renderHook(() => useLabelWidth(labels))

    // The setup's canvas mock measures 8px per character.
    expect(result.current.maxWidth).toBe("+ enroll(course: Course)".length * 8)
    expect(result.current.measuredWithDiagramFont).toBe(false)
    expect(fonts.load).toHaveBeenCalledWith('italic 400 16px "Apollon Inter"')

    act(() => fonts.finish("loaded"))
    expect(result.current.measuredWithDiagramFont).toBe(true)
  })

  it("never counts a measurement whose face failed", async () => {
    fonts.declare("normal")
    const { useLabelWidth } = await importWithFonts()
    const labels = [{ text: "Student", font: REGULAR }]
    const { result } = renderHook(() => useLabelWidth(labels))

    act(() => fonts.finish("error"))
    expect(result.current.measuredWithDiagramFont).toBe(false)
    expect(fonts.load).toHaveBeenCalledTimes(1)
  })
})
