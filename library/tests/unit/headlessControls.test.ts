import { readFileSync } from "node:fs"
import { join } from "node:path"
import { afterEach, expect, it, vi } from "vitest"
import { ApollonEditor } from "@/apollon-editor"
import { Position } from "@xyflow/react"
import { withHeadlessHandles } from "@/export/headlessHandles"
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
      nodes: [measuredNode],
      edges: [
        {
          ...model.edges[0],
          source: "actor",
          target: node.id,
          targetHandle: "left",
        },
      ],
    })
    expect(result[0].handles).toEqual([
      measured,
      { ...measured, type: type === "source" ? "target" : "source" },
    ])
    expect(handles).toEqual([measured])
  }
)
