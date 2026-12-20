import { describe, it, expect, vi, afterEach } from "vitest"
import { readFileSync } from "node:fs"
import { createRequire } from "node:module"
import { join } from "node:path"

// Replace the React Flow mount with the minimum SVG surface the exporter reads.
const appStub = vi.hoisted(() => ({ markup: "" }))
vi.mock("@/App", async () => {
  const { createElement, useEffect } = await import("react")
  return {
    AppWithProvider: ({
      onReactFlowInit,
    }: {
      onReactFlowInit: (instance: object) => void
    }) => {
      useEffect(() => {
        if (appStub.markup) {
          onReactFlowInit({ screenToFlowPosition: (point: object) => point })
        }
      }, [onReactFlowInit])
      return createElement("div", {
        className: "react-flow__viewport",
        dangerouslySetInnerHTML: { __html: appStub.markup },
      })
    },
  }
})

// The real inline CSS is empty in Vitest. Keep the actual font discovery.
const LAYOUT_SENTINEL = "/* export-layout-sentinel */ .react-flow__node {}"
vi.mock("@/utils/exportStyles", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/utils/exportStyles")>()),
  EXPORT_LAYOUT_CSS: LAYOUT_SENTINEL,
}))

import { ApollonEditor } from "@/apollon-editor"
import { importDiagram } from "@/utils/versionConverter"

const require = createRequire(import.meta.url)
const STYLE = "style[data-apollon-export-styles]"

const model = importDiagram(
  JSON.parse(
    readFileSync(
      join(
        import.meta.dirname,
        "../../../standalone/webapp/tests/fixtures/class-diagram.json"
      ),
      "utf8"
    )
  )
)

describe("self-contained headless export", () => {
  afterEach(() => {
    document.head.querySelectorAll(STYLE).forEach((el) => el.remove())
    delete (document as { fonts?: unknown }).fonts
    appStub.markup = ""
    vi.unstubAllGlobals()
  })

  it.each([{ include: ["plain"] }, { exclude: ["abstract"] }])(
    "exports the selected content when the omitted face fails (%o)",
    async (filter) => {
      appStub.markup = `
        <div class="react-flow__node" data-id="plain">
          <svg width="100" height="50"><text style="font-weight: 400">Plain Student</text></svg>
        </div>
        <div class="react-flow__node" data-id="abstract">
          <svg width="100" height="50"><text style="font-style: italic">Abstract Student</text></svg>
        </div>`
      const regular = {
        family: "Apollon Inter",
        style: "normal",
        weight: "400",
        status: "loaded",
      }
      const italic = { ...regular, style: "italic", status: "error" }
      const fonts = Object.assign([regular, italic], {
        load: async () => {
          throw new Error("Italic face unavailable")
        },
      })
      Object.defineProperty(document, "fonts", {
        configurable: true,
        value: fonts,
      })
      vi.stubGlobal("FontFace", class {})
      vi.stubGlobal(
        "fetch",
        async (url: string) =>
          new Response(readFileSync(join(import.meta.dirname, "../..", url)))
      )

      const { svg } = await ApollonEditor.exportModelAsSvg(
        { ...model, edges: [] },
        { ...filter, svgMode: "compat" }
      )

      expect(svg).toContain("Plain Student")
      expect(svg).not.toContain("Abstract Student")
      expect(svg.match(/@font-face/g)).toHaveLength(1)
      expect(svg).not.toContain("font-style: italic")
    }
  )

  it("exports premeasured diagrams without browser frames or layout CSS in headless mode", async () => {
    appStub.markup = `<div class="react-flow__node" data-id="plain">
      <svg width="100" height="50"><text>Student</text></svg>
    </div>`
    const diagram = { ...model, edges: [] }
    const reference = await ApollonEditor.exportModelAsSvg(diagram)
    const injected: Node[] = []
    const observer = new MutationObserver((records) => {
      for (const record of records) injected.push(...record.addedNodes)
    })
    observer.observe(document.head, { childList: true })
    vi.stubGlobal("requestAnimationFrame", () => {
      throw new Error("No display in the headless renderer")
    })
    try {
      const actual = await ApollonEditor.exportModelAsSvg(diagram, {
        headless: true,
      })
      expect(actual).toEqual(reference)
      expect(actual.svg).toContain("Student")
      expect(
        injected.some((node) => node instanceof Element && node.matches(STYLE))
      ).toBe(false)
    } finally {
      observer.disconnect()
    }
  })

  it("injects the export CSS into <head> during export and removes it on exit", async () => {
    expect(document.head.querySelector(STYLE)).toBeNull()

    // Capture the injected <style>'s content the moment it lands in <head>.
    let injected: string | null = null
    let exportContainer: HTMLDivElement | undefined
    const realAppend = document.head.appendChild.bind(document.head)
    const spy = vi.spyOn(document.head, "appendChild").mockImplementation(((
      node: Node
    ) => {
      if (node instanceof HTMLStyleElement && node.matches(STYLE)) {
        injected = node.textContent
      }
      return realAppend(node as never)
    }) as typeof document.head.appendChild)
    const realBodyAppend = document.body.appendChild.bind(document.body)
    const bodySpy = vi.spyOn(document.body, "appendChild").mockImplementation(((
      node: Node
    ) => {
      if (node instanceof HTMLDivElement && node.style.width === "4000px") {
        exportContainer = node
      }
      return realBodyAppend(node as never)
    }) as typeof document.body.appendChild)

    // Takes the ~3 s React-Flow-init timeout then rejects (stubbed App never
    // inits) — the throw path whose cleanup the fix guards.
    await ApollonEditor.exportModelAsSvg(model, { svgMode: "compat" }).catch(
      () => {}
    )
    spy.mockRestore()
    bodySpy.mockRestore()

    // The layout CSS (sentinel, mocked above) is injected, and nothing else:
    // the Inter faces are registered through the Font Loading API instead of a
    // global stylesheet. Reverting the injection makes `injected` null.
    expect(injected).toBe(LAYOUT_SENTINEL)
    // The large async measurement mount must never alter the embedding page's
    // document dimensions or intercept interaction while export is running.
    expect(exportContainer?.style.position).toBe("fixed")
    expect(exportContainer?.style.contain).toBe("strict")
    expect(exportContainer?.style.pointerEvents).toBe("none")
    expect(exportContainer?.getAttribute("aria-hidden")).toBe("true")
    // Dropping the `finally` cleanup leaves a <style> behind — caught here.
    expect(document.head.querySelector(STYLE)).toBeNull()
    expect(exportContainer?.isConnected).toBe(false)
  }, 10_000)
})

// Cheap, env-robust source guards for the two ways this fix silently rots.
describe("self-contained headless export — source invariants", () => {
  it("React Flow base.css still carries the load-bearing node-positioning rule", () => {
    // Without `.react-flow__node { position: absolute }` the inline handle `%`
    // offsets resolve against a zero-size box and edges route through nodes.
    // A React Flow upgrade that drops/renames this must fail here loudly.
    const baseCss = readFileSync(
      require.resolve("@xyflow/react/dist/base.css"),
      "utf8"
    )
    expect(baseCss).toMatch(/\.react-flow__node\s*\{[^}]*position:\s*absolute/s)
  })

  it("app.css stays font/asset-free so it can't bloat the export chunk", () => {
    // app.css is inlined verbatim into the lazy export chunk; an `@font-face`
    // or `url(...)` here would drag font/asset bytes into it (fonts ship
    // separately via fonts.css / fonts/diagramFont.ts).
    const appCss = readFileSync(
      join(import.meta.dirname, "../../lib/styles/app.css"),
      "utf8"
    )
    // Strip comments first — the guard comment itself mentions `url(...)`.
    const rules = appCss.replace(/\/\*[\s\S]*?\*\//g, "")
    expect(rules).not.toMatch(/@font-face/i)
    expect(rules).not.toMatch(/\burl\(/i)
    expect(rules).not.toMatch(/@import/i)
  })

  it("app.css stays embed-safe: no Tailwind Preflight / global element resets leak in", () => {
    // The library's app.css ships into ANY host page (GitHub/GitLab/iframe
    // embeds). Unlike the webapp, the editor must NOT carry Tailwind Preflight
    // or any unscoped global reset: a `@tailwind`/`@layer base` directive or a
    // bare `*`/`html`/`body`/`button`/`a`/`h1…` rule would re-style the HOST
    // page's own elements (zero their margins, strip their button borders, …).
    // Every rule here must be class/data-attribute scoped (`.apollon-*`,
    // `.react-flow*`, `:root` token blocks). This guard fails loudly the moment
    // a global reset — or a `@tailwind`/Preflight import — sneaks into the
    // shipped editor stylesheet.
    const appCss = readFileSync(
      join(import.meta.dirname, "../../lib/styles/app.css"),
      "utf8"
    )

    // No Tailwind entrypoints / Preflight import surface.
    expect(appCss).not.toMatch(/@tailwind\b/i)
    expect(appCss).not.toMatch(/@import\s+["']?tailwindcss/i)
    expect(appCss).not.toMatch(/tailwindcss\/preflight/i)
    // No cascade `@layer` either — Preflight lands in `@layer base`.
    expect(appCss).not.toMatch(/@layer\b/i)

    // Drop comments + at-rule preludes, then scan only the SELECTOR that opens
    // each rule block. A leaked global reset shows up as a selector that starts
    // with `*` or a bare HTML element name (not a class / attribute / `:root`).
    const withoutComments = appCss.replace(/\/\*[\s\S]*?\*\//g, "")
    const selectors = [...withoutComments.matchAll(/(^|})([^{}@]+)\{/g)]
      .map((m) => m[2].trim())
      .filter(Boolean)

    const GLOBAL_RESET =
      /(^|,)\s*(\*|html|body|button|input|textarea|select|a|p|ul|ol|li|table|h[1-6])(\s*[,{:[]|\s+[.#:[]|\s*$)/i

    const leaked = selectors.filter((sel) => GLOBAL_RESET.test(sel))
    expect(
      leaked,
      `unscoped global element reset(s) leaked into library/lib/styles/app.css: ${leaked.join(
        " | "
      )} — every editor rule must be class/data/:root scoped so embeds don't restyle the host page`
    ).toEqual([])
  })
})
