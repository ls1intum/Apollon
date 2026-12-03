import { useMemo } from "react"
import { useShallow } from "zustand/shallow"
import { EDGES } from "@/constants"
import { useEdgeGeometryStore } from "@/store/context"
import { IPoint, pointsToSvgPath } from "../edges/Connection"
import {
  LineJumpHit,
  buildPathWithLineJumps,
  computeLineJumpsForEdge,
} from "@/utils/edgeUtils"
import {
  createDisplayedRouteEntriesSelector,
  polylineBounds,
  selectedRoutesToRecord,
} from "@/utils/geometry/edgeGeometrySubscriptions"

/** Leave node ports available for new connections at occupied endpoints. */
export function trimOverlayEndpoints(points: IPoint[], trimPx = 10): IPoint[] {
  if (points.length < 2) return points
  const trimmed = points.slice()
  const moveToward = (from: IPoint, to: IPoint): IPoint => {
    const dx = to.x - from.x
    const dy = to.y - from.y
    const length = Math.hypot(dx, dy)
    if (length === 0) return from
    const amount = Math.min(trimPx, length / 3)
    return {
      x: from.x + (dx / length) * amount,
      y: from.y + (dy / length) * amount,
    }
  }
  trimmed[0] = moveToward(points[0], points[1])
  const last = points.length - 1
  trimmed[last] = moveToward(points[last], points[last - 1])
  return trimmed
}

/**
 * Returns where this edge should bridge over the edges it crosses, using the
 * stable horizontal-hops-vertical convention (see `computeLineJumpsForEdge`).
 * Other edges come from the same displayed snapshot as `basePoints`: preview
 * when present, otherwise accepted. Keeping both sides of a crossing on one
 * snapshot prevents floating bridge arcs during both interaction and
 * settlement. Pass `enabled: false` to skip the scan.
 *
 * Shared by both `useStepPathEdge` and `useStraightPathEdge`; the only
 * difference between them is the `basePoints` they feed in.
 */
export function useEdgeLineJumps(
  id: string | undefined,
  basePoints: IPoint[],
  enabled: boolean
): LineJumpHit[] {
  const baseBounds = useMemo(() => polylineBounds(basePoints), [basePoints])
  const selectIntersectingRoutes = useMemo(
    () => createDisplayedRouteEntriesSelector(baseBounds, id),
    [baseBounds, id]
  )
  // A true segment crossing requires the two route bounding boxes to intersect.
  // Subscribe only to those possible crossers: changing a far route leaves this
  // shallow selector equal, while a route entering/leaving the bounds or changing
  // inside them still re-runs the exact line-jump computation below.
  const selectedRouteEntries = useEdgeGeometryStore(
    useShallow((state) =>
      enabled && id
        ? selectIntersectingRoutes(state.geometryById, state.previewById)
        : []
    )
  )

  return useMemo(() => {
    if (!enabled || !id) return []
    const geometryById = selectedRoutesToRecord(selectedRouteEntries)
    const geometryMap = new Map<string, IPoint[]>(Object.entries(geometryById))
    const edges = Object.keys(geometryById).map((edgeId) => ({ id: edgeId }))
    return computeLineJumpsForEdge(id, basePoints, edges, geometryMap)
  }, [enabled, id, basePoints, selectedRouteEntries])
}

/**
 * Builds the SVG path for an edge, drawing bridge arcs at the given crossings.
 * Falls back to a plain polyline when there are no jumps.
 */
export function buildEdgePath(
  points: IPoint[],
  lineJumps: LineJumpHit[],
  labelGap?: {
    segmentIndex: number
    center: IPoint
    halfSize: number
  }
): string {
  // Different "other" edges can report the same crossing; collapse duplicates
  // (by segment + whole-pixel point) so only one arc is drawn per crossing.
  const seen = new Set<string>()
  const uniqueJumps = lineJumps.filter((jump) => {
    const key = `${jump.segmentIndex}:${Math.round(jump.point.x)}:${Math.round(
      jump.point.y
    )}`
    if (seen.has(key)) return false
    seen.add(key)
    return true
  })

  if (labelGap) {
    const segmentIndex = labelGap.segmentIndex
    const start = points[segmentIndex]
    const end = points[segmentIndex + 1]
    if (start && end) {
      const dx = end.x - start.x
      const dy = end.y - start.y
      const lengthSq = dx * dx + dy * dy
      const length = Math.sqrt(lengthSq)
      if (length > 0) {
        // The visible arc midpoint can lie anywhere on this segment, including
        // close to a bend. Project the rounded label anchor back onto the segment
        // and clamp against EACH endpoint independently; `length / 2` would assume
        // the gap is segment-centred and can reverse past a nearby corner.
        const centerDistance = Math.max(
          0,
          Math.min(
            length,
            ((labelGap.center.x - start.x) * dx +
              (labelGap.center.y - start.y) * dy) /
              length
          )
        )
        const halfSize = Math.min(
          labelGap.halfSize,
          Math.max(0, centerDistance - 1),
          Math.max(0, length - centerDistance - 1)
        )
        const nx = dx / length
        const ny = dy / length
        const center = {
          x: start.x + nx * centerDistance,
          y: start.y + ny * centerDistance,
        }
        const gapStart = {
          x: center.x - nx * halfSize,
          y: center.y - ny * halfSize,
        }
        const gapEnd = {
          x: center.x + nx * halfSize,
          y: center.y + ny * halfSize,
        }
        const progress = (jump: LineJumpHit): number =>
          ((jump.point.x - start.x) * dx + (jump.point.y - start.y) * dy) /
          length
        const gapStartDistance = centerDistance - halfSize
        const gapEndDistance = centerDistance + halfSize
        const beforeJumps: LineJumpHit[] = []
        const afterJumps: LineJumpHit[] = []
        for (const jump of uniqueJumps) {
          if (jump.segmentIndex < segmentIndex) {
            beforeJumps.push(jump)
          } else if (jump.segmentIndex > segmentIndex) {
            afterJumps.push({
              ...jump,
              segmentIndex: jump.segmentIndex - segmentIndex,
            })
          } else {
            const distance = progress(jump)
            if (distance < gapStartDistance) beforeJumps.push(jump)
            else if (distance > gapEndDistance)
              afterJumps.push({ ...jump, segmentIndex: 0 })
          }
        }
        const beforePoints = [...points.slice(0, segmentIndex + 1), gapStart]
        const afterPoints = [gapEnd, ...points.slice(segmentIndex + 1)]
        return `${buildPathWithLineJumps(
          beforePoints,
          beforeJumps,
          EDGES.EDGE_LINE_JUMP_HEIGHT,
          EDGES.EDGE_LINE_JUMP_WIDTH
        )} ${buildPathWithLineJumps(
          afterPoints,
          afterJumps,
          EDGES.EDGE_LINE_JUMP_HEIGHT,
          EDGES.EDGE_LINE_JUMP_WIDTH
        )}`
      }
    }
  }

  if (uniqueJumps.length === 0) return pointsToSvgPath(points)
  return buildPathWithLineJumps(
    points,
    uniqueJumps,
    EDGES.EDGE_LINE_JUMP_HEIGHT,
    EDGES.EDGE_LINE_JUMP_WIDTH
  )
}
