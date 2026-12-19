import { describe, expect, it } from "vitest"
import { ApiError } from "../http/errors.js"
import { assertRenderableModel, RENDER_LIMITS } from "./render-limits.js"

const node = (over: Record<string, unknown> = {}) => ({
  id: "n",
  type: "class",
  position: { x: 0, y: 0 },
  width: 100,
  height: 50,
  data: {},
  ...over,
})

const rejects = (model: unknown, message: RegExp) => {
  try {
    assertRenderableModel(model)
  } catch (error) {
    expect(error).toBeInstanceOf(ApiError)
    expect((error as ApiError).status).toBe(422)
    expect((error as ApiError).message).toMatch(message)
    return
  }
  throw new Error("expected the model to be rejected")
}

describe("assertRenderableModel", () => {
  it("accepts an ordinary diagram and non-v4 shapes", () => {
    expect(() =>
      assertRenderableModel({
        nodes: [node(), node({ position: { x: 400, y: 300 } })],
        edges: [],
      })
    ).not.toThrow()
    expect(() =>
      assertRenderableModel({ elements: {}, relationships: {} })
    ).not.toThrow()
    expect(() => assertRenderableModel("x")).not.toThrow()
  })

  it("rejects too many nodes and edges", () => {
    rejects(
      {
        nodes: Array.from({ length: RENDER_LIMITS.maxNodes + 1 }, () => node()),
      },
      /nodes/
    )
    rejects(
      {
        nodes: [],
        edges: Array.from({ length: RENDER_LIMITS.maxEdges + 1 }, () => ({})),
      },
      /edges/
    )
  })

  it("rejects oversized nodes and diagrams spanning an enormous area", () => {
    rejects({ nodes: [node({ width: 1e6 })] }, /wider or taller/)
    rejects(
      { nodes: [node(), node({ position: { x: 1e6, y: 0 } })] },
      /spans more than/
    )
  })

  it("rejects over-long text and excessive nesting", () => {
    rejects(
      {
        nodes: [
          node({
            data: { name: "x".repeat(RENDER_LIMITS.maxStringLength + 1) },
          }),
        ],
      },
      /too long/
    )
    let nested: unknown = "leaf"
    for (let i = 0; i <= RENDER_LIMITS.maxDepth; i++) nested = { a: nested }
    rejects({ nodes: [node({ data: nested })] }, /nested too deeply/)
  })

  it("applies the limits to a model nested under `model` wrappers", () => {
    const tooMany = {
      version: "4.0.0",
      nodes: Array.from({ length: RENDER_LIMITS.maxNodes + 1 }, () => node()),
      edges: [],
    }
    rejects({ model: tooMany }, /nodes/)
    rejects({ model: { model: tooMany } }, /nodes/)
    rejects({ model: { model: { nodes: [node({ width: 1e6 })] } } }, /wider/)
  })

  it("applies the limits to v2/v3 elements and relationships", () => {
    const elements = Object.fromEntries(
      Array.from({ length: RENDER_LIMITS.maxNodes + 1 }, (_, i) => [
        `e${i}`,
        { bounds: { x: 0, y: 0, width: 10, height: 10 } },
      ])
    )
    rejects({ version: "3.0.0", elements, relationships: {} }, /elements/)
    rejects(
      {
        model: {
          elements: [{ bounds: { x: 0, y: 0, width: 1e6, height: 1 } }],
        },
      },
      /wider/
    )
  })

  it("rejects a very wide array without walking all of it", () => {
    const wide = new Array(2_000_000).fill(0)
    const started = performance.now()
    rejects({ nodes: [node({ data: { wide } })] }, /too many values/)
    expect(performance.now() - started).toBeLessThan(500)
  })

  it("checks every collection, not just the first one present", () => {
    const manyElements = Object.fromEntries(
      Array.from({ length: RENDER_LIMITS.maxNodes + 1 }, (_, i) => [
        `e${i}`,
        { bounds: { x: 0, y: 0, width: 10, height: 10 } },
      ])
    )
    // A harmless `nodes`/`edges` next to an oversized v3 `elements` map.
    rejects(
      {
        version: "3.0.0",
        nodes: [node()],
        edges: [],
        elements: manyElements,
        relationships: {},
      },
      /nodes|elements/
    )
    rejects(
      {
        nodes: [],
        edges: [],
        relationships: Array.from(
          { length: RENDER_LIMITS.maxEdges + 1 },
          () => ({})
        ),
      },
      /relationships/
    )
  })

  it("checks both the node and the bounds geometry of an item", () => {
    rejects(
      { nodes: [node({ bounds: { x: 0, y: 0, width: 1e6, height: 1 } })] },
      /wider/
    )
    rejects(
      {
        elements: [{ width: 1e6, bounds: { x: 0, y: 0, width: 1, height: 1 } }],
      },
      /wider/
    )
    rejects(
      { nodes: [node({ bounds: { x: 1e6, y: 0, width: 1, height: 1 } })] },
      /spans more than/
    )
  })
})
