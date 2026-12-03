import { test, expect, type Page } from "@playwright/test"
import * as fs from "node:fs"
import * as path from "node:path"
import { fileURLToPath } from "node:url"
import {
  injectFixtureIntoLocalStorage,
  openFixtureInLocalEditor,
  waitForCanvasReady,
} from "../helpers/canvas"

/**
 * A host that loads the font-free `editor.css` declares none of the editor's
 * faces, and the editor registers the ones a diagram needs itself. The web app
 * loads the editor's global `@font-face` rules (its interface uses the same
 * faces), so these tests strip them to put the editor in that host's position.
 * They check that only the faces a diagram draws with are fetched, that
 * shaping matches the server's single font file, that the diagram measures
 * exactly as with the declared faces, and that a host's own Inter plays no
 * part in it.
 */

const fixturesDir = path.join(
  path.dirname(fileURLToPath(import.meta.url)),
  "..",
  "fixtures"
)
const loadFixture = (file: string) =>
  JSON.parse(fs.readFileSync(path.join(fixturesDir, file), "utf-8")) as Record<
    string,
    unknown
  >
const classDiagram = loadFixture("class-diagram.json")
/** No abstract elements, and its palette shows no italic entry either. */
const flowchart = loadFixture("flowchart.json")
/** A class that grows to fit its text, so its width depends on the font. */
const growingClass = loadFixture("font-arrival.json")

/** Drop the editor's `@font-face` rules from the stylesheets the app loads. */
async function withoutDeclaredInter(page: Page) {
  await page.route(/\.css(\?.*)?$/, async (route) => {
    const response = await route.fetch()
    const body = (await response.text()).replace(
      /@font-face\s*\{[^}]*Inter[^}]*\}/g,
      ""
    )
    await route.fulfill({ response, body })
  })
}

/** The Inter files the page fetched, by name without the build's hash. */
function recordFontRequests(page: Page): string[] {
  const requested: string[] = []
  page.on("request", (request) => {
    const name = /\/(inter-\d+-(?:normal|italic))(?:-[\w-]{8})?\.woff2/.exec(
      request.url()
    )?.[1]
    if (name) requested.push(name)
  })
  return requested
}

async function nodeWidths(page: Page) {
  return page
    .locator(".react-flow__node")
    .evaluateAll((nodes) =>
      nodes.map((node) => Math.round(node.getBoundingClientRect().width))
    )
}

test.describe("Diagram font on demand", () => {
  test("fetches only the faces the diagram draws with", async ({ page }) => {
    await withoutDeclaredInter(page)
    const requested = recordFontRequests(page)

    await openFixtureInLocalEditor(page, flowchart)
    await waitForCanvasReady(page)

    // Regular and bold; nothing in a flowchart is italic. The editor registers
    // faces after its first render, so poll.
    await expect
      .poll(() => [...new Set(requested)].sort())
      .toEqual(["inter-400-normal", "inter-700-normal"])
    await expect
      .poll(() =>
        page.evaluate(() =>
          [...document.fonts]
            .filter((face) => face.family.replace(/"/g, "") === "Apollon Inter")
            .map((face) => `${face.style} ${face.weight} ${face.status}`)
            .sort()
        )
      )
      .toEqual(["normal 400 loaded", "normal 700 loaded"])
  })

  test("kerns punctuation against Greek and Cyrillic letters", async ({
    page,
  }) => {
    await withoutDeclaredInter(page)
    await openFixtureInLocalEditor(page, classDiagram)
    await waitForCanvasReady(page)

    // Punctuation belongs to no script, so a browser shapes it in one run with
    // the letters around it, and Inter kerns these pairs. That kerning survives
    // only if both characters come from the same font file: a browser shapes
    // each file separately. Measured at 160px so a kern is whole pixels even
    // where the canvas rounds advances.
    const pairs = ["Т.", "Τ.", "«Т", "To"]
    await expect
      .poll(() =>
        page.evaluate((texts) => {
          const context = document.createElement("canvas").getContext("2d")!
          // The regular face the editor registered for the diagram.
          context.font = '400 160px "Apollon Inter"'
          const width = (text: string) => context.measureText(text).width
          return texts.filter((text) => {
            const [first, second] = [...text]
            return width(text) >= width(first) + width(second)
          })
        }, pairs)
      )
      .toEqual([])
  })

  test("measures the diagram exactly as with the stylesheet's rules", async ({
    browser,
  }) => {
    const declared = await browser.newPage()
    await openFixtureInLocalEditor(declared, classDiagram)
    await waitForCanvasReady(declared)
    const expected = await nodeWidths(declared)
    await declared.close()

    const onDemand = await browser.newPage()
    await withoutDeclaredInter(onDemand)
    await openFixtureInLocalEditor(onDemand, classDiagram)
    await waitForCanvasReady(onDemand)
    await expect.poll(() => nodeWidths(onDemand)).toEqual(expected)
    await onDemand.close()
  })

  test("a host's own Inter doesn't change how diagrams measure", async ({
    browser,
  }) => {
    test.slow()
    const declared = await browser.newPage()
    await openFixtureInLocalEditor(declared, growingClass)
    await waitForCanvasReady(declared)
    const expected = await nodeWidths(declared)
    await declared.close()

    // A host page that sets its interface in some other build of Inter, and
    // only its regular face: here Liberation Sans standing in for it, so the
    // difference shows. The editor's diagrams must still measure in the
    // bundled faces.
    const host = await browser.newPage()
    await withoutDeclaredInter(host)
    await host.route("**/host-inter.ttf", (route) =>
      route.fulfill({
        body: fs.readFileSync(
          path.join(fixturesDir, "..", "fonts", "LiberationSans-Regular.ttf")
        ),
        contentType: "font/ttf",
      })
    )
    await host.addInitScript(() => {
      document.addEventListener("DOMContentLoaded", () => {
        const style = document.createElement("style")
        style.textContent =
          '@font-face { font-family: "Inter"; font-weight: 400; src: url("/host-inter.ttf"); }'
        document.head.append(style)
        void document.fonts.load('400 16px "Inter"')
      })
    })
    await openFixtureInLocalEditor(host, growingClass)
    await waitForCanvasReady(host)
    await expect.poll(() => nodeWidths(host)).toEqual(expected)
    await host.close()
  })

  test("a host's own Inter that fails to load doesn't stop sizes being saved", async ({
    page,
  }) => {
    // The host declares Inter, but its file never arrives. Diagrams measure
    // with the bundled faces regardless, so the class's fitted width is saved.
    await withoutDeclaredInter(page)
    const hostRequests: string[] = []
    await page.route("**/host-inter-*.woff2", (route) => {
      hostRequests.push(route.request().url())
      return route.abort("failed")
    })
    await page.addInitScript(() => {
      document.addEventListener("DOMContentLoaded", () => {
        const style = document.createElement("style")
        style.textContent = [400, 700]
          .map(
            (weight) =>
              `@font-face { font-family: "Inter"; font-weight: ${weight}; src: url("/host-inter-${weight}.woff2") format("woff2"); }`
          )
          .join("\n")
        document.head.append(style)
        // The host's interface uses its Inter, so the browser tries it.
        void document.fonts.load('400 16px "Inter"').catch(() => undefined)
      })
    })
    await openFixtureInLocalEditor(page, growingClass)
    await waitForCanvasReady(page)
    await expect.poll(() => hostRequests.length).toBeGreaterThan(0)

    const savedClassWidth = () =>
      page.evaluate((modelId) => {
        const raw = localStorage.getItem("persistenceModelStore")
        const nodes = (
          raw
            ? JSON.parse(raw).state.models?.[modelId]?.model?.nodes
            : undefined
        ) as { id: string; width?: number }[] | undefined
        return nodes?.find((node) => node.id === "font-arrival-class")?.width
      }, growingClass.id as string)
    await expect.poll(savedClassWidth).toBe(550)
  })
})

test.describe("Export font readiness", () => {
  async function chooseExport(page: Page, name: string) {
    await page.getByRole("button", { name: "File" }).click()
    await page.getByRole("menuitem", { name }).click()
  }

  test("a failed required face reports why each download cannot proceed", async ({
    page,
  }) => {
    await page.route(/\/inter-700-italic[^/]*\.woff2$/, (route) =>
      route.abort("failed")
    )
    await openFixtureInLocalEditor(page, growingClass)
    const downloads: string[] = []
    page.on("download", (download) =>
      downloads.push(download.suggestedFilename())
    )

    const failure = page.getByText("The diagram font could not be loaded.", {
      exact: false,
    })
    for (const [index, format] of [
      "As SVG",
      "As PNG (White Background)",
      "As PDF",
      "As PPTX (Presentation)",
    ].entries()) {
      await chooseExport(page, format)
      if (format.includes("PPTX")) {
        await page.getByRole("button", { name: "Export", exact: true }).click()
      }
      await expect(failure.nth(index)).toBeVisible()
    }
    expect(downloads).toEqual([])
  })

  for (const extension of ["woff2", "js"]) {
    test(`retries a failed required ${extension} without reloading the editor`, async ({
      page,
    }) => {
      const fontUrl = new RegExp(`/inter-700-italic[^/]*\\.${extension}$`)
      await page.route(fontUrl, (route) => route.abort("failed"))
      await openFixtureInLocalEditor(page, growingClass)
      await chooseExport(page, "As SVG")
      await expect(
        page.getByText("The diagram font could not be loaded.", {
          exact: false,
        })
      ).toBeVisible()

      await page.unroute(fontUrl)
      const download = page.waitForEvent("download")
      await chooseExport(page, "As SVG")
      expect(await (await download).failure()).toBeNull()
    })
  }

  for (const extension of ["woff2", "js"]) {
    test(`a stalled required ${extension} request fails compat export within the bound`, async ({
      page,
    }) => {
      let release!: () => void
      const stalled = new Promise<void>((resolve) => (release = resolve))
      const faceRequest = new RegExp(`/inter-700-italic[^/]*\\.${extension}$`)
      await page.route(faceRequest, async (route) => {
        await stalled
        await route.abort()
      })
      const downloads: string[] = []
      page.on("download", (download) =>
        downloads.push(download.suggestedFilename())
      )
      try {
        const requested = page.waitForRequest(faceRequest)
        await openFixtureInLocalEditor(page, growingClass)
        await chooseExport(page, "As SVG")
        await requested
        await expect(
          page.getByText("The diagram font took too long to load.", {
            exact: false,
          })
        ).toBeVisible({ timeout: 6500 })
        expect(downloads).toEqual([])
      } finally {
        release()
      }
    })
  }

  test("a stalled face is harmless when the diagram only uses glyph fallback", async ({
    page,
  }) => {
    const fixture = structuredClone(growingClass) as typeof growingClass & {
      nodes: {
        data: {
          name: string
          isAbstract: boolean
          attributes: unknown[]
          methods: unknown[]
        }
      }[]
    }
    const label = "學".repeat(30)
    fixture.nodes = [fixture.nodes[0]]
    fixture.nodes[0].data = {
      name: label,
      isAbstract: false,
      attributes: [],
      methods: [],
    }
    const fontUrl = /\/inter-\d+-[^/]*\.woff2$/
    let release!: () => void
    const stalled = new Promise<void>((resolve) => (release = resolve))
    await page.route(fontUrl, async (route) => {
      await stalled
      await route.abort()
    })

    try {
      const requested = page.waitForRequest(fontUrl)
      await injectFixtureIntoLocalStorage(page, fixture)
      await page.goto(`/local/${fixture.id as string}`, {
        waitUntil: "domcontentloaded",
      })
      await requested
      await page.locator(".react-flow__node").first().waitFor()
      const downloadPromise = page.waitForEvent("download", { timeout: 4000 })
      await chooseExport(page, "As SVG")
      const download = await downloadPromise
      const svg = fs.readFileSync((await download.path())!, "utf8")
      expect(svg).toContain(label)
      expect(svg).not.toContain("data-apollon-fonts")
      await expect
        .poll(() =>
          page.evaluate((modelId) => {
            const raw = localStorage.getItem("persistenceModelStore")
            return raw
              ? JSON.parse(raw).state.models?.[modelId]?.model?.nodes[0]?.width
              : undefined
          }, fixture.id as string)
        )
        .toBeGreaterThan(160)
    } finally {
      release()
    }
  })

  for (const family of ["Inter", "inter"]) {
    test(`glyph fallback can be saved and exported while host ${family} is loading`, async ({
      page,
    }) => {
      const fixture = structuredClone(growingClass) as typeof growingClass & {
        nodes: { data: { name: string } }[]
      }
      fixture.nodes[0].data.name += " 學"
      const hostUrl = "**/host-inter-pending.woff2"
      let release!: () => void
      const stalled = new Promise<void>((resolve) => (release = resolve))
      await page.route(hostUrl, async (route) => {
        await stalled
        await route.abort()
      })
      await page.addInitScript((family) => {
        const face = new FontFace(family, 'url("/host-inter-pending.woff2")', {
          unicodeRange: "U+5B78",
        })
        document.fonts.add(face)
        void face.load().catch(() => undefined)
      }, family)

      try {
        const hostRequest = page.waitForRequest(hostUrl)
        await injectFixtureIntoLocalStorage(page, fixture)
        await page.goto(`/local/${fixture.id as string}`, {
          waitUntil: "domcontentloaded",
        })
        await hostRequest
        await page.locator(".react-flow__node").first().waitFor()
        const downloadPromise = page.waitForEvent("download", { timeout: 4000 })
        await chooseExport(page, "As SVG")
        const download = await downloadPromise
        expect(fs.readFileSync((await download.path())!, "utf8")).toContain(
          "學"
        )
        await expect
          .poll(() =>
            page.evaluate((modelId) => {
              const raw = localStorage.getItem("persistenceModelStore")
              return raw
                ? JSON.parse(raw).state.models?.[modelId]?.model?.nodes[0]
                    ?.width
                : undefined
            }, fixture.id as string)
          )
          .toBeGreaterThan(160)
        expect(await page.evaluate(() => document.fonts.status)).toBe("loading")
      } finally {
        release()
      }
    })
  }
})
