import { readFileSync } from "node:fs"
import { expect, test, type Locator, type Page } from "@playwright/test"
import type { ApollonEditor, UMLModel } from "@tumaet/apollon"
import {
  openFixtureInLocalEditor,
  selectEdgeOnPath,
  waitForCanvasReady,
} from "../helpers/canvas"

const model = JSON.parse(
  readFileSync(
    new URL("../fixtures/two-class-fresh-edge.json", import.meta.url),
    "utf8"
  )
) as UMLModel
const [source, target] = model.nodes
const [relationship] = model.edges

const openMinimap = async (page: Page) => {
  await openFixtureInLocalEditor(page, model)
  await waitForCanvasReady(page)
  await page.getByRole("button", { name: "Show minimap" }).click()
  return page.getByRole("img", { name: "Mini map" })
}

async function dragBy(page: Page, locator: Locator, dx: number, dy: number) {
  const box = await locator.boundingBox()
  if (!box) throw new Error("Drag target has no bounding box")
  const x = box.x + box.width / 2
  const y = box.y + box.height / 2
  await page.mouse.move(x, y)
  await page.mouse.down()
  await page.mouse.move(x + dx, y + dy, { steps: 8 })
  await page.mouse.up()
}

test("the minimap relationship follows route edits, node moves, and deletion", async ({
  page,
}) => {
  const map = await openMinimap(page)
  const canvasEdge = page.locator(
    `.react-flow__edge[data-id="${relationship.id}"] .react-flow__edge-path`
  )
  const mapEdge = map.locator(".apollon-minimap-edge")
  const mapNodes = map.locator(":scope > svg")
  const readEdgeData = () =>
    page.evaluate(
      () =>
        (window as Window & { apollonEditor: ApollonEditor }).apollonEditor
          .model.edges[0].data
    )
  const expectMatchingRoute = async () => {
    await expect
      .poll(async () => {
        const path = await canvasEdge.getAttribute("d")
        return path === (await mapEdge.getAttribute("d")) ? path : null
      })
      .toMatch(/^M .+ L /)
    return (await mapEdge.getAttribute("d"))!
  }

  await expect(mapNodes).toHaveCount(2)
  await expect(canvasEdge).toBeAttached()
  await expect(mapEdge).toBeAttached()
  await expect(mapEdge).not.toHaveCSS("stroke", "none")
  await expect(mapEdge).toHaveCSS("pointer-events", "none")
  await expect(mapEdge).toHaveCSS("vector-effect", "non-scaling-stroke")
  const initialRoute = await expectMatchingRoute()
  expect(await readEdgeData()).toEqual(relationship.data)

  await selectEdgeOnPath(page, relationship.id)
  await dragBy(page, page.locator(".edge-bend-handle").first(), 0, -70)
  await expect(canvasEdge).not.toHaveAttribute("d", initialRoute!)
  const editedRoute = await expectMatchingRoute()
  await expect.poll(readEdgeData).not.toEqual(relationship.data)

  const sourceX = await mapNodes.first().getAttribute("x")
  await dragBy(
    page,
    page.locator(`.react-flow__node[data-id="${source.id}"]`),
    -50,
    70
  )
  await expect(mapNodes.first()).not.toHaveAttribute("x", sourceX!)
  await expect(mapNodes.nth(1)).toHaveAttribute("x", String(target.position.x))
  await expect(canvasEdge).not.toHaveAttribute("d", editedRoute!)
  await expectMatchingRoute()

  await selectEdgeOnPath(page, relationship.id)
  await page.keyboard.press("Delete")
  await expect(canvasEdge).toHaveCount(0)
  await expect(mapEdge).toHaveCount(0)
  await expect(mapNodes).toHaveCount(2)
})

test("minimap pan, fractional zoom, and collapse still control the editor", async ({
  page,
}) => {
  const map = await openMinimap(page)
  const viewport = () =>
    page.evaluate(
      () =>
        (
          window as Window & { apollonEditor: ApollonEditor }
        ).apollonEditor.getViewport()!
    )
  const initialViewport = await viewport()
  const initialViewBox = await map.getAttribute("viewBox")

  await dragBy(page, map, -22, -15)
  await expect.poll(viewport).not.toEqual(initialViewport)
  const panned = await viewport()
  expect(panned.zoom).toBe(initialViewport.zoom)
  await expect(map).not.toHaveAttribute("viewBox", initialViewBox!)

  await map.hover()
  await page.mouse.wheel(0, -37)
  await expect
    .poll(async () => (await viewport()).zoom)
    .toBeGreaterThan(panned.zoom)
  const zoomed = await viewport()
  expect(Number.isInteger(zoomed.zoom)).toBe(false)
  const mask = map.locator(".react-flow__minimap-mask")
  expect(await mask.getAttribute("d")).toContain(
    `M${-zoomed.x / zoomed.zoom},${-zoomed.y / zoomed.zoom}h`
  )
  await page.getByRole("button", { name: "Hide minimap" }).click()
  await expect(map).toHaveCount(0)
  await expect(page.getByRole("button", { name: "Show minimap" })).toBeVisible()
})

test("the minimap includes relationships outside the canvas viewport", async ({
  page,
}) => {
  const large = JSON.parse(
    readFileSync(
      new URL("../fixtures/perf-routing-30-nodes.json", import.meta.url),
      "utf8"
    )
  ) as UMLModel
  await openFixtureInLocalEditor(page, large)
  await waitForCanvasReady(page)
  const zoomIn = page.getByRole("button", { name: "Zoom in", exact: true })
  for (let count = 0; count < 3; count++) await zoomIn.click()
  await waitForCanvasReady(page)
  await page.getByRole("button", { name: "Show minimap" }).click()
  const map = page.getByRole("img", { name: "Mini map" })
  const paths = map.locator(".apollon-minimap-edge")
  await expect(paths).toHaveCount(large.edges.length)

  const canvasPaths = page.locator(".react-flow__edge-path")
  await expect.poll(() => canvasPaths.count()).toBeLessThan(large.edges.length)
  const routes = await page.evaluate(() =>
    [...document.querySelectorAll(".apollon-minimap-edge")].map((element) => {
      const id = element.getAttribute("data-edge-id")!
      return {
        id,
        path: element.getAttribute("d"),
        canvasPath: document.getElementById(id)?.getAttribute("d"),
      }
    })
  )
  expect(new Set(routes.map(({ id }) => id))).toEqual(
    new Set(large.edges.map(({ id }) => id))
  )
  const unmounted = routes.filter(({ canvasPath }) => !canvasPath)
  expect(unmounted.length).toBeGreaterThan(0)
  // The minimap omits line-jump arcs, which are a canvas-only decoration.
  const plain = routes.filter(
    ({ canvasPath }) => canvasPath && !canvasPath.includes("Q")
  )
  expect(plain.length).toBeGreaterThan(0)
  for (const { path, canvasPath } of plain) expect(path).toBe(canvasPath)
})

test("the minimap fits an authored route beyond the nodes and viewport", async ({
  page,
}) => {
  const bendY = -1600
  const routed: UMLModel = {
    ...model,
    version: "4.2.0",
    edges: [
      {
        ...relationship,
        data: {
          ...relationship.data,
          points: [
            { x: 380, y: 420 },
            { x: 450, y: 420 },
            { x: 450, y: bendY },
            { x: 570, y: bendY },
            { x: 570, y: 445 },
            { x: 640, y: 445 },
          ],
        },
      },
    ],
  }
  await openFixtureInLocalEditor(page, routed)
  await waitForCanvasReady(page)
  const viewportTop = await page.evaluate(() => {
    const viewport = document.querySelector(".react-flow__viewport")!
    const transform = new DOMMatrixReadOnly(
      getComputedStyle(viewport).transform
    )
    return -transform.f / transform.d
  })
  expect(bendY).toBeLessThan(viewportTop)
  expect(bendY).toBeLessThan(
    Math.min(...model.nodes.map((node) => node.position.y))
  )
  const canvas = page.locator(
    `.react-flow__edge[data-id="${relationship.id}"] .react-flow__edge-path`
  )
  await expect(canvas).toHaveAttribute("d", /-1600/)

  await page.getByRole("button", { name: "Show minimap" }).click()
  const map = page.getByRole("img", { name: "Mini map" })
  const path = map.locator(".apollon-minimap-edge")
  await expect(path).toHaveAttribute("d", (await canvas.getAttribute("d"))!)
  const viewBox = (await map.getAttribute("viewBox"))!.split(" ").map(Number)
  expect(viewBox[1]).toBeLessThan(bendY)
})
