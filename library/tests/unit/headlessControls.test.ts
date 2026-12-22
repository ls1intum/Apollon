import { readFileSync } from "node:fs"
import { join } from "node:path"
import { afterEach, describe, expect, it, vi } from "vitest"
import { ApollonEditor } from "@/apollon-editor"
import { Position } from "@xyflow/react"
import { withHeadlessHandles } from "@/export/headlessHandles"
import type { UMLModel } from "@/typings"
import { importDiagram } from "@/utils/versionConverter"

afterEach(() => {
  vi.unstubAllGlobals()
})

// Inspect the temporary mount. Looking only at the final SVG would miss
// controls that were created and subsequently stripped from the download.
it.each(["class-diagram", "use-case-diagram", "flowchart"])(
  "skips editor controls only in the headless %s mount and preserves the connected edge",
  async (fixture) => {
    vi.stubGlobal(
      "DOMMatrixReadOnly",
      class {
        m22 = 1
      }
    )
    vi.stubGlobal("matchMedia", () => ({
      matches: false,
      addEventListener() {},
      removeEventListener() {},
    }))
    const file = join(
      import.meta.dirname,
      `../../../standalone/webapp/tests/fixtures/${fixture}.json`
    )
    const model = importDiagram(JSON.parse(readFileSync(file, "utf8")))
    const edge = model.edges[0]
    // Give React Flow precomputed endpoints, as a simulated DOM has no layout.
    const connected = {
      ...model,
      nodes: model.nodes.map((node) => ({
        ...node,
        handles: [
          {
            type: "source",
            id: "right",
            position: "right",
            x: node.width,
            y: node.height / 2,
            width: 1,
            height: 1,
          },
          {
            type: "target",
            id: "left",
            position: "left",
            x: 0,
            y: node.height / 2,
            width: 1,
            height: 1,
          },
        ],
      })),
      edges: [{ ...edge, sourceHandle: "right", targetHandle: "left" }],
    }
    const render = async (headless: boolean) => {
      const controls = { handles: false, endpoint: false, grid: false }
      const observer = new MutationObserver(() => {
        controls.handles ||= !!document.querySelector(".react-flow__handle")
        controls.endpoint ||= !!document.querySelector(".edge-endpoint-handle")
        controls.grid ||= !!document.querySelector(".react-flow__background")
      })
      observer.observe(document.body, { childList: true, subtree: true })
      try {
        const { svg } = await ApollonEditor.exportModelAsSvg(connected, {
          headless,
        })
        return { controls, svg }
      } finally {
        observer.disconnect()
      }
    }

    const server = await render(true)
    const browser = await render(false)
    expect(browser.controls).toEqual({
      handles: true,
      endpoint: true,
      grid: true,
    })
    expect(server.controls).toEqual({
      handles: false,
      endpoint: false,
      grid: false,
    })
    expect(server.svg).toContain(edge.id)
    expect(server.svg).toContain("<text")
    expect(server.svg).toEqual(browser.svg)
  }
)

it.each(["source", "target"] as const)(
  "reuses a supplied %s measurement for the opposite handle type",
  (type) => {
    const file = join(
      import.meta.dirname,
      "../../../standalone/webapp/tests/fixtures/use-case-diagram.json"
    )
    const model = importDiagram(JSON.parse(readFileSync(file, "utf8")))
    const node = model.nodes.find((n) => n.type === "useCase")!
    const measured = {
      id: "left",
      type,
      position: Position.Left,
      x: 17,
      y: 22,
      width: 12,
      height: 10,
    }
    const handles = [measured]
    const measuredNode = { ...node, handles }
    const result = withHeadlessHandles({
      ...model,
      nodes: [measuredNode, { ...node, id: "actor" }],
      edges: [
        {
          ...model.edges[0],
          source: "actor",
          target: node.id,
          targetHandle: "left",
        },
      ],
    })
    expect(result.nodes[0].handles).toEqual([
      measured,
      { ...measured, type: type === "source" ? "target" : "source" },
    ])
    expect(handles).toEqual([measured])
  }
)

describe("connectors in a headless export", () => {
  const load = (fixture = "class-diagram") => {
    vi.stubGlobal(
      "DOMMatrixReadOnly",
      class {
        m22 = 1
      }
    )
    const file = join(
      import.meta.dirname,
      `../../../standalone/webapp/tests/fixtures/${fixture}.json`
    )
    return importDiagram(JSON.parse(readFileSync(file, "utf8")))
  }
  const paths = async (model: UMLModel) => {
    const { svg } = await ApollonEditor.exportModelAsSvg(model, {
      headless: true,
    })
    const doc = new DOMParser().parseFromString(svg, "image/svg+xml")
    return Array.from(doc.querySelectorAll(".react-flow__edge-path"), (p) =>
      p.getAttribute("d")
    )
  }

  // React Flow resolves an empty handle to the first one a node mounts. Straight
  // connectors show the exact side. Server models without the field use defaults.
  it.each([
    ["", "top-left", "top-left"],
    [null, "right", "left"],
    [undefined, "right", "left"],
  ])("resolves a handle of %j to %s and %s", async (handle, source, target) => {
    const model = load("use-case-diagram")
    const connect = (sourceHandle: unknown, targetHandle: unknown) =>
      ({
        ...model,
        edges: model.edges.map((e) => ({ ...e, sourceHandle, targetHandle })),
      }) as UMLModel
    const named = await paths(connect(source, target))
    expect(named).toHaveLength(model.edges.length)
    expect(await paths(connect(handle, handle))).toEqual(named)
  })

  it("places the handles of an input or output on its slanted outline", () => {
    const model = load()
    const [a, b] = model.nodes
    const io = { ...a, type: "flowchartInputOutput", width: 155, height: 75 }
    const ends = ["left", "right", "top", "bottom"]
    const { nodes } = withHeadlessHandles({
      ...model,
      nodes: [io, b] as UMLModel["nodes"],
      edges: ends.map((sourceHandle) => ({
        ...model.edges[0],
        source: a.id,
        target: b.id,
        sourceHandle,
      })),
    })
    const center = (id: string) => {
      const h = nodes[0].handles.find((handle) => handle.id === id)!
      return [h.x + h.width! / 2, h.y + h.height! / 2]
    }
    expect(ends.map(center)).toEqual([
      [10, 37.5],
      [145, 37.5],
      [77.5, 0],
      [77.5, 75],
    ])
  })

  it("resolves an empty handle to the first supplied measurement", () => {
    const model = load()
    const [edge] = model.edges
    const handle = (id: string, type: "source" | "target") => ({
      id,
      type,
      position: Position.Bottom,
      x: 0,
      y: 0,
    })
    const nodes = model.nodes.map((node) => ({
      ...node,
      handles: [handle("bottom", "source"), handle("left", "target")],
    }))
    const { edges } = withHeadlessHandles({
      ...model,
      nodes,
      edges: [{ ...edge, sourceHandle: "", targetHandle: "" }],
    })
    expect(edges[0]).toMatchObject({
      sourceHandle: "bottom",
      targetHandle: "left",
    })
  })

  // The editor cannot draw these either. Its own export omits them.
  it("exports the rest of a diagram with a connector to a deleted node", async () => {
    const model = load()
    const all = model.edges.length
    model.edges[0].target = "deleted"
    model.edges[1].source = "deleted"
    expect(await paths(model)).toHaveLength(all - 2)
  })

  it("exports the nodes if no connector can be drawn", async () => {
    const model = load()
    for (const edge of model.edges) edge.target = "deleted"
    expect(await paths(model)).toEqual([])
  })

  it("leaves out a hidden connector", async () => {
    const model = load()
    const all = model.edges.length
    Object.assign(model.edges[0], { hidden: true })
    expect(await paths(model)).toHaveLength(all - 1)
  })

  // React Flow draws no connector to a hidden node.
  it.each(["source", "target"] as const)(
    "leaves out a connector whose %s is hidden",
    async (end) => {
      const model = load()
      const id = model.edges[0][end]
      const visible = model.edges.filter(
        (edge) => edge.source !== id && edge.target !== id
      )
      Object.assign(model.nodes.find((node) => node.id === id)!, {
        hidden: true,
      })
      expect(await paths(model)).toHaveLength(visible.length)
    }
  )

  // A caller can measure a node with a single handle that has no name.
  it.each([
    ["source", ""],
    ["source", undefined],
    ["target", ""],
    ["target", undefined],
  ] as const)(
    "keeps the position of a supplied %s handle with the ID %j",
    async (type, id) => {
      const model = load("use-case-diagram")
      const [edge] = model.edges
      const handle = { id, type, position: Position.Top, width: 8, height: 8 }
      const nodes = model.nodes.map((node) => ({
        ...node,
        position: node.id === edge.source ? { x: 0, y: 0 } : { x: 500, y: 0 },
        parentId: undefined,
        handles: [{ ...handle, x: 33, y: 46 }],
      }))
      // A named connector at the same nodes must not take the first place.
      const named = {
        ...edge,
        id: "named",
        sourceHandle: "right",
        targetHandle: "left",
      }
      const [path] = await paths({
        ...model,
        nodes,
        edges: [{ ...edge, sourceHandle: "", targetHandle: "" }, named],
      })
      // The middle of the box, and 3px below its top edge like at any other
      // handle. A generated top handle starts at -4 and its connector at -1.
      expect(path).toBe("M 37,49 L 537,49")
    }
  )

  it("accepts a connector of an unknown type that was drawn", async () => {
    const model = load()
    const all = model.edges.length
    Object.assign(model.edges[0], { type: "SfcTransition" })
    expect(await paths(model)).toHaveLength(all)
  })

  it("rejects an unknown handle with a stable error code", async () => {
    const model = load()
    model.edges[0].targetHandle = "unknown-side"
    await expect(paths(model)).rejects.toMatchObject({
      code: "UNRESOLVED_CONNECTOR",
      message: `Could not render connector "${model.edges[0].id}"`,
    })
  })
})
