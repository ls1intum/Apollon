import type { ReactNode } from "react"
import { renderHook } from "@testing-library/react"
import type { Node } from "@xyflow/react"
import { expect, it } from "vitest"
import * as Y from "yjs"
import { useEdgeRoutingContext } from "@/hooks/useEdgeRoutingContext"
import { DiagramStoreContext, EdgeGeometryStoreContext } from "@/store/context"
import { createDiagramStore } from "@/store/diagramStore"
import { createEdgeGeometryStore } from "@/store/edgeGeometryStore"

it("updates the preview when unchanged bodies take different routing roles", () => {
  const diagram = createDiagramStore(new Y.Doc())
  const geometry = createEdgeGeometryStore()
  const wrapper = ({ children }: { children: ReactNode }) => (
    <DiagramStoreContext value={diagram}>
      <EdgeGeometryStoreContext value={geometry}>
        {children}
      </EdgeGeometryStoreContext>
    </DiagramStoreContext>
  )
  const nodes: Node[] = [0, 165, 330, 495, 660].map((x, i) => ({
    id: `node-${i}`,
    position: { x, y: 0 },
    width: 100,
    height: 60,
    data: {},
  }))
  const { result, rerender } = renderHook(
    ({ x }) =>
      useEdgeRoutingContext({
        nodes,
        sourceId: "node-0",
        targetId: "",
        sourcePoint: { x: 100, y: 30 },
        targetPoint: { x, y: -10 },
      }),
    { initialProps: { x: 110 }, wrapper }
  )

  const initial = result.current.obstacles
  expect(initial.map(({ outer }) => outer)).toEqual([
    undefined,
    undefined,
    undefined,
    "escape",
    "collision",
  ])

  rerender({ x: 255 })
  const moved = result.current.obstacles
  expect(moved.map(({ id }) => id)).toEqual(initial.map(({ id }) => id))
  expect(moved.map(({ outer }) => outer)).toEqual([
    undefined,
    undefined,
    undefined,
    undefined,
    "escape",
  ])

  rerender({ x: 256 })
  expect(result.current.obstacles).toBe(moved)
})
