import { NodeProps, type Node } from "@xyflow/react"
import { usePopoverAnchor } from "@/hooks/usePopoverAnchor"
import { DefaultNodeWrapper, NodeResizer } from "@/nodes/wrappers"
import { ClassSVG } from "@/components"
import { useEffect, useMemo } from "react"
import { ClassNodeProps } from "@/types"
import { useDiagramStore } from "@/store/context"
import { useShallow } from "zustand/shallow"
import { calculateMinWidth, calculateMinHeight, stereotypeLabel } from "@/utils"
import { LAYOUT } from "@/constants"
import { PopoverManager } from "@/components/popovers/PopoverManager"
import { useDiagramModifiable } from "@/hooks/useDiagramModifiable"
import { useLabelWidth } from "@/hooks/useTextMeasurement"
import { NodeToolbar } from "@/components/toolbars/NodeToolbar"

export function Class({
  id,
  width,
  height,
  data,
}: NodeProps<Node<ClassNodeProps>>) {
  const { setNodes } = useDiagramStore(
    useShallow((state) => ({
      setNodes: state.setNodes,
    }))
  )
  const { name, stereotype, isAbstract, attributes, methods } = data

  const isDiagramModifiable = useDiagramModifiable()

  const [anchorEl, anchorRef] = usePopoverAnchor()

  const showStereotype = !!stereotype
  const headerHeight = showStereotype
    ? LAYOUT.DEFAULT_HEADER_HEIGHT_WITH_STEREOTYPE
    : LAYOUT.DEFAULT_HEADER_HEIGHT

  const attributeHeight = LAYOUT.DEFAULT_ATTRIBUTE_HEIGHT
  const methodHeight = LAYOUT.DEFAULT_METHOD_HEIGHT
  const padding = LAYOUT.DEFAULT_PADDING
  const font = LAYOUT.DEFAULT_FONT
  // Italic advance widths differ from upright, so abstract text must be measured
  // italic too or the box mis-sizes (the measured==rendered invariant, fontStack.ts).
  const italicFont = `italic ${font}`

  const labels = useMemo(
    () => [
      ...(stereotype ? [{ text: stereotypeLabel(stereotype), font }] : []),
      { text: name, font: isAbstract ? italicFont : font },
      ...attributes.map((attr) => ({ text: attr.name, font })),
      ...methods.map((method) => ({
        text: method.name,
        font: method.isAbstract ? italicFont : font,
      })),
    ],
    [stereotype, name, isAbstract, attributes, methods, font, italicFont]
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
        <ClassSVG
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
        type={"class" as const}
      />
    </DefaultNodeWrapper>
  )
}
