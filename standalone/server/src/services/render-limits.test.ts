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
})
