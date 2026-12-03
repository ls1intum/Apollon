import { test, expect, type Page } from "@playwright/test"
import * as fs from "node:fs"
import * as path from "node:path"
import { fileURLToPath } from "node:url"
import { waitForCanvasReady, openFixtureInLocalEditor } from "../helpers/canvas"
import type { ApollonEditor, UMLModel } from "@tumaet/apollon"

const __d = path.dirname(fileURLToPath(import.meta.url))
const readFixture = (name: string) =>
  JSON.parse(fs.readFileSync(path.join(__d, "..", "fixtures", name), "utf-8"))
const useCaseFixture = readFixture("use-case-diagram.json")
const activityFixture = readFixture("activity-diagram.json")
const flowchartFixture = readFixture("flowchart.json")
const packageFixture = readFixture("package-top-edge.json")

const BROWSE = "880e8400-e29b-41d4-a716-446655440033" // use-case oval
const INVENTORY = "880e8400-e29b-41d4-a716-446655440035" // use-case oval
const USE_CASE_EDGE = "edge-assoc-customer-browse"
const ACTIVITY_CONTAINER = "770e8400-e29b-41d4-a716-446655440021" // "Process Order"
const IO_NODE = "50e5f6a7-b8c9-4d0e-1f2a-3b4c5d6e7f8a" // flowchart parallelogram

async function nodeBox(page: Page, id: string) {
  return (await page
    .locator(`.react-flow__node[data-id="${id}"]`)
    .boundingBox())!
}

/** Screen geometry of a node's inscribed ellipse. */
async function ovalGeom(page: Page, id: string) {
  return page.evaluate((nid) => {
    const r = (
      document.querySelector(
        `.react-flow__node[data-id="${nid}"]`
      ) as HTMLElement
    ).getBoundingClientRect()
    return {
      cx: r.x + r.width / 2,
      cy: r.y + r.height / 2,
      rx: r.width / 2,
      ry: r.height / 2,
    }
  }, id)
}

test("a package edge meets the main body below its notation tab", async ({
  page,
}) => {
  await openFixtureInLocalEditor(page, packageFixture)
  await waitForCanvasReady(page)

  const geometry = await page.evaluate(() => {
    const node = document.querySelector('.react-flow__node[data-id="package"]')!
    const mainBody = node.querySelectorAll("svg rect")[1]
    const handle = node.querySelector(
      '.react-flow__handle[data-handleid="top-mid-left"]'
    )!
    const path = document.querySelector(
      '.react-flow__edge[data-id="class-to-package"] .react-flow__edge-path'
    ) as SVGPathElement
    const matrix = path.getScreenCTM()!
    const endpoint = path
      .getPointAtLength(path.getTotalLength())
      .matrixTransform(matrix)

    return {
      bodyTop: mainBody.getBoundingClientRect().top,
      handleCenter:
        handle.getBoundingClientRect().top +
        handle.getBoundingClientRect().height / 2,
      endpointY: endpoint.y,
    }
  })

  expect(
    Math.abs(geometry.handleCenter - geometry.bodyTop),
    "the interactive handle must sit on the package body, not above it"
  ).toBeLessThanOrEqual(1)
  expect(
    Math.abs(geometry.endpointY - geometry.bodyTop),
    "the arrow tip must touch the package body"
  ).toBeLessThanOrEqual(1)

  await page.getByRole("button", { name: "File" }).click()
  const downloadPromise = page.waitForEvent("download")
  await page.getByRole("menuitem", { name: "As SVG" }).click()
  const download = await downloadPromise
  const downloadPath = await download.path()
  if (!downloadPath) throw new Error("SVG export did not produce a file")
  const exportedSvg = fs.readFileSync(downloadPath, "utf-8")
  const exportedGeometry = await page.evaluate((svg) => {
    const doc = new DOMParser().parseFromString(svg, "image/svg+xml")
    const packageGroup = Array.from(doc.querySelectorAll("g[transform]")).find(
      (group) =>
        group.querySelector('rect[x="0"][y="0"][width="40"][height="10"]')
    )
    const mainBody = packageGroup?.querySelector(
      'rect[x="0"][y="10"][width="160"][height="110"]'
    )
    const edge = doc.getElementById("class-to-package")
    const translate = packageGroup
      ?.getAttribute("transform")
      ?.match(/translate\(([-\d.]+)[,\s]+([-\d.]+)\)/)
    const pathNumbers =
      edge
        ?.getAttribute("d")
        ?.match(/-?\d+(?:\.\d+)?/g)
        ?.map(Number) ?? []
    return {
      bodyTop:
        Number(translate?.[2]) + Number(mainBody?.getAttribute("y") ?? NaN),
      endpointY: pathNumbers.at(-1),
    }
  }, exportedSvg)

  expect(
    Math.abs(exportedGeometry.endpointY! - exportedGeometry.bodyTop),
    "the exported arrow tip must touch the exported package body"
  ).toBeLessThanOrEqual(1)
})

test("pointercancel restores a straight-hook reconnect without a stale commit", async ({
  page,
}) => {
  await openFixtureInLocalEditor(page, useCaseFixture)
  await waitForCanvasReady(page)

  const edge = page.locator(`.react-flow__edge[data-id="${USE_CASE_EDGE}"]`)
  const edgePath = edge.locator(".react-flow__edge-path")
  const initialPath = await edgePath.getAttribute("d")
  await edgePath.click({ force: true })
  const endpointBox = (await edge
    .locator(".edge-endpoint-handle--target")
    .boundingBox())!
  const targetBox = await nodeBox(page, INVENTORY)

  await page.mouse.move(
    endpointBox.x + endpointBox.width / 2,
    endpointBox.y + endpointBox.height / 2
  )
  await page.mouse.down()
  await page.mouse.move(
    targetBox.x + targetBox.width / 2,
    targetBox.y + targetBox.height / 2,
    { steps: 12 }
  )
  await expect.poll(() => edgePath.getAttribute("d")).not.toBe(initialPath)
  await page.evaluate(() =>
    document.dispatchEvent(
      new PointerEvent("pointercancel", { bubbles: true, pointerId: 1 })
    )
  )
  await page.mouse.up()

  await expect.poll(() => edgePath.getAttribute("d")).toBe(initialPath)
  await expect
    .poll(() =>
      page.evaluate((edgeId) => {
        const raw = localStorage.getItem("persistenceModelStore")
        if (!raw) return null
        const parsed = JSON.parse(raw)
        const id = parsed.state.currentModelId
        return parsed.state.models[id]?.model?.edges?.find(
          (candidate: { id: string }) => candidate.id === edgeId
        )?.target
      }, USE_CASE_EDGE)
    )
    .toBe(BROWSE)
})

test("connecting to a use-case oval lands the endpoint on the ellipse curve, not the bbox corner", async ({
  page,
}) => {
  await openFixtureInLocalEditor(page, useCaseFixture)
  await waitForCanvasReady(page)

  // Draw a connection from the Browse oval down to the Inventory oval, aiming at
  // the Inventory oval's TOP-RIGHT — a point that, on a rectangle, would be the
  // empty bbox corner OUTSIDE the visible oval.
  const source = page.locator(`.react-flow__node[data-id="${BROWSE}"]`)
  await source.hover()
  await page.waitForTimeout(120)
  const handle = source
    .locator('.react-flow__handle[data-handleid="bottom"]')
    .first()
  const hb = await handle.boundingBox()
  const inv = await nodeBox(page, INVENTORY)
  const aim = { x: inv.x + inv.width - 12, y: inv.y + 12 }

  const edgeIds = () =>
    page.evaluate(() =>
      Array.from(document.querySelectorAll(".react-flow__edge[data-id]")).map(
        (e) => (e as HTMLElement).dataset.id as string
      )
    )
  const beforeIds = await edgeIds()

  await page.mouse.move(hb!.x + hb!.width / 2, hb!.y + hb!.height / 2)
  await page.mouse.down()
  await page.mouse.move(aim.x, aim.y, { steps: 16 })
  await page.mouse.up()

  // Isolate the edge just drawn — scanning ALL edges would let a pre-existing
  // edge's endpoint satisfy the assertion even if this connection never formed.
  let newEdgeId: string | undefined
  await expect
    .poll(
      async () => {
        newEdgeId = (await edgeIds()).find((cur) => !beforeIds.includes(cur))
        return newEdgeId
      },
      { message: "a connection to the oval must be created" }
    )
    .toBeTruthy()

  const g = await ovalGeom(page, INVENTORY)
  // The endpoint of the NEW edge closest to the Inventory oval's centre.
  const end = await page.evaluate(
    ({ geom, id }) => {
      const p = document.querySelector(
        `.react-flow__edge[data-id="${id}"] path.react-flow__edge-path`
      ) as SVGPathElement | null
      const ctm = p?.getScreenCTM()
      if (!p || !ctm || p.getTotalLength() === 0) return null
      let best: { x: number; y: number } | null = null
      let bestD = Infinity
      for (const len of [0, p.getTotalLength()]) {
        const q = p.getPointAtLength(len)
        const m = new DOMPoint(q.x, q.y).matrixTransform(ctm)
        const d = Math.hypot(m.x - geom.cx, m.y - geom.cy)
        if (d < bestD) {
          bestD = d
          best = { x: m.x, y: m.y }
        }
      }
      return best
    },
    { geom: g, id: newEdgeId as string }
  )

  expect(end, "the new edge's endpoint must exist").toBeTruthy()
  // On the ellipse, ((x-cx)/rx)² + ((y-cy)/ry)² == 1. The bbox top-right corner
  // would be ~2. Allow a little slack for the arrow-marker gap.
  const onEllipse =
    ((end!.x - g.cx) / g.rx) ** 2 + ((end!.y - g.cy) / g.ry) ** 2
  expect(onEllipse, "endpoint hugs the oval curve").toBeGreaterThan(0.75)
  expect(onEllipse, "endpoint is NOT in the empty bbox corner").toBeLessThan(
    1.4
  )
  // And it landed where we aimed (upper-right), not snapped to a side midpoint.
  expect(end!.x).toBeGreaterThan(g.cx)
  expect(end!.y).toBeLessThan(g.cy)
})

test("an edge endpoint can be reconnected onto a container node (e.g. an Activity)", async ({
  page,
}) => {
  // A container/parent node (activity, package, pool, subsystem …) is a valid
  // freeform reconnect target: an endpoint dragged onto one attaches to its
  // border instead of reverting.
  await openFixtureInLocalEditor(page, activityFixture)
  await waitForCanvasReady(page)
  const EDGE = "edge-flow-merge-ship"
  const edgePath = page.locator(
    `.react-flow__edge[data-id="${EDGE}"] path.react-flow__edge-path`
  )
  const pb = await edgePath.boundingBox()
  await page.mouse.click(pb!.x + pb!.width / 2, pb!.y + pb!.height / 2)
  await page.waitForTimeout(200)

  const container = await nodeBox(page, ACTIVITY_CONTAINER)
  const targetEnd = () =>
    page.evaluate((id) => {
      const p = document.querySelector(
        `.react-flow__edge[data-id="${id}"] path.react-flow__edge-path`
      ) as SVGPathElement | null
      const ctm = p?.getScreenCTM()
      if (!p || !ctm) return null
      const q = p.getPointAtLength(p.getTotalLength())
      const m = new DOMPoint(q.x, q.y).matrixTransform(ctm)
      return { x: m.x, y: m.y }
    }, EDGE)

  const before = await targetEnd()
  const handle = await page
    .locator(
      `.react-flow__edge[data-id="${EDGE}"] .edge-endpoint-handle--target`
    )
    .boundingBox()
  const aim = {
    x: container.x + container.width * 0.6,
    y: container.y + container.height - 4,
  }
  await page.mouse.move(
    handle!.x + handle!.width / 2,
    handle!.y + handle!.height / 2
  )
  await page.mouse.down()
  await page.mouse.move(aim.x, aim.y, { steps: 18 })
  await page.mouse.up()
  await page.waitForTimeout(250)

  const after = await targetEnd()
  expect(before, "endpoint existed before reconnect").toBeTruthy()
  expect(after, "endpoint exists after reconnect").toBeTruthy()
  // The endpoint moved and now sits on the container's border.
  expect(
    Math.hypot(after!.x - before!.x, after!.y - before!.y)
  ).toBeGreaterThan(20)
  expect(Math.abs(after!.y - (container.y + container.height))).toBeLessThan(14)
  expect(after!.x).toBeGreaterThan(container.x)
  expect(after!.x).toBeLessThan(container.x + container.width)
})

test("reconnecting onto the input/output parallelogram follows the slanted outline", async ({
  page,
}) => {
  await openFixtureInLocalEditor(page, flowchartFixture)
  await waitForCanvasReady(page)
  const io = await nodeBox(page, IO_NODE)
  const EDGE = "edge-decision-print" // its target sits on the IO node's left side

  const targetEnd = () =>
    page.evaluate((id) => {
      const p = document.querySelector(
        `.react-flow__edge[data-id="${id}"] path.react-flow__edge-path`
      ) as SVGPathElement | null
      const ctm = p?.getScreenCTM()
      if (!p || !ctm) return null
      const q = p.getPointAtLength(p.getTotalLength())
      const m = new DOMPoint(q.x, q.y).matrixTransform(ctm)
      return { x: m.x, y: m.y }
    }, EDGE)

  const reconnectTo = async (y: number) => {
    const pb = await page
      .locator(
        `.react-flow__edge[data-id="${EDGE}"] path.react-flow__edge-path`
      )
      .boundingBox()
    await page.mouse.click(pb!.x + pb!.width / 2, pb!.y + pb!.height / 2)
    await page.waitForTimeout(150)
    const handle = await page
      .locator(
        `.react-flow__edge[data-id="${EDGE}"] .edge-endpoint-handle--target`
      )
      .boundingBox()
    await page.mouse.move(
      handle!.x + handle!.width / 2,
      handle!.y + handle!.height / 2
    )
    await page.mouse.down()
    await page.mouse.move(io.x + 4, y, { steps: 14 })
    await page.mouse.up()
    await page.waitForTimeout(200)
    return targetEnd()
  }

  // Left edge slants from inset-at-top to flush-at-bottom, so a drop high up
  // lands further right than one low down — proving a continuous outline, not a
  // fixed point, and never in the empty bbox corner.
  const top = await reconnectTo(io.y + 8)
  const bottom = await reconnectTo(io.y + io.height - 8)
  expect(top && bottom).toBeTruthy()
  const insetTop = top!.x - io.x
  const insetBottom = bottom!.x - io.x
  expect(insetTop).toBeGreaterThan(insetBottom + 5) // sheared: top is inset more
  expect(insetBottom).toBeLessThan(6) // flush with the bbox at the bottom
})

test("a tiny reconnect drag on a straight edge keeps the arrow on the node (no gap)", async ({
  page,
}) => {
  // Regression (the user's report): dragging a straight edge's endpoint a little
  // way along the edge left a ~15px gap between the arrowhead and the node,
  // because the drag preview applied the marker padding the committed edge does
  // not. The tip must stay on the target's border throughout a small drag.
  await openFixtureInLocalEditor(page, readFixture("two-class-fresh-edge.json"))
  await waitForCanvasReady(page)
  const EDGE = "231f7ef5-b43d-4187-8996-f7726ed6e919"
  const TARGET = "32659cdc-bd03-46f3-918c-ee8dbba9c15b"
  const tgt = await nodeBox(page, TARGET) // edge enters its LEFT border (tgt.x)

  const tipX = () =>
    page.evaluate((id) => {
      const p = document.querySelector(
        `.react-flow__edge[data-id="${id}"] path.react-flow__edge-path`
      ) as SVGPathElement | null
      const ctm = p?.getScreenCTM()
      if (!p || !ctm) return null
      const q = p.getPointAtLength(p.getTotalLength())
      return new DOMPoint(q.x, q.y).matrixTransform(ctm).x
    }, EDGE)

  const pb = await page
    .locator(`.react-flow__edge[data-id="${EDGE}"] path.react-flow__edge-path`)
    .boundingBox()
  await page.mouse.click(pb!.x + pb!.width / 2, pb!.y + pb!.height / 2)
  await page.waitForTimeout(200)
  const handle = await page
    .locator(
      `.react-flow__edge[data-id="${EDGE}"] .edge-endpoint-handle--target`
    )
    .boundingBox()

  for (const dx of [8, 16]) {
    await page.mouse.move(
      handle!.x + handle!.width / 2,
      handle!.y + handle!.height / 2
    )
    await page.mouse.down()
    await page.mouse.move(
      handle!.x + handle!.width / 2 - dx,
      handle!.y + handle!.height / 2,
      {
        steps: 5,
      }
    )
    await page.waitForTimeout(100)
    const gap = (await tipX())! - tgt.x
    await page.mouse.up()
    await page.waitForTimeout(100)
    expect(
      Math.abs(gap),
      `tiny drag (${dx}px) must not detach the arrow`
    ).toBeLessThan(6)
  }
})

test("the ghost preview matches where a use-case oval connection lands (no drift)", async ({
  page,
}) => {
  // The oval connects continuously along its curve via the freeform path, so a
  // new connection must land exactly where the dashed ghost previewed it — not a
  // few px off at a fixed handle.
  await openFixtureInLocalEditor(page, useCaseFixture)
  await waitForCanvasReady(page)
  const dst = await nodeBox(page, INVENTORY)
  const before = await page.evaluate(() =>
    Array.from(document.querySelectorAll(".react-flow__edge")).map((e) =>
      e.getAttribute("data-id")
    )
  )
  await page.locator(`.react-flow__node[data-id="${BROWSE}"]`).hover()
  await page.waitForTimeout(150)
  const h = await page
    .locator(
      `.react-flow__node[data-id="${BROWSE}"] .react-flow__handle[data-handleid="bottom"]`
    )
    .first()
    .boundingBox()
  // A clearly OFF-cardinal aim (upper-left of the oval), where handle-snapping
  // and the ray projection diverge most.
  await page.mouse.move(h!.x + h!.width / 2, h!.y + h!.height / 2)
  await page.mouse.down()
  await page.mouse.move(dst.x + 22, dst.y + 20, { steps: 18 })
  await page.waitForTimeout(120)
  const ghost = await page.evaluate(() => {
    const p = document.querySelector(
      "path.react-flow__connection-path"
    ) as SVGPathElement | null
    const ctm = p?.getScreenCTM()
    if (!p || !ctm || p.getTotalLength() === 0) return null
    const q = p.getPointAtLength(p.getTotalLength())
    const m = new DOMPoint(q.x, q.y).matrixTransform(ctm)
    return { x: m.x, y: m.y }
  })
  await page.mouse.up()
  await page.waitForTimeout(300)
  const commit = await page.evaluate((b) => {
    const now = Array.from(document.querySelectorAll(".react-flow__edge")).map(
      (e) => e.getAttribute("data-id")
    )
    const id = now.find((x) => !b.includes(x))
    if (!id) return null
    const p = document.querySelector(
      `.react-flow__edge[data-id="${id}"] path.react-flow__edge-path`
    ) as SVGPathElement | null
    const ctm = p?.getScreenCTM()
    if (!p || !ctm) return null
    const q = p.getPointAtLength(p.getTotalLength())
    const m = new DOMPoint(q.x, q.y).matrixTransform(ctm)
    return { x: m.x, y: m.y }
  }, before)
  expect(
    ghost && commit,
    "a connection must be created with a ghost preview"
  ).toBeTruthy()
  // The committed endpoint (nearer the oval) matches the ghost within a couple px.
  expect(Math.hypot(ghost!.x - commit!.x, ghost!.y - commit!.y)).toBeLessThan(8)
})

test("connecting to a use-case oval shows a snap circle at the live attach point, at any angle", async ({
  page,
}) => {
  await openFixtureInLocalEditor(page, useCaseFixture)
  await waitForCanvasReady(page)
  const dst = await nodeBox(page, INVENTORY)
  const cx = dst.x + dst.width / 2
  const cy = dst.y + dst.height / 2
  await page.locator(`.react-flow__node[data-id="${BROWSE}"]`).hover()
  await page.waitForTimeout(150)
  const h = await page
    .locator(
      `.react-flow__node[data-id="${BROWSE}"] .react-flow__handle[data-handleid="bottom"]`
    )
    .first()
    .boundingBox()
  // Aim at an OFF-cardinal point (~60°) — the case with no visible handle.
  const aim = {
    x: cx + (dst.width / 2) * 0.5 * 0.9,
    y: cy + (dst.height / 2) * 0.87 * 0.9,
  }
  await page.mouse.move(h!.x + h!.width / 2, h!.y + h!.height / 2)
  await page.mouse.down()
  await page.mouse.move(aim.x, aim.y, { steps: 16 })
  await page.waitForTimeout(100)
  const circle = await page.evaluate(() => {
    const c = document.querySelector(
      ".apollon-connection-snap-circle"
    ) as SVGCircleElement | null
    const ctm = c?.getScreenCTM()
    if (!c || !ctm) return null
    const m = new DOMPoint(
      c.cx.baseVal.value,
      c.cy.baseVal.value
    ).matrixTransform(ctm)
    return { x: m.x, y: m.y }
  })
  expect(
    circle,
    "a snap circle must appear off-cardinal on the oval"
  ).toBeTruthy()
  await page.mouse.up()
  await page.waitForTimeout(250)
  // The committed edge's endpoint on the oval matches where the circle showed.
  const end = await page.evaluate((c) => {
    const paths = Array.from(
      document.querySelectorAll(".react-flow__edge path.react-flow__edge-path")
    ) as SVGPathElement[]
    let best: { x: number; y: number } | null = null
    let bd = Infinity
    for (const p of paths) {
      const ctm = p.getScreenCTM()
      if (!ctm || p.getTotalLength() === 0) continue
      for (const len of [0, p.getTotalLength()]) {
        const q = p.getPointAtLength(len)
        const m = new DOMPoint(q.x, q.y).matrixTransform(ctm)
        const d = Math.hypot(m.x - c.x, m.y - c.y)
        if (d < bd) {
          bd = d
          best = { x: m.x, y: m.y }
        }
      }
    }
    return best
  }, circle)
  expect(
    Math.hypot(end!.x - circle!.x, end!.y - circle!.y),
    "the edge lands where the snap circle showed"
  ).toBeLessThan(6)
})

test("a use-case oval connection lands at the aimed angle, including diagonals (no drift)", async ({
  page,
}) => {
  // A diagonal aim lands where aimed at every angle, not pulled toward the
  // nearest bounding-box side.
  await openFixtureInLocalEditor(page, useCaseFixture)
  await waitForCanvasReady(page)
  const g = await ovalGeom(page, INVENTORY)
  for (const deg of [45, 135, 225, 315]) {
    await openFixtureInLocalEditor(page, useCaseFixture)
    await waitForCanvasReady(page)
    const before = await page.evaluate(() =>
      Array.from(document.querySelectorAll(".react-flow__edge")).map((e) =>
        e.getAttribute("data-id")
      )
    )
    await page.locator(`.react-flow__node[data-id="${BROWSE}"]`).hover()
    await page.waitForTimeout(120)
    const h = await page
      .locator(
        `.react-flow__node[data-id="${BROWSE}"] .react-flow__handle[data-handleid="bottom"]`
      )
      .first()
      .boundingBox()
    const th = (deg * Math.PI) / 180
    const aim = { x: g.cx + g.rx * Math.cos(th), y: g.cy + g.ry * Math.sin(th) }
    await page.mouse.move(h!.x + h!.width / 2, h!.y + h!.height / 2)
    await page.mouse.down()
    await page.mouse.move(aim.x, aim.y, { steps: 14 })
    await page.mouse.up()
    await page.waitForTimeout(250)
    const end = await page.evaluate(
      ({ b, cx, cy }) => {
        const now = Array.from(
          document.querySelectorAll(".react-flow__edge")
        ).map((e) => e.getAttribute("data-id"))
        const id = now.find((x) => !b.includes(x))
        if (!id) return null
        const p = document.querySelector(
          `.react-flow__edge[data-id="${id}"] path.react-flow__edge-path`
        ) as SVGPathElement | null
        const ctm = p?.getScreenCTM()
        if (!p || !ctm) return null
        const pts = [0, p.getTotalLength()].map((l) => {
          const q = p.getPointAtLength(l)
          const m = new DOMPoint(q.x, q.y).matrixTransform(ctm)
          return { x: m.x, y: m.y }
        })
        return Math.hypot(pts[0].x - cx, pts[0].y - cy) <
          Math.hypot(pts[1].x - cx, pts[1].y - cy)
          ? pts[0]
          : pts[1]
      },
      { b: before, cx: g.cx, cy: g.cy }
    )
    expect(end, `edge created aiming ${deg}°`).toBeTruthy()
    expect(
      Math.hypot(end!.x - aim.x, end!.y - aim.y),
      `${deg}° must land at the aimed point, not drift to a cardinal`
    ).toBeLessThan(8)
  }
})

test("reconnecting between close nodes snaps to the nearest, not the top-most", async ({
  page,
}) => {
  // Regression: the drop resolver picked the top-most intersecting node, so with
  // two nodes close together an endpoint dragged over one could grab its
  // neighbour just because the neighbour was on top. It must pick the nearest.
  const base = readFixture("two-class-fresh-edge.json")
  const B = "32659cdc-bd03-46f3-918c-ee8dbba9c15b" // the edge's target node
  const C = "cccc0000-0000-0000-0000-000000000003"
  const cNode = JSON.parse(JSON.stringify(base.nodes[0]))
  cNode.id = C
  cNode.position = { x: 785, y: 370 } // B spans 640–800, C spans 785–945 (C on top)
  cNode.measured = { width: 160, height: 100 }
  cNode.data.name = "C"
  const fixture = { ...base, nodes: [...base.nodes, cNode] }
  const EDGE = base.edges[0].id

  await openFixtureInLocalEditor(page, fixture)
  await waitForCanvasReady(page)
  const b = await nodeBox(page, B)
  const c = await nodeBox(page, C)
  const pb = await page
    .locator(`.react-flow__edge[data-id="${EDGE}"] path.react-flow__edge-path`)
    .boundingBox()
  await page.mouse.click(pb!.x + pb!.width / 2, pb!.y + pb!.height / 2)
  await page.waitForTimeout(200)
  const handle = await page
    .locator(
      `.react-flow__edge[data-id="${EDGE}"] .edge-endpoint-handle--target`
    )
    .boundingBox()
  // Drag the endpoint INSIDE B, just left of C's left edge — nearest is B.
  await page.mouse.move(
    handle!.x + handle!.width / 2,
    handle!.y + handle!.height / 2
  )
  await page.mouse.down()
  await page.mouse.move(c.x - 6, b.y + b.height / 2, { steps: 16 })
  await page.mouse.up()
  await page.waitForTimeout(200)

  const target = await page.evaluate((eid) => {
    const raw = localStorage.getItem("persistenceModelStore")
    if (!raw) return null
    const p = JSON.parse(raw)
    const id = p.state.currentModelId
    return (p.state.models[id]?.model?.edges || []).find(
      (x: { id: string }) => x.id === eid
    )?.target
  }, EDGE)
  expect(
    target,
    "endpoint must snap to the nearer node B, not the top-most C"
  ).toBe(B)
})

test("a connection arc is grabbable when approached directly, not only via the body", async ({
  page,
}) => {
  // Regression: arcs protrude past the node box but only armed on node :hover,
  // so approaching one from OUTSIDE (without first crossing the body) left it
  // inert — "sometimes I can't grab the handle". Each side's arc must start a
  // connection when the pointer goes straight to it.
  const A = "95aac2b6-3e6b-4e6d-9201-52a498e6ea20"
  const B = "32659cdc-bd03-46f3-918c-ee8dbba9c15b"
  const edgeCount = () =>
    page.evaluate(() => {
      const raw = localStorage.getItem("persistenceModelStore")
      if (!raw) return 0
      const p = JSON.parse(raw)
      const id = p.state.currentModelId
      return (p.state.models[id]?.model?.edges || []).length
    })
  const sideArc = (
    a: { x: number; y: number; width: number; height: number },
    side: string
  ) =>
    ({
      top: { x: a.x + a.width / 2, y: a.y - 6 },
      bottom: { x: a.x + a.width / 2, y: a.y + a.height + 6 },
      left: { x: a.x - 6, y: a.y + a.height / 2 },
      right: { x: a.x + a.width + 6, y: a.y + a.height / 2 },
    })[side]!

  for (const side of ["top", "bottom", "left", "right"]) {
    await openFixtureInLocalEditor(page, readFixture("two-class-no-edge.json"))
    await waitForCanvasReady(page)
    const a = await nodeBox(page, A)
    const b = await nodeBox(page, B)
    const arc = sideArc(a, side)
    const before = await edgeCount()
    // Go STRAIGHT to the protruding arc — no prior hover over the node body.
    await page.mouse.move(arc.x, arc.y)
    await page.waitForTimeout(120)
    await page.mouse.down()
    await page.mouse.move(b.x + b.width / 2, b.y + b.height / 2, { steps: 14 })
    await page.mouse.up()
    await expect
      .poll(edgeCount, {
        message: `${side} arc must be grabbable from outside`,
      })
      .toBe(before + 1)
  }
})

test("a selected node's protruding arc does not swallow clicks meant for an overlapping neighbour", async ({
  page,
}) => {
  // A selected node is elevated; its armed arcs must not eat clicks on a node
  // beneath them. Approaching the neighbour from its own side (not through the
  // selected node's body) must select the neighbour.
  const A = "95aac2b6-3e6b-4e6d-9201-52a498e6ea20"
  const B = "32659cdc-bd03-46f3-918c-ee8dbba9c15b"
  const fixture = readFixture("two-class-no-edge.json")
  fixture.nodes[0].position = { x: 400, y: 300 }
  fixture.nodes[1].position = { x: 520, y: 300 }
  fixture.nodes[0].measured = { width: 160, height: 100 }
  fixture.nodes[1].measured = { width: 160, height: 100 }
  await openFixtureInLocalEditor(page, fixture)
  await waitForCanvasReady(page)
  const a = await nodeBox(page, A)
  const b = await nodeBox(page, B)
  await page.mouse.click(a.x + 30, a.y + a.height / 2) // select A
  await page.waitForTimeout(120)
  await page.mouse.move(b.x + b.width + 80, b.y + b.height / 2) // clear A hover
  await page.waitForTimeout(120)
  // Click where A's RIGHT arc overlaps B's body, approaching from B's side.
  const px = a.x + a.width + 7
  const py = a.y + a.height / 2
  await page.mouse.move(px + 60, py)
  await page.mouse.move(px, py, { steps: 8 })
  await page.waitForTimeout(120)
  await page.mouse.down()
  await page.mouse.up()
  await page.waitForTimeout(150)
  const selected = await page.evaluate(() =>
    document
      .querySelector(".react-flow__node.selected")
      ?.getAttribute("data-id")
  )
  expect(selected, "click must fall through to the neighbour B").toBe(B)
})

test("a BPMN annotation is not a connection target", async ({ page }) => {
  // bpmnAnnotation is mode "none" and its handles are not connectable ENDS, so
  // neither the freeform drop path nor React Flow's native valid-handle path can
  // attach an edge to it — while an association SOURCED at it still renders.
  const SOURCE = "cc3d4e5f-a6b7-4c8d-9e0f-1a2b3c4d5e6f" // a task
  const ANNOTATION = "c39d0e1f-a2b3-4c4d-5e6f-7a8b9c0d1e2f"
  await openFixtureInLocalEditor(page, readFixture("bpmn.json"))
  await waitForCanvasReady(page)
  const edgeCount = () =>
    page.evaluate(() => {
      const raw = localStorage.getItem("persistenceModelStore")
      if (!raw) return 0
      const p = JSON.parse(raw)
      const id = p.state.currentModelId
      return (p.state.models[id]?.model?.edges || []).length
    })

  // An existing association anchored to the annotation's handle still renders
  // (the handles are kept, only their connectable-end is off).
  await expect(
    page.locator(`.react-flow__edge[data-id="edge-annotation-validate"]`)
  ).toBeAttached()

  const before = await edgeCount()
  const src = await nodeBox(page, SOURCE)
  const ann = await nodeBox(page, ANNOTATION)
  // Grab the source task's bottom arc and drag onto the annotation's centre.
  await page.mouse.move(src.x + src.width / 2, src.y + src.height + 6)
  await page.waitForTimeout(120)
  await page.mouse.down()
  await page.mouse.move(ann.x + ann.width / 2, ann.y + ann.height / 2, {
    steps: 16,
  })
  await page.waitForTimeout(60)
  await page.mouse.up()
  await page.waitForTimeout(200)
  expect(await edgeCount(), "no edge attaches to a BPMN annotation").toBe(
    before
  )
})

function activityRoutingFixture(): UMLModel {
  const block = (
    id: string,
    type: UMLModel["nodes"][number]["type"],
    x: number,
    y: number,
    width: number,
    height: number
  ) => ({
    id,
    type,
    position: { x, y },
    width,
    height,
    measured: { width, height },
    data: { name: id },
  })
  return {
    id: "shape-aware-activity-routing",
    title: "Activity routing",
    type: "ActivityDiagram",
    version: "4.2.0",
    nodes: [
      block("incoming", "activityActionNode", 180, 132, 140, 80),
      block("condition", "activityMergeNode", 510, 156, 60, 40),
      block("outgoing", "activityActionNode", 690, 136, 140, 80),
      block("alternate", "activityActionNode", 690, 316, 140, 80),
    ],
    edges: [],
    assessments: {},
  }
}

async function openSavedRoutingFixture(page: Page, model: UMLModel) {
  // Seed the browser once and let the normal local editor persist all edits.
  // A reload later in the test must read its own saved state.
  await page.addInitScript((fixture) => {
    if (sessionStorage.getItem("routing-fixture-seeded")) return
    sessionStorage.setItem("routing-fixture-seeded", "true")
    localStorage.setItem(
      "persistenceModelStore",
      JSON.stringify({
        state: {
          models: {
            [fixture.id]: {
              id: fixture.id,
              model: fixture,
              lastModifiedAt: new Date().toISOString(),
            },
          },
          currentModelId: fixture.id,
        },
        version: 0,
      })
    )
  }, model)
  await page.goto(`/local/${model.id}`)
  await waitForCanvasReady(page)
}

async function persistedEdges(page: Page) {
  return page.evaluate(() => {
    const store = JSON.parse(localStorage.getItem("persistenceModelStore")!)
    return store.state.models[store.state.currentModelId].model
      .edges as UMLModel["edges"]
  })
}

async function dragFromNodePort(
  page: Page,
  from: string,
  into: string,
  sourceHandle = "right",
  targetHandle?: string
) {
  const fromNode = page.locator(`.react-flow__node[data-id="${from}"]`)
  await fromNode.hover()
  const start = await fromNode
    .locator(`.react-flow__handle[data-handleid="${sourceHandle}"]`)
    .evaluate((handle, side) => {
      const box = handle.getBoundingClientRect()
      const x = box.x + box.width / 2
      const y = box.y + box.height / 2
      // An edge endpoint owns the shared centre. Start from the node arc
      // alongside it to exercise the separate "create edge" gesture.
      for (const offset of [0, -6, -9, 6, 9]) {
        const point =
          side === "right" || side === "left"
            ? { x, y: y + offset }
            : { x: x + offset, y }
        if (document.elementFromPoint(point.x, point.y) === handle) return point
      }
      throw new Error(`Missing pointer hit area for the ${side} port`)
    }, sourceHandle)
  const box = targetHandle
    ? (await page
        .locator(
          `.react-flow__node[data-id="${into}"] .react-flow__handle[data-handleid="${targetHandle}"]`
        )
        .boundingBox())!
    : await nodeBox(page, into)
  const target = { x: box.x + box.width / 2, y: box.y + box.height / 2 }

  await page.mouse.move(start.x, start.y)
  await page.mouse.down()
  await page.mouse.move(target.x, target.y, { steps: 20 })
  if (targetHandle) {
    const landedOn = await page.evaluate(
      ({ x, y }) =>
        document.elementFromPoint(x, y)?.getAttribute("data-handleid"),
      target
    )
    expect(landedOn, "native handle hit before release").toBe(targetHandle)
  }
  await page.mouse.up()
}

const routedEdgePath = (page: Page, id: string) =>
  page.locator(`.react-flow__edge[data-id="${id}"] .react-flow__edge-path`)

async function dragRoutedEndpoint(
  page: Page,
  id: string,
  end: "source" | "target",
  drop: { x: number; y: number }
) {
  const box = (await page
    .locator(`.react-flow__edge[data-id="${id}"] .edge-endpoint-handle--${end}`)
    .boundingBox())!
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.mouse.move(drop.x, drop.y, { steps: 18 })
  await page.mouse.up()
}

async function expectSvgRouteParity(page: Page, label?: string) {
  const { before, after, mounted, snapshots } = await page.evaluate(
    async () => {
      const editor = (window as Window & { apollonEditor: ApollonEditor })
        .apollonEditor
      const before = editor.model
      const geometry = (path: Element) => ({
        id: path.id,
        d: path.getAttribute("d"),
      })
      const markers = (root: ParentNode) =>
        [...root.querySelectorAll("[data-inline-marker]")].map((marker) =>
          ["d", "cx", "cy", "r"].map((attr) => marker.getAttribute(attr))
        )
      const mounted = {
        edges: [...document.querySelectorAll(".react-flow__edge-path")].map(
          geometry
        ),
        markers: markers(document.querySelector(".react-flow__viewport")!),
      }
      const snapshots = []
      for (const svgMode of ["web", "compat"] as const) {
        const { svg } = await editor.exportAsSVG({ svgMode })
        const doc = new DOMParser().parseFromString(svg, "image/svg+xml")
        snapshots.push({
          edges: mounted.edges.map(({ id }) => {
            const path = doc.getElementById(id)
            return path && geometry(path)
          }),
          markers: markers(doc),
          labels: [...doc.querySelectorAll("text")].map(
            (text) => text.textContent
          ),
        })
      }
      return { before, after: editor.model, mounted, snapshots }
    }
  )
  expect(mounted.edges.length).toBeGreaterThan(0)
  for (const { edges, markers, labels } of snapshots) {
    expect({ edges, markers }).toEqual(mounted)
    if (label) expect(labels).toContain(label)
  }
  expect(after).toEqual(before)
  return after
}

test("activity condition aligns, reconnects and exports the route saved after zoom and move", async ({
  page,
}) => {
  await openSavedRoutingFixture(page, activityRoutingFixture())
  await dragFromNodePort(page, "incoming", "condition")
  await expect.poll(() => persistedEdges(page)).toHaveLength(1)
  const [incoming] = await persistedEdges(page)
  expect([incoming.source, incoming.target, incoming.type]).toEqual([
    "incoming",
    "condition",
    "ActivityControlFlow",
  ])
  // With only one edge there is no sibling-lane alignment to mask the bug.
  await expect(routedEdgePath(page, incoming.id)).toHaveAttribute(
    "d",
    "M 320 176 L 510 176"
  )

  await dragFromNodePort(page, "condition", "outgoing")
  await expect.poll(() => persistedEdges(page)).toHaveLength(2)
  const [, outgoing] = await persistedEdges(page)
  expect([outgoing.source, outgoing.target, outgoing.type]).toEqual([
    "condition",
    "outgoing",
    "ActivityControlFlow",
  ])

  await expect(routedEdgePath(page, incoming.id)).toHaveAttribute(
    "d",
    "M 320 176 L 510 176"
  )
  await expect(routedEdgePath(page, outgoing.id)).toHaveAttribute(
    "d",
    "M 570 176 L 690 176"
  )
  await page.getByRole("button", { name: "Zoom out" }).click()
  await expect(routedEdgePath(page, incoming.id)).toHaveAttribute(
    "d",
    "M 320 176 L 510 176"
  )

  await routedEdgePath(page, outgoing.id).click({ force: true })
  const alternate = await nodeBox(page, "alternate")
  await dragRoutedEndpoint(page, outgoing.id, "target", {
    x: alternate.x + 12,
    y: alternate.y + alternate.height / 2,
  })
  await expect
    .poll(
      async () =>
        (await persistedEdges(page)).find(({ id }) => id === outgoing.id)
          ?.target
    )
    .toBe("alternate")

  await routedEdgePath(page, incoming.id).click({ force: true })
  await dragRoutedEndpoint(page, incoming.id, "source", {
    x: alternate.x - 100,
    y: alternate.y + alternate.height + 100,
  })
  await expect.poll(() => persistedEdges(page)).toContainEqual(incoming)
  const replacement = await nodeBox(page, "outgoing")
  await dragRoutedEndpoint(page, incoming.id, "source", {
    x: replacement.x + 12,
    y: replacement.y + replacement.height / 2,
  })
  await expect
    .poll(async () =>
      (await persistedEdges(page)).find(({ id }) => id === incoming.id)
    )
    .toMatchObject({ source: "outgoing", target: "condition" })
  expect(await persistedEdges(page)).toHaveLength(2)

  const beforeMove = await routedEdgePath(page, outgoing.id).getAttribute("d")
  const moved = await nodeBox(page, "alternate")
  await page.mouse.move(moved.x + moved.width / 2, moved.y + moved.height / 2)
  await page.mouse.down()
  await page.mouse.move(
    moved.x + moved.width / 2,
    moved.y + moved.height / 2 - 100,
    { steps: 12 }
  )
  await page.mouse.up()
  await expect
    .poll(() => routedEdgePath(page, outgoing.id).getAttribute("d"))
    .not.toBe(beforeMove)
  await waitForCanvasReady(page)
  const savedEdges = await persistedEdges(page)
  const savedPath = await routedEdgePath(page, outgoing.id).getAttribute("d")

  await page.reload()
  await waitForCanvasReady(page)
  expect(await persistedEdges(page)).toEqual(savedEdges)
  await expect(routedEdgePath(page, outgoing.id)).toHaveAttribute(
    "d",
    savedPath!
  )
  await expectSvgRouteParity(page)
})

test("occupied activity arc creates a branch on both body and native handle drops", async ({
  page,
}) => {
  const model = activityRoutingFixture()
  model.nodes.find(({ id }) => id === "condition")!.position.x = 360
  model.edges = [
    {
      id: "existing",
      source: "incoming",
      target: "condition",
      type: "ActivityControlFlow",
      sourceHandle: "right",
      targetHandle: "left",
      data: { points: [] },
    },
  ]
  await openSavedRoutingFixture(page, model)
  await dragFromNodePort(page, "incoming", "alternate")
  await expect.poll(() => persistedEdges(page)).toHaveLength(2)
  expect(await persistedEdges(page)).toContainEqual(model.edges[0])
  await dragFromNodePort(page, "incoming", "outgoing", "right", "left")
  await expect.poll(() => persistedEdges(page)).toHaveLength(3)
  const edges = await persistedEdges(page)
  expect(edges).toContainEqual(model.edges[0])
  expect(edges.find(({ target }) => target === "outgoing")?.targetHandle).toBe(
    "left"
  )
})

test("a small Activity Initial connects straight down to an action", async ({
  page,
}) => {
  const model = activityRoutingFixture()
  const [action, initial] = model.nodes
  Object.assign(initial, {
    type: "activityInitialNode",
    position: { x: 225, y: 120 },
    width: 50,
    height: 50,
    measured: { width: 50, height: 50 },
  })
  action.position.y = 340
  model.nodes = [action, initial]
  await openSavedRoutingFixture(page, model)
  await dragFromNodePort(page, initial.id, action.id, "bottom", "top")
  await expect.poll(() => persistedEdges(page)).toHaveLength(1)
  const [edge] = await persistedEdges(page)
  expect([
    edge.source,
    edge.target,
    edge.sourceHandle,
    edge.targetHandle,
  ]).toEqual([initial.id, action.id, "bottom", "top"])
  await expect(routedEdgePath(page, edge.id)).toHaveAttribute(
    "d",
    "M 250 170 L 250 340"
  )
})

for (const [diagram, box, diamond, type] of [
  ["Flowchart", "flowchartProcess", "flowchartDecision", "FlowChartFlowline"],
  ["BPMN", "bpmnTask", "bpmnGateway", "BPMNSequenceFlow"],
] as const) {
  test(`${diagram} routes into an offset diamond on the facing ports`, async ({
    page,
  }) => {
    const model = activityRoutingFixture()
    model.type = diagram
    model.nodes = model.nodes.slice(0, 2)
    const [source, target] = model.nodes
    source.type = box
    target.type = diamond
    await openSavedRoutingFixture(page, model)
    await dragFromNodePort(page, source.id, target.id)
    await expect.poll(() => persistedEdges(page)).toHaveLength(1)
    const [edge] = await persistedEdges(page)
    expect([edge.source, edge.target, edge.type]).toEqual([
      source.id,
      target.id,
      type,
    ])
    await expect(routedEdgePath(page, edge.id)).toHaveAttribute(
      "d",
      "M 320 176 L 510 176"
    )
  })
}

test("a resized Activity Condition uses its facing side when a straight port fits", async ({
  page,
}) => {
  const model = activityRoutingFixture()
  const [action, condition] = model.nodes
  model.nodes = [action, condition]
  Object.assign(action, {
    width: 100,
    height: 150,
    measured: { width: 100, height: 150 },
  })
  Object.assign(condition, {
    position: { x: 300, y: 219 },
    width: 300,
    height: 50,
    measured: { width: 300, height: 50 },
  })
  await openSavedRoutingFixture(page, model)
  await dragFromNodePort(page, action.id, condition.id)
  await expect.poll(() => persistedEdges(page)).toHaveLength(1)
  const [edge] = await persistedEdges(page)
  expect([edge.source, edge.target]).toEqual([action.id, condition.id])
  await expect(routedEdgePath(page, edge.id)).toHaveAttribute(
    "d",
    "M 280 244 L 300 244"
  )
})

for (const version of ["4.0.0", "4.1.0", "4.2.0"] as const) {
  test(`saved ${version} authored geometry survives reopen and SVG export`, async ({
    page,
  }) => {
    const model = activityRoutingFixture()
    const straight = version === "4.2.0"
    model.version = version
    model.nodes = model.nodes.slice(0, 2)
    if (straight) {
      model.type = "UseCaseDiagram"
      for (const node of model.nodes) node.type = "useCase"
    }
    const bends = [
      { x: 375, y: 172 },
      { x: 375, y: 240 },
      { x: 465, y: 240 },
      { x: 465, y: 176 },
    ]
    const edge: UMLModel["edges"][number] = {
      id: "authored",
      type: straight ? "UseCaseAssociation" : "ActivityControlFlow",
      source: "incoming",
      target: "condition",
      sourceHandle: "right",
      targetHandle: "left",
      data: {
        label: "authored label",
        points: straight
          ? [{ x: 420, y: 240 }]
          : [{ x: 320, y: 172 }, ...bends, { x: 510, y: 176 }],
      },
    }
    model.edges = [edge]
    await openSavedRoutingFixture(page, model)
    await expect(
      page.getByText("authored label", { exact: true })
    ).toBeVisible()
    const edgePath = routedEdgePath(page, edge.id)
    const path = await edgePath.getAttribute("d")
    expect(path).toContain(straight ? "420 240" : "240")
    if (!straight)
      await expect(
        page.locator(
          '.react-flow__edge[data-id="authored"] [data-inline-marker]'
        )
      ).toHaveCount(1)

    await page.reload()
    await waitForCanvasReady(page)
    await expect(edgePath).toHaveAttribute("d", path!)
    const reopened = await expectSvgRouteParity(page, "authored label")
    expect(reopened.version).toBe("4.2.0")
    expect(reopened.edges).toEqual([
      {
        ...edge,
        data: {
          ...edge.data,
          // Step routes reproject their terminal points onto the measured ports.
          // The authored interior bends and all relationship fields survive.
          points: straight
            ? edge.data.points
            : [{ x: 321, y: 172 }, ...bends, { x: 509, y: 176 }],
        },
      },
    ])
  })
}
