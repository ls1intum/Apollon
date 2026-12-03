import type { ReactNode } from "react"
import { renderHook } from "@testing-library/react"
import { describe, expect, it } from "vitest"
import * as Y from "yjs"
import { useIntrinsicNodeHeight } from "@/hooks/useIntrinsicNodeHeight"
import { DiagramStoreContext, useDiagramStore } from "@/store/context"
import { createDiagramStore } from "@/store/diagramStore"
import { getNodesMap } from "@/sync/ydoc"

const node = {
  id: "class",
  type: "class",
  position: { x: 25, y: 30 },
  width: 250,
  height: 180,
  measured: { width: 250, height: 180 },
  data: {},
}

describe("useIntrinsicNodeHeight", () => {
  it("projects stale height locally and still syncs growth to a peer", () => {
    const doc = new Y.Doc()
    const peer = new Y.Doc()
    const store = createDiagramStore(doc)
    store.getState().setNodes([node])
    store.getState().setCollaborationEnabled(true)
    store.getState().initializeUndoManager()
    Y.applyUpdate(peer, Y.encodeStateAsUpdate(doc))
    doc.on("update", (update: Uint8Array) => Y.applyUpdate(peer, update))

    const { rerender, unmount } = renderHook(
      ({ intrinsic }) => {
        const height = useDiagramStore((state) => state.nodes[0].height)
        useIntrinsicNodeHeight(node.id, height, intrinsic, true)
      },
      {
        initialProps: { intrinsic: 40 },
        wrapper: ({ children }: { children: ReactNode }) => (
          <DiagramStoreContext value={store}>{children}</DiagramStoreContext>
        ),
      }
    )
    expect(store.getState().nodes[0]).toMatchObject({
      ...node,
      height: 40,
      measured: { width: 250, height: 40 },
    })
    expect(getNodesMap(peer).get(node.id)).toMatchObject(node)
    expect(store.getState().undoManager?.undoStack).toHaveLength(0)
    rerender({ intrinsic: 70 })
    expect(getNodesMap(peer).get(node.id)?.height).toBe(70)
    rerender({ intrinsic: 40 })
    expect(store.getState().nodes[0].height).toBe(40)
    expect(getNodesMap(peer).get(node.id)?.height).toBe(70)

    unmount()
    doc.destroy()
    peer.destroy()
  })

  it("corrects read-only geometry without updating the source document", () => {
    const doc = new Y.Doc()
    const store = createDiagramStore(doc)
    store.getState().setNodes([node])
    const { unmount } = renderHook(
      () => useIntrinsicNodeHeight(node.id, node.height, 40, false),
      {
        wrapper: ({ children }: { children: ReactNode }) => (
          <DiagramStoreContext value={store}>{children}</DiagramStoreContext>
        ),
      }
    )
    expect(store.getState().nodes[0]).toMatchObject({
      height: 40,
      measured: { height: 40 },
    })
    expect(getNodesMap(doc).get(node.id)).toMatchObject({
      height: 180,
      measured: { height: 180 },
    })

    unmount()
    doc.destroy()
  })
})
