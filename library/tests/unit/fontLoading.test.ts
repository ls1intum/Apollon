import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { act, renderHook } from "@testing-library/react"

// Diagram text is measured on a canvas, which measures with a fallback face
// until the web font has loaded. These tests stand in for the browser's
// `document.fonts` (jsdom has none) and check that a measurement is only
// treated as final once its font has loaded, and is taken again when it does.

const REGULAR = "400 16px Inter, system-ui, sans-serif"

class FakeFontFaceSet extends EventTarget {
  loaded = false
  failLoads = false
  check = vi.fn((font: string, text?: string) => {
    void font
    void text
    return this.loaded
  })
  load = vi.fn((font: string, text?: string) => {
    void font
    void text
    return this.failLoads
      ? Promise.reject(new DOMException("font failed", "NetworkError"))
      : Promise.resolve([])
  })

  finishLoading() {
    this.loaded = true
    this.dispatchEvent(new Event("loadingdone"))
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
  return {
    ...(await import("@/utils/fontLoading")),
    ...(await import("@/utils/svgTextLayout")),
    ...(await import("@/hooks/useTextMeasurement")),
  }
}

const flushPromises = () => new Promise((resolve) => setTimeout(resolve, 0))

beforeEach(() => {
  fonts = new FakeFontFaceSet()
})

afterEach(() => {
  delete (document as { fonts?: unknown }).fonts
})

describe("isFontSettled", () => {
  it("treats every font as settled without a font loading API", async () => {
    vi.resetModules()
    const { isFontSettled } = await import("@/utils/fontLoading")
    expect(isFontSettled(REGULAR, "Student")).toBe(true)
  })

  it("is not settled before the font has loaded, and requests it once", async () => {
    const { isFontSettled } = await importWithFonts()

    expect(isFontSettled(REGULAR, "Student")).toBe(false)
    expect(isFontSettled(REGULAR, "Student")).toBe(false)
    expect(fonts.load).toHaveBeenCalledTimes(1)
    expect(fonts.load).toHaveBeenCalledWith(REGULAR, "Student")

    fonts.finishLoading()
    expect(isFontSettled(REGULAR, "Student")).toBe(true)
  })

  it("is settled once the font failed to load, since no better font is coming", async () => {
    fonts.failLoads = true
    const { isFontSettled, subscribeToFontLoads } = await importWithFonts()
    const listener = vi.fn()
    subscribeToFontLoads(listener)

    expect(isFontSettled(REGULAR, "Student")).toBe(false)
    await flushPromises()

    expect(listener).toHaveBeenCalledTimes(1)
    expect(isFontSettled(REGULAR, "Student")).toBe(true)
  })

  it("is settled for a font shorthand the browser cannot parse", async () => {
    fonts.check.mockImplementation(() => {
      throw new DOMException("bad font", "SyntaxError")
    })
    const { isFontSettled } = await importWithFonts()
    expect(isFontSettled("not a font", "Student")).toBe(true)
  })
})

describe("font loads", () => {
  it("notify subscribers and advance the version", async () => {
    const { getFontLoadVersion, subscribeToFontLoads } = await importWithFonts()
    const listener = vi.fn()
    const unsubscribe = subscribeToFontLoads(listener)
    const before = getFontLoadVersion()

    fonts.finishLoading()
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
      fonts.finishLoading()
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

    act(() => fonts.finishLoading())

    expect(result.current).not.toBe(before)
    expect(result.current.fontLoadVersion).toBe(before.fontLoadVersion + 1)
  })
})

describe("useLabelWidth", () => {
  it("reports the widest label, and settles once its font has loaded", async () => {
    const { useLabelWidth } = await importWithFonts()
    const labels = [
      { text: "Student", font: REGULAR },
      { text: "+ enroll(course: Course)", font: `italic ${REGULAR}` },
    ]
    const { result } = renderHook(() => useLabelWidth(labels))

    // The setup's canvas mock measures 8px per character.
    expect(result.current.maxWidth).toBe("+ enroll(course: Course)".length * 8)
    expect(result.current.fontSettled).toBe(false)

    act(() => fonts.finishLoading())

    expect(result.current.fontSettled).toBe(true)
  })
})
