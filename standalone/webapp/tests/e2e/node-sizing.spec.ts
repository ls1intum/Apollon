import { expect, test, type Locator, type Page } from "@playwright/test"
import type { ApollonEditor, UMLModel } from "@tumaet/apollon"
import { waitForCanvasReady } from "../helpers/canvas"

type NodeModel = UMLModel["nodes"][number]

function node(
  id: string,
  type: NodeModel["type"],
  x: number,
  y: number,
  width: number,
  height: number,
  data: NodeModel["data"] = {}
): NodeModel {
  return {
    id,
    type,
    position: { x, y },
    width,
    height,
    measured: { width, height },
    data,
  }
}

async function openModel(
  page: Page,
  type: UMLModel["type"],
  nodes: NodeModel[],
  edges: UMLModel["edges"] = []
) {
  const model: UMLModel = {
    id: "sizing-audit",
    title: "Sizing audit",
    version: "4.2.0",
    type,
    nodes,
    edges,
    assessments: {},
  }
  await page.addInitScript((fixture) => {
    if (sessionStorage.getItem("sizing-fixture-seeded")) return
    sessionStorage.setItem("sizing-fixture-seeded", "true")
    localStorage.setItem(
      "persistenceModelStore",
      JSON.stringify({
        state: {
          currentModelId: fixture.id,
          models: {
            [fixture.id]: {
              id: fixture.id,
              model: fixture,
              lastModifiedAt: new Date().toISOString(),
            },
          },
        },
        version: 0,
      })
    )
  }, model)
  await page.goto(`/local/${model.id}`)
  await waitForCanvasReady(page, nodes.length > 0)
}

const onCanvas = (page: Page, id: string) =>
  page.locator(`.react-flow__node[data-id="${id}"]`)

function savedNodes(page: Page): Promise<NodeModel[]> {
  return page.evaluate(() => {
    const { state } = JSON.parse(localStorage.getItem("persistenceModelStore")!)
    return state.models[state.currentModelId].model.nodes
  })
}

async function resize(page: Page, host: Locator, dx: number, dy: number) {
  await host.click()
  await host.hover()
  await dragResizeGrip(
    page,
    host.locator(".react-flow__resize-control.handle.bottom.right"),
    dx,
    dy
  )
}

async function dragResizeGrip(
  page: Page,
  control: Locator,
  dx: number,
  dy: number
) {
  await expect(control).toBeVisible()
  const { x, y } = await control.evaluate((grip) => {
    const box = grip.getBoundingClientRect()
    const y = box.y + box.height / 2
    // The connection arcs cover parts of a resize line. Aim for a gap
    // between arcs, as in the shared resize affordance tests.
    const fractions = grip.classList.contains("line")
      ? [0.12, 0.19, 0.26, 0.33, 0.4, 0.47, 0.54, 0.61, 0.68, 0.75, 0.82, 0.89]
      : [0.5]
    for (const fraction of fractions) {
      const x = box.x + box.width * fraction
      if (document.elementFromPoint(x, y) === grip) return { x, y }
    }
    throw new Error("Resize grip has no reachable pointer target")
  })
  await page.mouse.move(x, y)
  expect(
    await page.evaluate(
      ({ x, y }) =>
        document
          .elementFromPoint(x, y)
          ?.classList.contains("react-flow__resize-control"),
      { x, y }
    ),
    "the resize grip receives the pointer"
  ).toBe(true)
  await page.mouse.down()
  await page.mouse.move(x + dx, y + dy, { steps: 12 })
  await page.mouse.up()
}

test("a filled pool keeps its edge grip and a fixed gateway across resize, undo and reopen", async ({
  page,
}) => {
  const pool = node("pool", "bpmnPool", 210, 135, 340, 220, {
    name: "Pool",
    fillColor: "#d2e7fb",
  })
  const gateway = {
    ...node("gateway", "bpmnGateway", 185, 90, 40, 40, { name: "Gateway" }),
    parentId: pool.id,
  }
  await openModel(page, "BPMN", [pool, gateway])
  const poolFrame = onCanvas(page, pool.id)
  const gatewayFrame = onCanvas(page, gateway.id)
  await gatewayFrame.click()
  await expect(gatewayFrame.locator(".react-flow__resize-control")).toHaveCount(
    0
  )
  await poolFrame.click({ position: { x: 80, y: 120 } })
  await poolFrame.hover({ position: { x: 80, y: 120 } })
  await dragResizeGrip(
    page,
    poolFrame.locator(".react-flow__resize-control.line.bottom"),
    0,
    40
  )
  await expect(poolFrame).toHaveCSS("height", "260px")
  expect((await savedNodes(page))[1]).toMatchObject(gateway)

  await page.keyboard.press("ControlOrMeta+KeyZ")
  await expect(poolFrame).toHaveCSS("height", "220px")
  await page.keyboard.press("ControlOrMeta+Shift+KeyZ")
  await expect(poolFrame).toHaveCSS("height", "260px")
  await page.reload()
  await waitForCanvasReady(page)
  await expect(poolFrame).toHaveCSS("height", "260px")
  await expect(gatewayFrame).toHaveCSS("width", "40px")
  await expect(gatewayFrame).toHaveCSS("height", "40px")
  expect((await savedNodes(page))[1]).toMatchObject(gateway)
})

test("an Activity Condition wraps within its resized body and keeps its port at low zoom", async ({
  page,
}) => {
  const label =
    "First decision line\n第二行 — العربية — a longer third line that needs wrapping"
  const nodes = [
    node("initial", "activityInitialNode", 90, 185, 50, 50),
    node("condition", "activityMergeNode", 180, 145, 160, 120, { name: label }),
    node("action", "activityActionNode", 510, 160, 160, 100, {
      name: "Action",
    }),
    node("empty", "activityMergeNode", 510, 330, 160, 120, { name: "" }),
  ]
  await openModel(page, "ActivityDiagram", nodes, [
    {
      id: "flow",
      source: "condition",
      target: "action",
      type: "ActivityControlFlow",
      sourceHandle: "right",
      targetHandle: "left",
      data: {
        points: [],
        sourceAnchor: { side: "right", ratio: 0.5 },
        targetAnchor: { side: "left", ratio: 0.5 },
      },
    },
  ])
  const condition = onCanvas(page, "condition")
  const initial = onCanvas(page, "initial")
  const lines = condition.locator("text > tspan")
  expect(await lines.count()).toBeGreaterThan(1)
  await expect(condition).toContainText("第二行")
  await expect(onCanvas(page, "empty").locator("text > tspan")).toHaveCount(0)
  await initial.click()
  await expect(initial.locator(".react-flow__resize-control")).toHaveCount(0)
  await expect(initial).toHaveCSS("width", "50px")
  const before = await savedNodes(page)
  const camera = page.locator(".react-flow__viewport")
  const cameraAtOpen = await camera.getAttribute("style")
  await page.getByRole("button", { name: "Zoom out", exact: true }).click()
  await expect(camera).not.toHaveAttribute("style", cameraAtOpen!)
  expect(await savedNodes(page)).toEqual(before)

  await resize(page, condition, -180, -160)
  await expect(condition).toHaveCSS("width", "50px")
  await expect(condition).toHaveCSS("height", "50px")
  await expect(condition.locator("svg[viewBox]").first()).toHaveAttribute(
    "viewBox",
    "0 0 50 50"
  )
  const edge = page.locator("#flow.react-flow__edge-path")
  await expect(edge).toHaveAttribute("d", /^M 230 170 /)
  const after = await savedNodes(page)
  expect(after.find(({ id }) => id === "condition")).toMatchObject({
    width: 50,
    height: 50,
    data: { name: label },
  })
  await page.reload()
  await waitForCanvasReady(page)
  await expect(edge).toHaveAttribute("d", /^M 230 170 /)
  expect(await savedNodes(page)).toEqual(after)
})

test("growing a nested node keeps its local position and grows both group bounds", async ({
  page,
}) => {
  await openModel(page, "ClassDiagram", [
    node("outer", "package", 180, 145, 340, 270, { name: "Outer" }),
    {
      ...node("inner", "package", 130, 70, 130, 130, { name: "Inner" }),
      parentId: "outer",
    },
    {
      ...node("child", "package", 60, 50, 60, 55, { name: "Child" }),
      parentId: "inner",
    },
  ])
  await resize(page, onCanvas(page, "child"), 185, 135)
  await expect
    .poll(async () =>
      (await savedNodes(page)).map(
        ({ id, width, height, position, parentId }) => ({
          id,
          width,
          height,
          position,
          parentId,
        })
      )
    )
    .toEqual([
      {
        id: "outer",
        width: 435,
        height: 310,
        position: { x: 180, y: 145 },
        parentId: undefined,
      },
      {
        id: "inner",
        width: 305,
        height: 240,
        position: { x: 130, y: 70 },
        parentId: "outer",
      },
      {
        id: "child",
        width: 245,
        height: 190,
        position: { x: 60, y: 50 },
        parentId: "inner",
      },
    ])
})

for (const [diagram, label, width, height] of [
  ["BPMN", "Pool", 200, 120],
  ["BPMN", "Data Object", 60, 60],
  ["PetriNet", "Transition", 40, 60],
] as const) {
  test(`new ${label} starts inside its resize constraints`, async ({
    page,
  }) => {
    await openModel(page, diagram, [])
    await page
      .getByRole("button", { name: `Add element: ${label}`, exact: true })
      .click()
    await expect.poll(() => savedNodes(page)).toHaveLength(1)
    const [added] = await savedNodes(page)
    const host = onCanvas(page, added.id)
    // A small outward movement must yield a small change from the placed
    // width. The height is untouched by a horizontal resize.
    await resize(page, host, 5, 0)
    await expect
      .poll(async () => (await savedNodes(page))[0])
      .toMatchObject({ width: width + 5, height })
    expect(added).toMatchObject({ width, height })
  })
}

function classModel(): { nodes: NodeModel[]; edges: UMLModel["edges"] } {
  return {
    nodes: [
      node("source", "class", 180, 145, 250, 180, {
        name: "Short class",
        attributes: [],
        methods: [],
      }),
      node("target", "class", 530, 80, 180, 40, {
        name: "Target",
        attributes: [],
        methods: [],
      }),
      node("empty", "class", 740, 80, 20, 180, {
        name: "",
        attributes: [],
        methods: [],
      }),
    ],
    edges: [
      {
        id: "class-edge",
        source: "source",
        target: "target",
        type: "ClassUnidirectional",
        sourceHandle: "bottom",
        targetHandle: "top",
        data: {
          points: [],
          sourceAnchor: { side: "bottom", ratio: 0.5 },
          targetAnchor: { side: "top", ratio: 0.5 },
        },
      },
    ],
  }
}

test("intrinsic class height matches its body, bottom port and SVG on reopen", async ({
  page,
}) => {
  const { nodes, edges } = classModel()
  await openModel(page, "ClassDiagram", nodes, edges)
  const source = onCanvas(page, "source")
  const edge = page.locator("#class-edge.react-flow__edge-path")
  await expect(source.locator("svg[viewBox]").first()).toHaveAttribute(
    "height",
    "40"
  )
  await expect(source).toHaveCSS("height", "40px")
  await expect(onCanvas(page, "empty")).toHaveCSS("height", "40px")
  await expect(edge).toHaveAttribute("d", /^M 305 185 /)
  expect((await savedNodes(page))[0]).toMatchObject({
    width: 250,
    height: 40,
    position: { x: 180, y: 145 },
  })
  await expect(
    page.getByRole("button", { name: "Undo", exact: true })
  ).toBeDisabled()

  await source.click()
  await page.getByRole("button", { name: "Edit element" }).click()
  const add = page.getByPlaceholder("Add attribute")
  await add.fill("size: Integer")
  await add.press("Enter")
  await expect(source).toHaveCSS("height", "70px")
  await page.keyboard.press("Escape")
  await source.click()
  await page.keyboard.press("ControlOrMeta+KeyZ")
  await expect(source).toHaveCSS("height", "40px")
  await page.keyboard.press("ControlOrMeta+Shift+KeyZ")
  await expect(source).toHaveCSS("height", "70px")
  await source.click()
  await page.getByRole("button", { name: "Edit element" }).click()
  await page.getByRole("button", { name: "Delete attribute" }).click()
  await expect(source).toHaveCSS("height", "40px")
  await page.keyboard.press("Escape")
  await resize(page, source, 50, 0)
  await expect(source).toHaveCSS("width", "300px")
  await expect(source).toHaveCSS("height", "40px")

  await page.reload()
  await waitForCanvasReady(page)
  await expect(edge).toHaveAttribute("d", /^M 330 185 /)
  const exported = await page.evaluate(async () => {
    const editor = (window as Window & { apollonEditor: ApollonEditor })
      .apollonEditor
    const before = editor.model
    const stale = structuredClone(before)
    stale.nodes[0].height = 180
    stale.nodes[0].measured.height = 180
    const paths = []
    for (const svgMode of ["web", "compat"] as const) {
      const current = await editor.exportAsSVG({ svgMode })
      const legacy = await (
        editor.constructor as typeof ApollonEditor
      ).exportModelAsSvg(stale, { svgMode })
      const readPath = ({ svg }: typeof current) =>
        new DOMParser()
          .parseFromString(svg, "image/svg+xml")
          .getElementById("class-edge")
          ?.getAttribute("d")
      paths.push({
        mounted: readPath(current),
        legacy: readPath(legacy),
        currentClip: current.clip,
        legacyClip: legacy.clip,
      })
    }
    return {
      before,
      after: editor.model,
      paths,
      inputHeight: stale.nodes[0].height,
    }
  })
  const mountedPath = await edge.getAttribute("d")
  for (const { mounted, legacy, currentClip, legacyClip } of exported.paths) {
    expect(mounted).toBe(mountedPath)
    expect(legacy).toBe(mountedPath)
    expect(legacyClip).toEqual(currentClip)
  }
  expect(exported.after).toEqual(exported.before)
  expect(exported.inputHeight).toBe(180)
})

for (const [diagram, type, data, height] of [
  [
    "ObjectDiagram",
    "objectName",
    { name: "Object", attributes: [], methods: [] },
    40,
  ],
  [
    "CommunicationDiagram",
    "communicationObjectName",
    { name: "Object", attributes: [], methods: [] },
    40,
  ],
  ["Sfc", "sfcActionTable", { actionRows: [] }, 30],
] as const) {
  test(`${type} uses the same content height for paint and saved geometry`, async ({
    page,
  }) => {
    await openModel(page, diagram, [
      node("content", type, 180, 145, 200, 170, data),
    ])
    const host = onCanvas(page, "content")
    await expect(host.locator("svg[viewBox]").first()).toHaveAttribute(
      "height",
      String(height)
    )
    await expect(host).toHaveCSS("height", `${height}px`)
    expect((await savedNodes(page))[0]).toMatchObject({ width: 200, height })
  })
}

test("a live peer sees the content height grow and undo with the row edit", async ({
  page,
  context,
}) => {
  const peer = await context.newPage()
  const id = "playgroundModelId"
  const fixture: UMLModel = {
    id,
    title: "Sizing peer",
    type: "ClassDiagram",
    version: "4.2.0",
    edges: [],
    assessments: {},
    nodes: [
      node("shared-class", "class", 440, 310, 250, 180, {
        name: "Shared class",
        attributes: [],
        methods: [],
      }),
    ],
  }
  for (const tab of [page, peer]) {
    tab.setDefaultTimeout(5000)
    await tab.addInitScript((model) => {
      localStorage.setItem(
        "persistenceModelStore",
        JSON.stringify({
          state: {
            models: {
              [model.id]: {
                id: model.id,
                model,
                lastModifiedAt: new Date().toISOString(),
              },
            },
          },
          version: 0,
        })
      )
    }, fixture)
    await tab.goto("/playground")
    await tab.getByText("Collaboration viewport test", { exact: true }).click()
    await tab.getByRole("button", { name: "Collapse test sidebar" }).click()
    await tab
      .getByRole("button", { name: "Collapse theme configuration" })
      .click()
    await tab
      .getByRole("button", { name: "Collapse playground controls" })
      .click()
    await tab.getByRole("button", { name: "Fit view", exact: true }).click()
    await expect(onCanvas(tab, "shared-class")).toHaveCSS("height", "40px")
  }
  await expect(
    peer.getByRole("button", { name: /click to follow/ })
  ).toHaveCount(1)
  await page.bringToFront()
  await onCanvas(page, "shared-class").click()
  await page.getByRole("button", { name: "Edit element" }).click()
  const add = page.getByPlaceholder("Add attribute")
  await add.fill("peerRow: Integer")
  await add.press("Enter")
  await expect(onCanvas(peer, "shared-class")).toHaveCSS("height", "70px")
  await expect(onCanvas(peer, "shared-class")).toContainText("peerRow")

  await page.keyboard.press("Escape")
  await onCanvas(page, "shared-class").click()
  await page.keyboard.press("ControlOrMeta+KeyZ")
  await expect(onCanvas(peer, "shared-class")).toHaveCSS("height", "40px")
  await expect(onCanvas(peer, "shared-class")).not.toContainText("peerRow")
  await expect(onCanvas(peer, "shared-class")).toHaveCSS("width", "250px")
  await peer.close()
})
