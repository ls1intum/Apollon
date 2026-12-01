import { test, expect, type Page } from "@playwright/test"
import * as fs from "node:fs"
import * as path from "node:path"
import { fileURLToPath } from "node:url"
import { openFixtureInLocalEditor, waitForCanvasReady } from "../helpers/canvas"

/**
 * A host that loads the font-free `editor.css` declares no Inter, and the
 * editor registers the faces a diagram needs itself. The web app sets its own
 * interface in Inter, so these tests strip its Inter `@font-face` rules to put
 * the editor in that host's position, then check two things: only the faces
 * the diagram's text uses are fetched, and the diagram measures exactly as it
 * does with the declared faces.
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

/** Drop every Inter `@font-face` rule from the stylesheets the app loads. */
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
            .filter((face) => face.family.replace(/"/g, "") === "Inter")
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
          context.font = "400 160px Inter"
          const width = (text: string) => context.measureText(text).width
          return texts.filter((text) => {
            const [first, second] = [...text]
            return width(text) >= width(first) + width(second)
          })
        }, pairs)
      )
      .toEqual([])
  })

  test("measures the diagram exactly as with the page's own Inter rules", async ({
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
})
