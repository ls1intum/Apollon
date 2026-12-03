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
 * Diagram text is measured on a canvas: nodes grow to fit it, labels wrap by
 * it, and edge labels are placed by it. Until the bundled Inter has loaded, the
 * browser measures with a fallback face whose widths differ by several per
 * cent. When the font arrives must not change the diagram: the saved model and
 * everything drawn have to come out exactly as if the font had been there
 * before the first render.
 */

const fixturesDir = path.join(
  path.dirname(fileURLToPath(import.meta.url)),
  "..",
  "fixtures"
)

type Fixture = { id: string; text: string }

const loadFixture = (file: string): Fixture => {
  const text = fs.readFileSync(path.join(fixturesDir, file), "utf-8")
  return { id: (JSON.parse(text) as { id: string }).id, text }
}

/** A class that grows to fit its text and a use case whose label wraps. */
const NODES = loadFixture("font-arrival.json")
/** Two fixed-size nodes joined by an edge whose label sits by its width. */
const EDGE_LABEL = loadFixture("font-arrival-edge.json")

const CLASS_ID = "font-arrival-class"
const STORED_CLASS_WIDTH = 160

type SavedNode = { id: string; width?: number; height?: number }

async function readSavedNodes(
  page: Page,
  fixture: Fixture
): Promise<SavedNode[]> {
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

/** Every text the diagram draws, line by line, with where it is drawn. */
async function readDrawnText(page: Page) {
  return page
    .locator(".react-flow__node text, .react-flow__edge text")
    .evaluateAll((texts) =>
      texts
        .flatMap((text) => {
          const lines = text.querySelectorAll("tspan")
          return lines.length > 0 ? [...lines] : [text]
        })
        .map((line) =>
          [
            (line.textContent ?? "").trim(),
            line.getAttribute("x"),
            line.getAttribute("y"),
          ].join(" @ ")
        )
        .filter((line) => !line.startsWith(" @"))
    )
}

async function readDiagram(page: Page, fixture: Fixture) {
  return {
    saved: await readSavedNodes(page, fixture),
    drawn: await readDrawnText(page),
  }
}

/** Load every face of the diagram font into the current document. */
async function loadDiagramFont(page: Page) {
  await page.evaluate(async () => {
    await Promise.all(
      ["", "bold ", "italic ", "italic bold "].map((style) =>
        document.fonts.load(`${style}16px "Apollon Inter"`)
      )
    )
  })
}

/**
 * Open the fixture in a document whose diagram font has already loaded, so its
 * first render measures with Inter. Importing a diagram into an open editor
 * stays in the same document, and loaded fonts stay with the document.
 */
async function openWithFontLoaded(page: Page, fixture: Fixture) {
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
      new File([contents], "diagram.json", { type: "application/json" })
    )
    const init = { bubbles: true, cancelable: true, dataTransfer: transfer }
    const target = document.querySelector(".react-flow")!
    target.dispatchEvent(new DragEvent("dragenter", init))
    target.dispatchEvent(new DragEvent("dragover", init))
    target.dispatchEvent(new DragEvent("drop", init))
  }, fixture.text)
  await expect(page).toHaveURL(new RegExp(`/local/${fixture.id}$`))
  await waitForCanvasReady(page)
}

/**
 * Open the fixture while every font request is held, so the editor mounts and
 * lays the diagram out with fallback faces only. Returns the function that lets
 * the fonts through.
 */
async function openWithFontHeld(page: Page, fixture: Fixture) {
  let release!: () => void
  const released = new Promise<void>((resolve) => (release = resolve))
  await page.route(/\.woff2(\?.*)?$/, async (route) => {
    await released
    await route.continue()
  })
  await injectFixtureIntoLocalStorage(page, JSON.parse(fixture.text))
  // A held font request also holds the load event, so don't wait for it.
  await page.goto(`/local/${fixture.id}`, { waitUntil: "domcontentloaded" })
  await page
    .locator(".react-flow__node")
    .first()
    .waitFor({ state: "visible", timeout: 15_000 })
  // Give the editor time to act on what it measured with the fallback face.
  await page.evaluate(
    () =>
      new Promise<void>((resolve) => {
        let frames = 10
        const tick = () =>
          --frames <= 0 ? resolve() : requestAnimationFrame(tick)
        requestAnimationFrame(tick)
      })
  )
  return release
}

test.describe("Diagram text and late-arriving fonts", () => {
  test("node sizes and wrapped labels come out as with the font loaded", async ({
    browser,
  }) => {
    // Two cold editor loads in one test.
    test.slow()

    const early = await browser.newPage()
    await openWithFontLoaded(early, NODES)
    const expected = await readDiagram(early, NODES)
    await early.close()

    // The class must have grown to fit its text, or this test would not
    // exercise the measured width at all.
    const expectedClass = expected.saved.find((node) => node.id === CLASS_ID)
    expect(expectedClass?.width).toBeGreaterThan(STORED_CLASS_WIDTH)

    const late = await browser.newPage()
    const releaseFonts = await openWithFontHeld(late, NODES)

    // Nothing measured with a fallback face may reach the saved model.
    const beforeFont = await readSavedNodes(late, NODES)
    expect(beforeFont.find((node) => node.id === CLASS_ID)?.width).toBe(
      STORED_CLASS_WIDTH
    )

    releaseFonts()
    await waitForCanvasReady(late)
    await expect.poll(() => readDiagram(late, NODES)).toEqual(expected)
    await late.close()
  })

  test("an edge label is placed as with the font loaded", async ({
    browser,
  }) => {
    // Two cold editor loads in one test.
    test.slow()

    // Nothing in this diagram changes size when the font arrives, so the edge
    // label is measured again only because the font loaded.
    const early = await browser.newPage()
    await openWithFontLoaded(early, EDGE_LABEL)
    const expected = await readDiagram(early, EDGE_LABEL)
    await early.close()

    const late = await browser.newPage()
    const releaseFonts = await openWithFontHeld(late, EDGE_LABEL)
    releaseFonts()
    await waitForCanvasReady(late)
    await expect.poll(() => readDiagram(late, EDGE_LABEL)).toEqual(expected)
    await late.close()
  })

  test("a font that fails to load never saves a fallback width", async ({
    page,
  }) => {
    // A failed download leaves only the browser's fallback, whose widths depend
    // on the operating system. The editor must keep drawing the diagram, but
    // nothing measured with that fallback may reach the shared model.
    const fontRequests: string[] = []
    await page.route(/\.woff2(\?.*)?$/, (route) => {
      fontRequests.push(route.request().url())
      return route.abort("failed")
    })
    await injectFixtureIntoLocalStorage(page, JSON.parse(NODES.text))
    await page.goto(`/local/${NODES.id}`)
    await page
      .locator(`.react-flow__node[data-id="${CLASS_ID}"]`)
      .waitFor({ state: "visible", timeout: 15_000 })
    await expect
      .poll(() =>
        page.evaluate(() =>
          [...document.fonts].some(
            (face) =>
              face.family.replace(/"/g, "") === "Apollon Inter" &&
              face.status === "error"
          )
        )
      )
      .toBe(true)
    await page.evaluate(
      () =>
        new Promise<void>((resolve) => {
          let frames = 20
          const tick = () =>
            --frames <= 0 ? resolve() : requestAnimationFrame(tick)
          requestAnimationFrame(tick)
        })
    )

    const saved = await readSavedNodes(page, NODES)
    expect(saved.find((node) => node.id === CLASS_ID)?.width).toBe(
      STORED_CLASS_WIDTH
    )
    // Still drawn in full, in the fallback face.
    const drawn = await readDrawnText(page)
    expect(drawn.join("\n")).toContain(
      "- enrolledStudentsByMatriculationNumber: Map<String, Student>"
    )
    // One request per face at most: a failure must not start a retry loop.
    expect(new Set(fontRequests).size).toBe(fontRequests.length)
  })

  test("a peer whose font failed doesn't push its fallback width to others", async ({
    context,
  }) => {
    test.slow()
    // The playground's collaboration mode syncs peers in one browser over a
    // BroadcastChannel; both seed the fixture as the playground diagram.
    const playgroundModel = {
      ...JSON.parse(NODES.text),
      id: "playgroundModelId",
    }
    const openPeer = async (page: Page) => {
      await injectFixtureIntoLocalStorage(page, playgroundModel)
      await page.goto("/playground")
      await page
        .getByText("Collaboration viewport test", { exact: true })
        .click()
      await page
        .locator(`.react-flow__node[data-id="${CLASS_ID}"]`)
        .waitFor({ state: "visible", timeout: 15_000 })
    }
    const classWidth = (page: Page) =>
      page
        .locator(`.react-flow__node[data-id="${CLASS_ID}"]`)
        .evaluate((node) => Math.round(node.getBoundingClientRect().width))

    const withFont = await context.newPage()
    await openPeer(withFont)
    await waitForCanvasReady(withFont)
    const canonical = await classWidth(withFont)
    expect(canonical).toBeGreaterThan(STORED_CLASS_WIDTH)

    const withoutFont = await context.newPage()
    await withoutFont.route(/\.woff2(\?.*)?$/, (route) => route.abort("failed"))
    await openPeer(withoutFont)
    await withoutFont.evaluate(
      () =>
        new Promise<void>((resolve) => {
          let frames = 30
          const tick = () =>
            --frames <= 0 ? resolve() : requestAnimationFrame(tick)
          requestAnimationFrame(tick)
        })
    )

    // The peer with the font still shows the width measured with it.
    await expect.poll(() => classWidth(withFont)).toBe(canonical)
  })
})
