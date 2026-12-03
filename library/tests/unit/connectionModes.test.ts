import { describe, it, expect } from "vitest"
import { Position, type Rect, type XYPosition } from "@xyflow/react"
import {
  getConnectionMode,
  getEdgeAnchorFromPoint,
  getEdgeAnchorPoint,
} from "@/utils/connectionModes"

import { ColorDescriptionConfig, dropElementConfigs } from "@/constants"
import { tryFindStraightPath } from "@/edges/Connection"
import { diagramEdgeTypes } from "@/edges/types"
import { diagramNodeTypes } from "@/nodes/types"
import { getDefaultEdgeType } from "@/utils/edgeUtils"
import { getNodeConnectionRect } from "@/utils/geometry/nodeGeometry"
import type { UMLDiagramType } from "@/types"

// center (180, 150), rx 80, ry 50
const rect: Rect = { x: 100, y: 100, width: 160, height: 100 }
const cx = rect.x + rect.width / 2
const cy = rect.y + rect.height / 2

const onEllipse = (p: XYPosition) =>
  ((p.x - cx) / (rect.width / 2)) ** 2 + ((p.y - cy) / (rect.height / 2)) ** 2

describe("getConnectionMode", () => {
  it("defaults box shapes (and unknowns) to freeform-rect", () => {
    expect(getConnectionMode("class")).toBe("freeform-rect")
    expect(getConnectionMode("bpmnTask")).toBe("freeform-rect")
    expect(getConnectionMode(undefined)).toBe("freeform-rect")
    expect(getConnectionMode("")).toBe("freeform-rect")
  })

  it("classifies each non-rect shape by its real geometry", () => {
    expect(getConnectionMode("useCase")).toBe("ellipse") // the one full-handle oval
    expect(getConnectionMode("bpmnStartEvent")).toBe("four-center") // circle, 4 handles
    expect(getConnectionMode("petriNetPlace")).toBe("four-center") // circle, 4 handles
    expect(getConnectionMode("flowchartDecision")).toBe("four-center")
    expect(getConnectionMode("bpmnGateway")).toBe("four-center")
    expect(getConnectionMode("componentInterface")).toBe("four-center")
    expect(getConnectionMode("deploymentInterface")).toBe("four-center")
    expect(getConnectionMode("package")).toBe("package")
    expect(getConnectionMode("activitySwimlane")).toBe("none")
    expect(getConnectionMode("bpmnAnnotation")).toBe("none")
  })

  it("gives every FOUR_WAY-handle node exactly four points (mode matches handles)", () => {
    for (const t of [
      "activityInitialNode",
      "activityFinalNode",
      "bpmnStartEvent",
      "petriNetPlace",
      "petriNetTransition",
      "componentInterface",
      "sfcTransitionBranch",
    ]) {
      expect(getConnectionMode(t)).toBe("four-center")
    }
  })
})

describe("package mode", () => {
  it("connects to the main body below the raised notation tab", () => {
    const top = getEdgeAnchorPoint("package", rect, {
      side: Position.Top,
      ratio: 0.5,
    })
    const rightTop = getEdgeAnchorPoint("package", rect, {
      side: Position.Right,
      ratio: 0,
    })
    const rightBottom = getEdgeAnchorPoint("package", rect, {
      side: Position.Right,
      ratio: 1,
    })

    expect(top).toEqual({
      point: { x: cx, y: rect.y + 10 },
      position: Position.Top,
    })
    expect(rightTop.point.y).toBe(rect.y + 10)
    expect(rightBottom.point.y).toBe(rect.y + rect.height)
  })

  it("stores freeform ratios against the main body, not the tab bounds", () => {
    const anchor = getEdgeAnchorFromPoint(
      "package",
      { x: cx, y: rect.y },
      rect
    )!

    expect(anchor).toEqual({ side: Position.Top, ratio: 0.5 })
    expect(getEdgeAnchorPoint("package", rect, anchor).point).toEqual({
      x: cx,
      y: rect.y + 10,
    })
  })
})

describe("ellipse mode", () => {
  it("projects a bbox-corner drop onto the oval curve, in the aimed quadrant", () => {
    const anchor = getEdgeAnchorFromPoint(
      "useCase",
      { x: rect.x + rect.width, y: rect.y }, // top-right bbox corner
      rect
    )!
    const { point } = getEdgeAnchorPoint("useCase", rect, anchor)
    expect(onEllipse(point)).toBeCloseTo(1, 1) // on the curve, not the corner
    expect(point.x).toBeGreaterThan(cx) // top-right quadrant, near the aim
    expect(point.y).toBeLessThan(cy)
  })

  it("keeps a side-midpoint drop at the midpoint (curve meets the box there)", () => {
    const anchor = getEdgeAnchorFromPoint(
      "useCase",
      { x: cx, y: rect.y },
      rect
    )!
    const { point } = getEdgeAnchorPoint("useCase", rect, anchor)
    expect(point.x).toBeCloseTo(cx, 0)
    expect(point.y).toBeCloseTo(rect.y, 0)
  })
})

describe("parallelogram mode", () => {
  // 20px slant: left edge runs x+20 (top) → x (bottom); right edge x+w (top) →
  // x+w-20 (bottom). rect here is 160 wide, 100 tall, top-left (100,100).
  it("shears a left-side anchor onto the slanted edge (top vs bottom differ)", () => {
    const io = "flowchartInputOutput"
    const top = getEdgeAnchorPoint(io, rect, { side: Position.Left, ratio: 0 })
    const bottom = getEdgeAnchorPoint(io, rect, {
      side: Position.Left,
      ratio: 1,
    })
    expect(top.point.x).toBeCloseTo(rect.x + 20, 5) // inset at the top
    expect(bottom.point.x).toBeCloseTo(rect.x, 5) // flush at the bottom
  })

  it("shears the right side the opposite way", () => {
    const io = "flowchartInputOutput"
    const top = getEdgeAnchorPoint(io, rect, { side: Position.Right, ratio: 0 })
    const bottom = getEdgeAnchorPoint(io, rect, {
      side: Position.Right,
      ratio: 1,
    })
    expect(top.point.x).toBeCloseTo(rect.x + rect.width, 5) // flush at the top
    expect(bottom.point.x).toBeCloseTo(rect.x + rect.width - 20, 5) // inset below
  })

  it("stays continuous (a mid-height drop is not snapped to a fixed point)", () => {
    const io = "flowchartInputOutput"
    const a = getEdgeAnchorFromPoint(io, { x: rect.x, y: rect.y + 20 }, rect)!
    const b = getEdgeAnchorFromPoint(io, { x: rect.x, y: rect.y + 70 }, rect)!
    expect(getEdgeAnchorPoint(io, rect, a).point.y).not.toBeCloseTo(
      getEdgeAnchorPoint(io, rect, b).point.y,
      1
    )
  })
})

describe("four-center mode", () => {
  it("snaps to the nearest side midpoint", () => {
    const anchor = getEdgeAnchorFromPoint(
      "flowchartDecision",
      { x: rect.x + rect.width, y: cy - 10 }, // near the right vertex
      rect
    )!
    const resolved = getEdgeAnchorPoint("flowchartDecision", rect, anchor)
    expect(resolved.position).toBe(Position.Right)
    expect(resolved.point).toEqual({ x: rect.x + rect.width, y: cy })
  })
})

describe("four-center interface", () => {
  it("snaps an interface drop to a side midpoint (N/E/S/W), like its handles", () => {
    const anchor = getEdgeAnchorFromPoint(
      "componentInterface",
      { x: rect.x + 4, y: cy + 4 }, // near the left edge
      rect
    )!
    const resolved = getEdgeAnchorPoint("componentInterface", rect, anchor)
    expect(resolved.position).toBe(Position.Left)
    expect(resolved.point).toEqual({ x: rect.x, y: cy })
  })
})

describe("none mode", () => {
  it("is not a connection target", () => {
    const at = { x: rect.x, y: rect.y }
    expect(getEdgeAnchorFromPoint("activitySwimlane", at, rect)).toBeNull()
    expect(getEdgeAnchorFromPoint("colorDescription", at, rect)).toBeNull()
    expect(getEdgeAnchorFromPoint("titleAndDesctiption", at, rect)).toBeNull()
    expect(getEdgeAnchorFromPoint("bpmnAnnotation", at, rect)).toBeNull()
  })
})

describe("registered diagram connection surfaces", () => {
  const cases = Object.entries(dropElementConfigs).map(
    ([diagram, palette]) => ({
      diagram,
      nodes: [
        ...new Map(
          [...palette, ColorDescriptionConfig].map((node) => [node.type, node])
        ).values(),
      ],
    })
  )

  it("accounts for the mounted legacy title block outside the palettes", () => {
    const paletteTypes = new Set<string>(
      cases.flatMap(({ nodes }) => nodes.map(({ type }) => type))
    )
    expect(
      Object.keys(diagramNodeTypes).filter((type) => !paletteTypes.has(type))
    ).toEqual(["titleAndDesctiption"])
    expect(
      getEdgeAnchorFromPoint("titleAndDesctiption", { x: cx, y: cy }, rect)
    ).toBeNull()
  })

  it.each(cases)(
    "$diagram exposes valid facing ports for every ordered connectable pair",
    ({ diagram, nodes }) => {
      expect(
        diagramEdgeTypes[getDefaultEdgeType(diagram as UMLDiagramType)]
      ).toBeDefined()
      for (const source of nodes) {
        for (const target of nodes) {
          const dims = (node: typeof source) => ({
            width: node.dropWidth ?? node.width,
            height: node.dropHeight ?? node.height,
          })
          const sourceRect = { ...dims(source), x: 500, y: 500 }
          for (const [sourceSide, targetSide] of [
            [Position.Right, Position.Left],
            [Position.Bottom, Position.Top],
          ] as const) {
            const targetSize = dims(target)
            const axis = sourceSide === Position.Right ? "y" : "x"
            const size = axis === "y" ? "height" : "width"
            const targetRect = { ...targetSize, x: 1500, y: 1500 }
            // Align the centres of the actual connection rectangles (the UML
            // package's raised tab is outside its connection rectangle).
            const from = getNodeConnectionRect(source.type, sourceRect)
            const to = getNodeConnectionRect(target.type, targetRect)
            targetRect[axis] +=
              from[axis] + from[size] / 2 - to[axis] - to[size] / 2
            const a = getEdgeAnchorPoint(source.type, sourceRect, {
              side: sourceSide,
              ratio: 0.5,
            }).point
            const b = getEdgeAnchorPoint(target.type, targetRect, {
              side: targetSide,
              ratio: 0.5,
            }).point
            const sourceDrop = getEdgeAnchorFromPoint(
              source.type,
              a,
              sourceRect
            )
            const targetDrop = getEdgeAnchorFromPoint(
              target.type,
              b,
              targetRect
            )
            // BPMN annotations have native start handles and no incoming
            // connection surface. The other non-targets have no start handles.
            const annotationSource = source.type === "bpmnAnnotation"
            if (getConnectionMode(target.type) === "none") {
              expect(targetDrop).toBeNull()
              continue
            }
            if (
              !annotationSource &&
              getConnectionMode(source.type) === "none"
            ) {
              expect(sourceDrop).toBeNull()
              continue
            }
            if (!annotationSource)
              expect(sourceDrop?.side, source.type).toBe(sourceSide)
            expect(targetDrop?.side, target.type).toBe(targetSide)
            expect(
              tryFindStraightPath(
                { ...sourceRect, position: sourceRect, direction: sourceSide },
                { ...targetRect, position: targetRect, direction: targetSide },
                0,
                { sourceX: a.x, sourceY: a.y, targetX: b.x, targetY: b.y }
              ),
              `${source.type} → ${target.type} (${sourceSide})`
            ).toEqual([a, b])
          }
        }
      }
    }
  )
})
