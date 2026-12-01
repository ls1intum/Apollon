import { NodeProps, type Node } from "@xyflow/react"
import { usePopoverAnchor } from "@/hooks/usePopoverAnchor"
import { DefaultNodeWrapper, NodeResizer } from "@/nodes/wrappers"
import { CommunicationObjectNameSVG } from "@/components"
import { useEffect, useMemo } from "react"
import { CommunicationObjectNodeProps } from "@/types"
import { useDiagramStore } from "@/store/context"
import { useShallow } from "zustand/shallow"
import { calculateMinWidth, calculateMinHeight } from "@/utils"
import { LAYOUT } from "@/constants"
import { PopoverManager } from "@/components/popovers/PopoverManager"
import { useDiagramModifiable } from "@/hooks/useDiagramModifiable"
import { useLabelWidth } from "@/hooks/useTextMeasurement"
import { NodeToolbar } from "@/components/toolbars/NodeToolbar"

export function CommunicationObjectName({
  id,
  width,
  height,
  data,
}: NodeProps<Node<CommunicationObjectNodeProps>>) {
  const { name, attributes = [], methods = [] } = data
  const { setNodes } = useDiagramStore(
    useShallow((state) => ({
      setNodes: state.setNodes,
    }))
  )
  const isDiagramModifiable = useDiagramModifiable()
  const [anchorEl, anchorRef] = usePopoverAnchor()

  // Communication diagrams don't have stereotypes, so header height is consistent
  const headerHeight = LAYOUT.DEFAULT_HEADER_HEIGHT
  const attributeHeight = LAYOUT.DEFAULT_ATTRIBUTE_HEIGHT
  const methodHeight = LAYOUT.DEFAULT_METHOD_HEIGHT
  const padding = LAYOUT.DEFAULT_PADDING
  const font = LAYOUT.DEFAULT_FONT

  const labels = useMemo(
    () => [
      { text: name, font },
      ...attributes.map((attr: { name: string }) => ({
        text: attr.name,
        font,
      })),
      ...methods.map((method: { name: string }) => ({
        text: method.name,
        font,
      })),
    ],
    [name, attributes, methods, font]
  )
  const { maxWidth: maxTextWidth, measuredWithDiagramFont } =
    useLabelWidth(labels)

  const minWidth = useMemo(() => {
    const result = calculateMinWidth(maxTextWidth, padding)
    return result
  }, [maxTextWidth, padding])

  // Calculate minimum dimensions
  const minHeight = useMemo(
    () =>
      calculateMinHeight(
        headerHeight,
        attributes.length,
        methods.length,
        attributeHeight,
        methodHeight
      ),
    [
      headerHeight,
      attributes.length,
      methods.length,
      attributeHeight,
      methodHeight,
    ]
  )

  useEffect(() => {
    if (height && height <= minHeight) {
      setNodes(
        (prev) =>
          prev.map((node) => {
            if (node.id === id) {
              return {
                ...node,
                height: minHeight,
                measured: {
                  ...node.measured,
                  height: minHeight,
                },
              }
            }
            return node
          }),
        { persist: isDiagramModifiable }
      )
    }
  }, [minHeight, height, id, setNodes, isDiagramModifiable])

  useEffect(() => {
    // A width measured with a fallback face must not reach the diagram: the
    // node renders at least `minWidth` meanwhile, and grows for good once the
    // font has loaded.
    if (measuredWithDiagramFont && width && width <= minWidth) {
      setNodes(
        (prev) =>
          prev.map((node) => {
            if (node.id === id) {
              return {
                ...node,
                width: Math.max(width ?? 0, minWidth),
                measured: {
                  ...node.measured,
                  width: Math.max(width ?? 0, minWidth),
                },
              }
            }
            return node
          }),
        { persist: isDiagramModifiable }
      )
    }
  }, [
    id,
    setNodes,
    minWidth,
    width,
    isDiagramModifiable,
    measuredWithDiagramFont,
  ])

  const finalWidth = Math.max(width ?? 0, minWidth)

  return (
    <DefaultNodeWrapper width={width} height={height} elementId={id}>
      <NodeToolbar elementId={id} />

      <NodeResizer
        nodeId={id}
        isVisible={isDiagramModifiable}
        minWidth={minWidth}
        minHeight={minHeight}
        maxHeight={minHeight}
      />

      <div ref={anchorRef}>
        <CommunicationObjectNameSVG
          width={finalWidth}
          height={minHeight}
          data={data}
          id={id}
          showAssessmentResults={!isDiagramModifiable}
        />
      </div>
      <PopoverManager
        anchorEl={anchorEl}
        elementId={id}
        type={"communicationObjectName" as const}
      />
    </DefaultNodeWrapper>
  )
}
