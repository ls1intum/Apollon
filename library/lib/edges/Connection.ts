// connection.ts
/**
 * This file provides a simplified connection path computation.
 * It calculates port positions based solely on a node's width and height.
 */

import { EDGES, INTERFACE } from "@/utils/geometry/routingConstants"
import { Position } from "@xyflow/system"
import { OPPOSITE_SIDE, isVerticalSide } from "@/utils/geometry/rectSides"

export interface IPoint {
  x: number
  y: number
}

export interface NodeBounds {
  x: number
  y: number
  width: number
  height: number
}

export function getPortsForElement(
  bounds: NodeBounds
): Record<Position, IPoint> {
  return {
    [Position.Top]: { x: bounds.width / 2, y: 0 },
    [Position.Right]: { x: bounds.width, y: bounds.height / 2 },
    [Position.Bottom]: { x: bounds.width / 2, y: bounds.height },
    [Position.Left]: { x: 0, y: bounds.height / 2 },
  }
}

export function computeOverlap(
  range1: [number, number],
  range2: [number, number]
): [number, number] | null {
  const [from1, to1] = range1
  const [from2, to2] = range2

  const largerFrom = Math.max(from1, from2)
  const smallerTo = Math.min(to1, to2)

  return largerFrom <= smallerTo ? [largerFrom, smallerTo] : null
}

export function pointsToSvgPath(points: IPoint[]): string {
  if (points.length === 0) return ""
  // Round coordinates to whole pixels for pixel-perfect rendering
  const pathCommands = [
    `M ${Math.round(points[0].x)} ${Math.round(points[0].y)}`,
  ]

  for (let i = 1; i < points.length; i++) {
    pathCommands.push(`L ${Math.round(points[i].x)} ${Math.round(points[i].y)}`)
  }
  return pathCommands.join(" ")
}
export function tryFindStraightPath(
  source: {
    position: { x: number; y: number }
    width: number
    height: number
    direction: Position
  },
  target: {
    position: { x: number; y: number }
    width: number
    height: number
    direction: Position
  },
  targetPadding: number,
  /**
   * Exact padding-adjusted path endpoints. Besides rejecting a diagonal
   * "straight" route, these keep the accepted route on the same marker contact
   * points as every orthogonal route.
   */
  endpointCoords?: {
    sourceX: number
    sourceY: number
    targetX: number
    targetY: number
  }
): IPoint[] | null {
  if (target.direction !== OPPOSITE_SIDE[source.direction]) return null

  const horizontal = isVerticalSide(source.direction)
  const forward =
    source.direction === Position.Right || source.direction === Position.Bottom

  const axis = horizontal ? "x" : "y"
  const span = horizontal ? "width" : "height"
  const start = source.position[axis] + (forward ? source[span] : 0)
  const end = target.position[axis] + (forward ? 0 : target[span])
  if (forward ? end < start : end > start) return null

  if (endpointCoords) {
    const { sourceX, sourceY, targetX, targetY } = endpointCoords
    const sourceAlong = horizontal ? sourceX : sourceY
    const targetAlong = horizontal ? targetX : targetY
    // A protruding marker can consume the whole gap even on separated boxes.
    if (forward ? targetAlong < sourceAlong : targetAlong > sourceAlong)
      return null
    // A real pair of ports is sufficient even on narrow or differently sized
    // nodes. Overlap is only needed when estimating ports from bounds alone.
    if (horizontal) {
      if (Math.abs(sourceY - targetY) > 1) return null
      const y = (sourceY + targetY) / 2
      return [
        { x: sourceX, y },
        { x: targetX, y },
      ]
    }
    if (Math.abs(sourceX - targetX) > 1) return null
    const x = (sourceX + targetX) / 2
    return [
      { x, y: sourceY },
      { x, y: targetY },
    ]
  }

  const minimumOverlap = 40
  const crossAxis = horizontal ? "y" : "x"
  const crossSpan = horizontal ? "height" : "width"
  const range = (node: typeof source): [number, number] => [
    node.position[crossAxis],
    node.position[crossAxis] +
      (horizontal
        ? Math.max(minimumOverlap, node[crossSpan])
        : node[crossSpan]),
  ]
  const overlap = computeOverlap(range(source), range(target))
  if (!overlap || overlap[1] - overlap[0] < minimumOverlap) return null

  const middle = (overlap[0] + overlap[1]) / 2
  // Keep the historical marker offset for callers estimating ports from bounds.
  const offset =
    targetPadding === EDGES.MARKER_PADDING
      ? 0
      : targetPadding === -INTERFACE.RADIUS
        ? INTERFACE.RADIUS
        : 15
  const tip = end + (forward ? -offset : offset)
  return horizontal
    ? [
        { x: start, y: middle },
        { x: tip, y: middle },
      ]
    : [
        { x: middle, y: start },
        { x: middle, y: tip },
      ]
}
