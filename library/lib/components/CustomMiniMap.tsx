import {
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
} from "react"
import {
  Panel,
  useStore,
  useStoreApi,
  type PanelPosition,
  type ReactFlowState,
} from "@xyflow/react"
import {
  getBoundsOfRects,
  getInternalNodesBounds,
  nodeHasDimensions,
  XYMinimap,
} from "@xyflow/system"
import { useShallow } from "zustand/shallow"
import {
  ArrowDownLeft,
  ArrowDownRight,
  ArrowUpLeft,
  ArrowUpRight,
  Map,
} from "lucide-react"
import { pointsToSvgPath } from "@/edges/Connection"
import { useLabels } from "@/i18n/useLabels"
import { useEdgeGeometryStore } from "@/store/context"
import {
  registryRouteBounds,
  type GeometryRect,
} from "@/utils/geometry/edgeGeometrySubscriptions"
import {
  ClassSVG,
  PackageSVG,
  ActivitySVG,
  ActivitySwimlaneSVG,
  ActivityInitialNodeSVG,
  ActivityFinalNodeSVG,
  ActivityActionNodeSVG,
  ActivityObjectNodeSVG,
  ActivityMergeNodeSVG,
  ActivityForkNodeSVG,
  ActivityForkNodeHorizontalSVG,
  UseCaseNodeSVG,
  UseCaseSystemNodeSVG,
  UseCaseActorNodeSVG,
  ComponentInterfaceNodeSVG,
  ComponentSubsystemNodeSVG,
  ComponentNodeSVG,
  DeploymentNodeSVG,
  DeploymentComponentSVG,
  DeploymentArtifactSVG,
  DeploymentInterfaceSVG,
  SfcStartNodeSVG,
  SfcStepNodeSVG,
  SfcActionTableNodeSVG,
  SfcJumpNodeSVG,
  SfcTransitionBranchNodeSVG,
  FlowchartTerminalNodeSVG,
  FlowchartProcessNodeSVG,
  FlowchartDecisionNodeSVG,
  FlowchartInputOutputNodeSVG,
  FlowchartFunctionCallNodeSVG,
  SyntaxTreeTerminalNodeSVG,
  SyntaxTreeNonterminalNodeSVG,
  ObjectNameSVG,
  CommunicationObjectNameSVG,
  PetriNetPlaceSVG,
  PetriNetTransitionSVG,
  BPMNTaskNodeSVG,
  BPMNEventNodeSVG,
  BPMNGatewayNodeSVG,
  BPMNSubprocessNodeSVG,
  BPMNAnnotationNodeSVG,
  BPMNDataObjectNodeSVG,
  BPMNDataStoreNodeSVG,
  BPMNPoolNodeSVG,
  BPMNGroupNodeSVG,
  ReachabilityGraphMarkingSVG,
} from "./svgs"
import { DiagramNodeType } from "@/typings"
import {
  BPMNEventProps,
  BPMNGatewayProps,
  BPMNSubprocessProps,
  BPMNTaskProps,
  ClassNodeProps,
  CommunicationObjectNodeProps,
  ComponentNodeProps,
  ComponentSubsystemNodeProps,
  DefaultNodeProps,
  ActivitySwimlaneProps,
  DeploymentComponentProps,
  DeploymentNodeProps,
  ObjectNodeProps,
  PetriNetPlaceProps,
  ReachabilityGraphMarkingProps,
  SfcActionTableProps,
  SfcTransitionBranchNodeProps,
} from "@/types/nodes/NodeProps"

export interface CustomMiniMapProps {
  /** Corner the minimap and its toggle anchor to. Default `"bottom-right"`. */
  position?: PanelPosition
  /** Drag the minimap to pan the diagram. Default `true`. */
  pannable?: boolean
  /** Scroll over the minimap to zoom the diagram. Default `true`. */
  zoomable?: boolean
  /** Render inside Apollon's overlay grid instead of a React Flow Panel slot. */
  managed?: boolean
}

// The collapse affordance points toward the corner the minimap tucks into, so it
// stays intuitive at every position (a top-left minimap collapses up-left, not
// down-right). Center positions bias to the nearest vertical edge's right.
const COLLAPSE_ARROW: Partial<Record<PanelPosition, typeof ArrowDownRight>> = {
  "top-left": ArrowUpLeft,
  "top-center": ArrowUpRight,
  "top-right": ArrowUpRight,
  "bottom-left": ArrowDownLeft,
  "bottom-center": ArrowDownRight,
  "bottom-right": ArrowDownRight,
}

// Below this canvas width the expanded minimap can't share the bottom edge with
// the zoom cluster without overlapping (a ~250px zoom + ~200px minimap don't fit),
// so the minimap stays collapsed to its toggle — the standard small-screen
// behaviour (tldraw/Figma hide or collapse the minimap on narrow viewports). The
// collapsed toggle is tiny and never collides.
const MINIMAP_EXPAND_MIN_WIDTH = 640
const MAP_WIDTH = 200
const MAP_HEIGHT = 150
const MAP_PADDING = 6

export const CustomMiniMap = ({
  position = "bottom-right",
  pannable = true,
  zoomable = true,
  managed = false,
}: CustomMiniMapProps = {}) => {
  const [minimapCollapsed, setMinimapCollapsed] = useState(true)
  const t = useLabels()
  const CollapseArrow = COLLAPSE_ARROW[position] ?? ArrowDownRight
  const canvasWidth = useStore((s) => s.width)
  const tooNarrowToExpand =
    canvasWidth > 0 && canvasWidth < MINIMAP_EXPAND_MIN_WIDTH

  const panelPositionClasses = position.replace("-", " ")
  const managedCollapseStyle = useMemo<CSSProperties>(() => {
    const [vertical, horizontal] = position.split("-") as [
      "top" | "bottom",
      "left" | "center" | "right",
    ]
    return {
      position: "absolute",
      [vertical]: 0,
      ...(horizontal === "left" ? { left: 0 } : { right: 0 }),
    }
  }, [position])

  if (minimapCollapsed || tooNarrowToExpand) {
    const content = (
      <button
        type="button"
        className="apollon-chrome-iconbtn"
        aria-label={t.showMinimap}
        title={t.showMinimapHint}
        onClick={() => setMinimapCollapsed(false)}
      >
        <Map width={18} height={18} aria-hidden="true" />
      </button>
    )

    return managed ? (
      <div
        className={`react-flow__panel ${panelPositionClasses} apollon-mm-panel`}
      >
        {content}
      </div>
    ) : (
      <Panel position={position}>{content}</Panel>
    )
  }

  // Expanded: the minimap renders as its own glass card (a React Flow Panel), and
  // the collapse arrow is a SIBLING Panel at the same corner that is IDENTICAL to
  // the collapsed open button (same glass panel + .apollon-chrome-iconbtn) — so
  // toggling reads as one control and the cursor never moves.
  const map = (
    <ExpandedMiniMap
      zoomable={zoomable}
      pannable={pannable}
      position={position}
      ariaLabel={t.miniMap}
      managed={managed}
    />
  )
  const collapse = (
    <button
      type="button"
      className="apollon-chrome-iconbtn"
      aria-label={t.hideMinimap}
      title={t.hideMinimap}
      onClick={() => setMinimapCollapsed(true)}
    >
      <CollapseArrow width={18} height={18} aria-hidden="true" />
    </button>
  )

  return managed ? (
    <div className="apollon-mm-shell">
      {map}
      <div
        className={`react-flow__panel ${panelPositionClasses} apollon-mm-panel apollon-mm-collapse`}
        style={managedCollapseStyle}
      >
        {collapse}
      </div>
    </div>
  ) : (
    <>
      {map}
      <Panel position={position}>{collapse}</Panel>
    </>
  )
}

function selectMapBounds({
  transform,
  width,
  height,
  nodeLookup,
}: ReactFlowState) {
  const [tx, ty, zoom] = transform
  const viewportX = -tx / zoom
  const viewportY = -ty / zoom
  const viewportWidth = width / zoom
  const viewportHeight = height / zoom
  const viewport = {
    x: viewportX,
    y: viewportY,
    width: viewportWidth,
    height: viewportHeight,
  }
  const bounds = nodeLookup.size
    ? getBoundsOfRects(
        getInternalNodesBounds(nodeLookup, { filter: (node) => !node.hidden }),
        viewport
      )
    : viewport
  return { ...bounds, viewportX, viewportY, viewportWidth, viewportHeight }
}

function ExpandedMiniMap({
  position,
  pannable,
  zoomable,
  managed,
  ariaLabel,
}: Required<CustomMiniMapProps> & { ariaLabel: string }) {
  const titleId = useId()
  const svgRef = useRef<SVGSVGElement>(null)
  const store = useStoreApi()
  const { panZoom, translateExtent, width, height } = useStore(
    useShallow((s) => ({
      panZoom: s.panZoom,
      translateExtent: s.translateExtent,
      width: s.width,
      height: s.height,
    }))
  )
  const canvasBounds = useStore(useShallow(selectMapBounds))
  const edgeIds = useStore(
    useShallow(({ edges, nodeLookup }) =>
      edges.flatMap(({ id, hidden, source, target }) => {
        const from = nodeLookup.get(source)
        const to = nodeLookup.get(target)
        return !hidden && from && !from.hidden && to && !to.hidden ? [id] : []
      })
    )
  )
  const edgeBounds = useEdgeGeometryStore(
    useShallow(({ previewById, geometryById }) =>
      edgeIds.reduce<GeometryRect | null>((bounds, id) => {
        const points = previewById[id] ?? geometryById[id]
        if (!points || points.length < 2) return bounds
        const route = registryRouteBounds(points)
        return bounds ? getBoundsOfRects(bounds, route) : route
      }, null)
    )
  )
  const bounds = edgeBounds
    ? getBoundsOfRects(canvasBounds, edgeBounds)
    : canvasBounds
  const scale = Math.max(bounds.width / MAP_WIDTH, bounds.height / MAP_HEIGHT)
  const padding = MAP_PADDING * scale
  const viewWidth = MAP_WIDTH * scale
  const viewHeight = MAP_HEIGHT * scale
  const x = bounds.x - (viewWidth - bounds.width) / 2 - padding
  const y = bounds.y - (viewHeight - bounds.height) / 2 - padding
  const mapWidth = viewWidth + 2 * padding
  const mapHeight = viewHeight + 2 * padding
  const scaleRef = useRef(scale)
  useLayoutEffect(() => {
    scaleRef.current = scale
  }, [scale])

  // React Flow 12's MiniMap exposes a node slot only. Use its interaction
  // controller with one SVG so the nodes, routes and mask share a viewBox.
  useEffect(() => {
    if (!svgRef.current || !panZoom) return
    const minimap = XYMinimap({
      domNode: svgRef.current,
      panZoom,
      getTransform: () => store.getState().transform,
      getViewScale: () => scaleRef.current,
    })
    minimap.update({ translateExtent, width, height, pannable, zoomable })
    return () => minimap.destroy()
  }, [store, panZoom, translateExtent, width, height, pannable, zoomable])

  const { viewportX, viewportY, viewportWidth, viewportHeight } = canvasBounds
  return (
    <Panel
      position={position}
      className={`react-flow__minimap apollon-minimap${managed ? " apollon-mm" : ""}`}
      style={
        {
          "--xy-minimap-background-color-props": "transparent",
        } as CSSProperties
      }
      data-testid="rf__minimap"
    >
      <svg
        ref={svgRef}
        width={MAP_WIDTH}
        height={MAP_HEIGHT}
        viewBox={`${x} ${y} ${mapWidth} ${mapHeight}`}
        className="react-flow__minimap-svg"
        role="img"
        aria-labelledby={titleId}
      >
        <title id={titleId}>{ariaLabel}</title>
        <MiniMapNodes />
        <MiniMapEdges ids={edgeIds} />
        <path
          className="react-flow__minimap-mask"
          d={`M${x - padding},${y - padding}h${mapWidth + 2 * padding}v${mapHeight + 2 * padding}h${-mapWidth - 2 * padding}z
             M${viewportX},${viewportY}h${viewportWidth}v${viewportHeight}h${-viewportWidth}z`}
          fillRule="evenodd"
          pointerEvents="none"
        />
      </svg>
    </Panel>
  )
}

function MiniMapNodes() {
  const ids = useStore(useShallow((s) => s.nodes.map(({ id }) => id)))
  return ids.map((id) => <MiniMapNode key={id} id={id} />)
}

function MiniMapEdges({ ids }: { ids: readonly string[] }) {
  // Relationships must also be visible inside filled containers such as packages.
  return (
    <g
      fill="none"
      stroke="var(--xy-edge-stroke, #000)"
      pointerEvents="none"
      aria-hidden="true"
    >
      {ids.map((id) => (
        <MiniMapEdge key={id} id={id} />
      ))}
    </g>
  )
}

function MiniMapEdge({ id }: { id: string }) {
  const points = useEdgeGeometryStore(
    (s) => s.previewById[id] ?? s.geometryById[id]
  )
  if (!points || points.length < 2) return null

  return (
    <path
      className="apollon-minimap-edge"
      data-edge-id={id}
      d={pointsToSvgPath(points)}
      vectorEffect="non-scaling-stroke"
    />
  )
}

function MiniMapNode({ id }: { id: string }) {
  const { nodeInfo, x, y } = useStore(
    useShallow((s) => {
      const node = s.nodeLookup.get(id)
      const position = node?.internals.positionAbsolute
      return {
        nodeInfo: node?.internals.userNode,
        x: position?.x,
        y: position?.y,
      }
    })
  )
  if (!nodeInfo || nodeInfo.hidden || !nodeHasDimensions(nodeInfo)) return null

  switch (nodeInfo.type as DiagramNodeType) {
    case "class":
      return (
        <ClassSVG
          svgAttributes={{ x, y }}
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as ClassNodeProps}
        />
      )
    case "package":
      return (
        <PackageSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "objectName":
      return (
        <ObjectNameSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as ObjectNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "activity":
      return (
        <ActivitySVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          data={nodeInfo.data as DefaultNodeProps}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
        />
      )
    case "activitySwimlane":
      return (
        <ActivitySwimlaneSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          data={nodeInfo.data as ActivitySwimlaneProps}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
        />
      )
    case "activityInitialNode":
      return (
        <ActivityInitialNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
        />
      )
    case "activityFinalNode":
      return (
        <ActivityFinalNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
        />
      )
    case "activityActionNode":
      return (
        <ActivityActionNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          data={nodeInfo.data as DefaultNodeProps}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
        />
      )
    case "activityObjectNode":
      return (
        <ActivityObjectNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          data={nodeInfo.data as DefaultNodeProps}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
        />
      )
    case "activityMergeNode":
      return (
        <ActivityMergeNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "activityForkNode":
      return (
        <ActivityForkNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
          data={nodeInfo.data as DefaultNodeProps}
        />
      )
    case "activityForkNodeHorizontal":
      return (
        <ActivityForkNodeHorizontalSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
          data={nodeInfo.data as DefaultNodeProps}
        />
      )
    case "useCase":
      return (
        <UseCaseNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "useCaseActor":
      return (
        <UseCaseActorNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "useCaseSystem":
      return (
        <UseCaseSystemNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )

    case "component":
      return (
        <ComponentNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as ComponentNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "componentSubsystem":
      return (
        <ComponentSubsystemNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as ComponentSubsystemNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "componentInterface":
      return (
        <ComponentInterfaceNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "deploymentNode":
      return (
        <DeploymentNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
          data={nodeInfo.data as DeploymentNodeProps}
        />
      )
    case "deploymentComponent":
      return (
        <DeploymentComponentSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
          data={nodeInfo.data as DeploymentComponentProps}
        />
      )
    case "deploymentArtifact":
      return (
        <DeploymentArtifactSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
          data={nodeInfo.data as DefaultNodeProps}
        />
      )
    case "deploymentInterface":
      return (
        <DeploymentInterfaceSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "sfcStart":
      return (
        <SfcStartNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "sfcStep":
      return (
        <SfcStepNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "sfcActionTable":
      return (
        <SfcActionTableNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as SfcActionTableProps}
          svgAttributes={{ x, y }}
        />
      )
    case "sfcTransitionBranch":
      return (
        <SfcTransitionBranchNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as SfcTransitionBranchNodeProps}
          svgAttributes={{ x, y }}
        />
      )

    case "sfcJump":
      return (
        <SfcJumpNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )

    case "flowchartTerminal":
      return (
        <FlowchartTerminalNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "flowchartProcess":
      return (
        <FlowchartProcessNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "flowchartDecision":
      return (
        <FlowchartDecisionNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "flowchartInputOutput":
      return (
        <FlowchartInputOutputNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "flowchartFunctionCall":
      return (
        <FlowchartFunctionCallNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "syntaxTreeNonterminal":
      return (
        <SyntaxTreeNonterminalNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "syntaxTreeTerminal":
      return (
        <SyntaxTreeTerminalNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "communicationObjectName":
      return (
        <CommunicationObjectNameSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
          data={nodeInfo.data as CommunicationObjectNodeProps}
        />
      )
    case "petriNetPlace":
      return (
        <PetriNetPlaceSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
          data={nodeInfo.data as PetriNetPlaceProps}
        />
      )
    case "petriNetTransition":
      return (
        <PetriNetTransitionSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
          data={nodeInfo.data as DefaultNodeProps}
        />
      )
    case "bpmnTask":
      return (
        <BPMNTaskNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as BPMNTaskProps}
          svgAttributes={{ x, y }}
        />
      )
    case "bpmnStartEvent":
      return (
        <BPMNEventNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
          variant="start"
          data={nodeInfo.data as BPMNEventProps}
        />
      )
    case "bpmnIntermediateEvent":
      return (
        <BPMNEventNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
          variant="intermediate"
          data={nodeInfo.data as BPMNEventProps}
        />
      )
    case "bpmnEndEvent":
      return (
        <BPMNEventNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as BPMNEventProps}
          svgAttributes={{ x, y }}
          variant="end"
        />
      )
    case "bpmnGateway":
      return (
        <BPMNGatewayNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as BPMNGatewayProps}
          svgAttributes={{ x, y }}
        />
      )
    case "bpmnSubprocess":
      return (
        <BPMNSubprocessNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as BPMNSubprocessProps}
          svgAttributes={{ x, y }}
        />
      )
    case "bpmnTransaction":
      return (
        <BPMNSubprocessNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as BPMNSubprocessProps}
          svgAttributes={{ x, y }}
          variant="transaction"
        />
      )
    case "bpmnCallActivity":
      return (
        <BPMNSubprocessNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as BPMNSubprocessProps}
          svgAttributes={{ x, y }}
          variant="call"
        />
      )
    case "bpmnAnnotation":
      return (
        <BPMNAnnotationNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "bpmnDataObject":
      return (
        <BPMNDataObjectNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "bpmnDataStore":
      return (
        <BPMNDataStoreNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "bpmnPool":
      return (
        <BPMNPoolNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "bpmnGroup":
      return (
        <BPMNGroupNodeSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          data={nodeInfo.data as DefaultNodeProps}
          svgAttributes={{ x, y }}
        />
      )
    case "reachabilityGraphMarking":
      return (
        <ReachabilityGraphMarkingSVG
          width={nodeInfo.width ?? 0}
          height={nodeInfo.height ?? 0}
          id={`minimap_${id}`}
          svgAttributes={{ x, y }}
          data={nodeInfo.data as ReachabilityGraphMarkingProps}
        />
      )

    default:
      return <rect x={x} y={y} width={100} height={100} fill="gray" />
  }
}
