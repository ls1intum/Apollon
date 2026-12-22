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
  const load = () => {
    vi.stubGlobal(
      "DOMMatrixReadOnly",
      class {
        m22 = 1
      }
    )
    const file = join(
      import.meta.dirname,
      "../../../standalone/webapp/tests/fixtures/class-diagram.json"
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

  it.each(["", null, undefined])(
    "uses the default sides when a handle is %j",
    async (handle) => {
      const model = load()
      const named = await paths({
        ...model,
        edges: model.edges.map((edge) => ({
          ...edge,
          sourceHandle: "right",
          targetHandle: "left",
        })),
      })
      const unnamed = await paths({
        ...model,
        edges: model.edges.map((edge) => ({
          ...edge,
          sourceHandle: handle,
          targetHandle: handle,
        })) as UMLModel["edges"],
      })
      expect(named).toHaveLength(model.edges.length)
      expect(unnamed).toEqual(named)
    }
  )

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
