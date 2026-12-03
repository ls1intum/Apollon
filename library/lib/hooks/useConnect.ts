import {
  type Edge,
  Connection,
  useReactFlow,
  OnConnectEnd,
  OnConnectStart,
  OnEdgesDelete,
} from "@xyflow/react"
import { useCallback, useRef } from "react"
import {
  generateUUID,
  getDefaultEdgeType,
  getSideHandleIdForPosition,
} from "@/utils"
import {
  dropAnchorIsAimed,
  getEdgeAnchorFromPoint,
} from "@/utils/connectionModes"
import { HandleId } from "@/nodes/wrappers"
import { useDiagramStore, useMetadataStore } from "@/store/context"
import { useFreeformDropTarget } from "./useFreeformDropTarget"
import { useShallow } from "zustand/shallow"

// Slot (0-8) of every connection handle within its side, derived from the
// HandleId enum's declaration order — the single source of truth — so adding or
// renaming a handle can't silently desync this from the real handles. Each id's
// first path segment names its side; slots increment per side in enum order
// (top-left … top-right, then right-top …). Built lazily on first use, not at
// module load: HandleId is defined in the node-wrapper module this hook is in an
// import cycle with, so it isn't initialised yet while this module's top-level
// code runs (the sibling path hooks likewise only read HandleId at call time).
let handleSlotBySideCache: Record<string, Record<string, number>> | null = null
const handleSlotBySide = (): Record<string, Record<string, number>> => {
  if (handleSlotBySideCache) return handleSlotBySideCache
  const bySide: Record<string, Record<string, number>> = {}
  const nextSlot: Record<string, number> = {}
  for (const handleId of Object.values(HandleId)) {
    const side = handleId.split("-")[0]
    bySide[side] ??= {}
    nextSlot[side] ??= 0
    bySide[side][handleId] = nextSlot[side]++
  }
  handleSlotBySideCache = bySide
  return bySide
}

const getHandleSideAndSlot = (
  handleId?: string | null
): { side: string; slot: number } | null => {
  if (!handleId) return null

  for (const [side, slots] of Object.entries(handleSlotBySide())) {
    const slot = slots[handleId]
    if (slot != null) return { side, slot }
  }

  return null
}

const isSameNodeSameHandleArea = (
  source: string | null,
  target: string | null,
  sourceHandle?: string | null,
  targetHandle?: string | null
): boolean => {
  if (!source || source !== target) return false

  const sourceHandlePosition = getHandleSideAndSlot(sourceHandle)
  const targetHandlePosition = getHandleSideAndSlot(targetHandle)

  if (!sourceHandlePosition || !targetHandlePosition) {
    return sourceHandle === targetHandle
  }

  return (
    sourceHandlePosition.side === targetHandlePosition.side &&
    Math.abs(sourceHandlePosition.slot - targetHandlePosition.slot) <= 1
  )
}

export const useConnect = () => {
  const { screenToFlowPosition } = useReactFlow()
  const resolveDropTarget = useFreeformDropTarget()
  const { setEdges, addEdge } = useDiagramStore(
    useShallow((state) => ({
      setEdges: state.setEdges,
      addEdge: state.addEdge,
    }))
  )

  const diagramType = useMetadataStore(useShallow((state) => state.diagramType))
  const { startConnectionGuidance, stopConnectionGuidance } = useMetadataStore(
    useShallow((state) => ({
      startConnectionGuidance: state.startConnectionGuidance,
      stopConnectionGuidance: state.stopConnectionGuidance,
    }))
  )
  const setPendingConnectionEdge = useMetadataStore(
    (state) => state.setPendingConnectionEdge
  )
  const setPendingConnectionId = useMetadataStore(
    (state) => state.setPendingConnectionId
  )
  /** The id minted at drag start and shared with the preview; see `onConnectStart`. */
  const pendingConnectionId = useRef<string | null>(null)

  const defaultEdgeType = getDefaultEdgeType(diagramType)

  const getDropPosition = useCallback(
    (event: MouseEvent | TouchEvent) => {
      const { clientX, clientY } =
        "changedTouches" in event ? event.changedTouches[0] : event
      // Inherit the editor's grid snapping so a new edge snaps its endpoint to
      // the grid exactly like reconnect does; screenToFlowPosition is called
      // without overriding snapToGrid.
      return screenToFlowPosition({ x: clientX, y: clientY })
    },
    [screenToFlowPosition]
  )

  const onConnectStart: OnConnectStart = (_event, params) => {
    // Mint the committed edge's id NOW, so the live preview can be routed under the
    // same identity. Sibling lanes are settled by edge id (every geometric key ties
    // between parallels), so a preview under a different id lands in a different lane
    // and the bundle re-orders on release.
    pendingConnectionId.current = generateUUID()
    setPendingConnectionId(pendingConnectionId.current)
    startConnectionGuidance(params.nodeId ?? null, params.handleId ?? null)
  }

  const onConnect = useCallback(
    (connection: Connection) => {
      // Withdraw the preview edge as the real one lands, so the solver never holds
      // both for a frame (which would fan them apart, then collapse — a flicker).
      setPendingConnectionEdge(null)
      if (
        isSameNodeSameHandleArea(
          connection.source,
          connection.target,
          connection.sourceHandle,
          connection.targetHandle
        )
      ) {
        return
      }

      const newEdge: Edge = {
        ...connection,
        // Reuse the id minted for the live preview (see onConnectStart) so a native
        // handle-drop commits into the SAME fan lane it previewed in — sibling lanes
        // are settled by edge id, so a fresh id here would re-lane parallel
        // connections on release. Falls back to a new id if the gesture had none.
        id: pendingConnectionId.current ?? generateUUID(),
        type: defaultEdgeType,
        selected: false,
      }

      addEdge(newEdge)
    },
    [addEdge, defaultEdgeType, setPendingConnectionEdge]
  )

  const onConnectEnd: OnConnectEnd = useCallback(
    (event, connectionState) => {
      try {
        const sourceNodeId = connectionState.fromNode?.id
        if (connectionState.isValid || !sourceNodeId) return
        const dropPosition = getDropPosition(event)
        const nodeOnTop = resolveDropTarget(dropPosition, sourceNodeId)
        if (!nodeOnTop) return

        const targetAnchor = getEdgeAnchorFromPoint(
          nodeOnTop.type,
          dropPosition,
          nodeOnTop.rect
        )
        if (!targetAnchor) return
        const targetHandle = getSideHandleIdForPosition(targetAnchor.side)
        const sourceHandle = connectionState.fromHandle?.id
        if (
          isSameNodeSameHandleArea(
            sourceNodeId,
            nodeOnTop.id,
            sourceHandle,
            targetHandle
          )
        )
          return

        // A node-port drag creates a new edge on a handle or on a node body.
        // Moving an existing edge is the edge endpoint handle's gesture.
        // Preserve the aim on continuous curves and slanted sides.
        setEdges((edges) =>
          edges.concat({
            id: pendingConnectionId.current ?? generateUUID(),
            source: sourceNodeId,
            target: nodeOnTop.id,
            type: defaultEdgeType,
            sourceHandle,
            targetHandle,
            data: dropAnchorIsAimed(nodeOnTop.type)
              ? { points: [], targetAnchor }
              : { points: [] },
          })
        )
      } finally {
        stopConnectionGuidance()
        // Every path out of a connection gesture — commit, cancel, invalid drop —
        // withdraws the preview edge and its id, so neither outlives the drag.
        setPendingConnectionEdge(null)
        setPendingConnectionId(null)
        pendingConnectionId.current = null
      }
    },
    [
      defaultEdgeType,
      getDropPosition,
      resolveDropTarget,
      setEdges,
      stopConnectionGuidance,
      setPendingConnectionEdge,
      setPendingConnectionId,
    ]
  )

  const onEdgesDelete: OnEdgesDelete = useCallback(() => {
    stopConnectionGuidance()
  }, [stopConnectionGuidance])

  return { onConnect, onConnectEnd, onConnectStart, onEdgesDelete }
}
