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
 * Diagram text is measured on a canvas, and nodes grow to fit it. Until the
 * bundled Inter has loaded, the browser measures with a fallback face whose
 * widths differ by several per cent. When the font arrives must not change the
 * diagram: the saved model and the laid-out text have to come out exactly as if
 * the font had been there before the first render.
 */

const fixtureText = fs.readFileSync(
  path.join(
    path.dirname(fileURLToPath(import.meta.url)),
    "..",
    "fixtures",
    "font-arrival.json"
  ),
  "utf-8"
)
const fixture = JSON.parse(fixtureText) as { id: string } & Record<
  string,
  unknown
>

const CLASS_ID = "font-arrival-class"
const USE_CASE_ID = "font-arrival-use-case"
const STORED_CLASS_WIDTH = 160

type SavedNode = { id: string; width?: number; height?: number }

async function readSavedNodes(page: Page): Promise<SavedNode[]> {
  return page.evaluate((modelId) => {
    const raw = localStorage.getItem("persistenceModelStore")
    if (!raw) return []
    const state = JSON.parse(raw).state as {
      models?: Record<string, { model?: { nodes?: SavedNode[] } }>
    }
    return (state.models?.[modelId]?.model?.nodes ?? []).map(
      ({ id, width, height }) => ({ id, width, height })
    )
  }, fixture.id)
}

/** The text a node draws, line by line, as the user sees it. */
async function readNodeText(page: Page, id: string): Promise<string[]> {
  return page
    .locator(`.react-flow__node[data-id="${id}"] text`)
    .evaluateAll((texts) =>
      texts
        .flatMap((text) => {
          const lines = text.querySelectorAll("tspan")
          return lines.length > 0 ? [...lines] : [text]
        })
        .map((line) => (line.textContent ?? "").trim())
        .filter(Boolean)
    )
}

async function readDiagram(page: Page) {
  return {
    saved: await readSavedNodes(page),
    classText: await readNodeText(page, CLASS_ID),
    useCaseText: await readNodeText(page, USE_CASE_ID),
  }
}

/** Load every face of the diagram font into the current document. */
async function loadDiagramFont(page: Page) {
  await page.evaluate(async () => {
    await Promise.all(
      ["", "bold ", "italic ", "italic bold "].map((style) =>
        document.fonts.load(`${style}16px Inter`)
      )
    )
  })
}

/**
 * Open the fixture in a document whose diagram font has already loaded, so its
 * first render measures with Inter. Importing a diagram into an open editor
 * stays in the same document, and loaded fonts stay with the document.
 */
async function openWithFontLoaded(page: Page) {
  await openFixtureInLocalEditor(page, {
    id: "e2e-font-arrival-host",
    version: "4.0.0",
    title: "Host",
    type: "ClassDiagram",
    nodes: [],
    edges: [],
    assessments: {},
  })
  await waitForCanvasReady(page, false)
  await loadDiagramFont(page)

  await page.evaluate((contents) => {
    const transfer = new DataTransfer()
    transfer.items.add(
      new File([contents], "font-arrival.json", { type: "application/json" })
    )
    const init = { bubbles: true, cancelable: true, dataTransfer: transfer }
    const target = document.querySelector(".react-flow")!
    target.dispatchEvent(new DragEvent("dragenter", init))
    target.dispatchEvent(new DragEvent("dragover", init))
    target.dispatchEvent(new DragEvent("drop", init))
  }, fixtureText)
  await expect(page).toHaveURL(new RegExp(`/local/${fixture.id}$`))
  await waitForCanvasReady(page)
}

/**
 * Hold every font request until the returned function is called, so the editor
 * mounts and lays the diagram out while only fallback faces are available.
 */
async function holdFonts(page: Page) {
  let release!: () => void
  const released = new Promise<void>((resolve) => (release = resolve))
  await page.route(/\.woff2(\?.*)?$/, async (route) => {
    await released
    await route.continue()
  })
  return release
}

async function waitFrames(page: Page, count: number) {
  await page.evaluate(
    (frames) =>
      new Promise<void>((resolve) => {
        const tick = () =>
          --frames <= 0 ? resolve() : requestAnimationFrame(tick)
        requestAnimationFrame(tick)
      }),
    count
  )
}

test.describe("Diagram text and late-arriving fonts", () => {
  test("a font that arrives after the first render leaves the same diagram", async ({
    browser,
  }) => {
    // Two cold editor loads in one test.
    test.slow()

    const early = await browser.newPage()
    await openWithFontLoaded(early)
    const expected = await readDiagram(early)
    await early.close()

    // The class must have grown to fit its text, or this test would not
    // exercise the measured width at all.
    const expectedClass = expected.saved.find((node) => node.id === CLASS_ID)
    expect(expectedClass?.width).toBeGreaterThan(STORED_CLASS_WIDTH)

    const late = await browser.newPage()
    const releaseFonts = await holdFonts(late)
    await injectFixtureIntoLocalStorage(late, fixture)
    // A held font request also holds the load event, so don't wait for it.
    await late.goto(`/local/${fixture.id}`, { waitUntil: "domcontentloaded" })
    await late
      .locator(`.react-flow__node[data-id="${CLASS_ID}"]`)
      .waitFor({ state: "visible", timeout: 15_000 })
    // Give the editor time to act on what it measured with the fallback face.
    await waitFrames(late, 10)

    // Nothing measured with a fallback face may reach the saved model.
    const beforeFont = await readSavedNodes(late)
    expect(beforeFont.find((node) => node.id === CLASS_ID)?.width).toBe(
      STORED_CLASS_WIDTH
    )

    releaseFonts()
    await waitForCanvasReady(late)
    await expect.poll(() => readDiagram(late)).toEqual(expected)
    await late.close()
  })
})
