import { useEffect } from "react"
import { useDiagramStore } from "@/store/context"

/** Keep the graph's height aligned with a node whose rows own its vertical size. */
export function useIntrinsicNodeHeight(
  id: string,
  height: number | undefined,
  intrinsicHeight: number,
  persist: boolean
) {
  const setNodes = useDiagramStore((state) => state.setNodes)

  useEffect(() => {
    if (!height || height === intrinsicHeight) return

    setNodes(
      (nodes) =>
        nodes.map((node) =>
          node.id === id
            ? {
                ...node,
                height: intrinsicHeight,
                measured: { ...node.measured, height: intrinsicHeight },
              }
            : node
        ),
      // An oversized stored height is stale geometry on a locked axis. Correct
      // the canvas without manufacturing a user edit or overwriting undo/redo.
      // Keep the existing persistence behaviour for content growth.
      { persist: persist && height < intrinsicHeight }
    )
  }, [height, id, intrinsicHeight, persist, setNodes])
}
