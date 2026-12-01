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
const classDiagram = JSON.parse(
  fs.readFileSync(path.join(fixturesDir, "class-diagram.json"), "utf-8")
) as { nodes: { type: string; data: Record<string, unknown> }[] } & Record<
  string,
  unknown
>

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
    const name = /\/(inter-[a-z-]+-\d+-\w+?)(?:-[\w-]{8})?\.woff2/.exec(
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
  test("fetches only the Latin faces for a Latin diagram", async ({ page }) => {
    await withoutDeclaredInter(page)
    const requested = recordFontRequests(page)

    await openFixtureInLocalEditor(page, classDiagram)
    await waitForCanvasReady(page)

    // Regular and bold always; italic too, because the fixture has an abstract
    // class (and the palette shows one). Never the Greek/Cyrillic files.
    // The editor registers faces after its first render, so poll.
    await expect
      .poll(() => [...new Set(requested)].sort())
      .toEqual([
        "inter-latin-400-italic",
        "inter-latin-400-normal",
        "inter-latin-700-italic",
        "inter-latin-700-normal",
      ])
    await expect
      .poll(() =>
        page.evaluate(() =>
          [...document.fonts]
            .filter((face) => face.family.replace(/"/g, "") === "Inter")
            .every((face) => face.status === "loaded")
        )
      )
      .toBe(true)
  })

  test("fetches the Greek/Cyrillic faces once a label needs them", async ({
    page,
  }) => {
    await withoutDeclaredInter(page)
    const requested = recordFontRequests(page)

    const model = structuredClone(classDiagram)
    model.nodes.find((node) => node.type === "class")!.data.name = "Σ-Algebra"

    await openFixtureInLocalEditor(page, model)
    await waitForCanvasReady(page)

    await expect
      .poll(() => requested)
      .toEqual(
        expect.arrayContaining([
          "inter-greek-cyrillic-400-normal",
          "inter-greek-cyrillic-700-normal",
        ])
      )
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
