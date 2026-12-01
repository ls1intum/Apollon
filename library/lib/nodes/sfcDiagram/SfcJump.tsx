import { NodeProps, type Node } from "@xyflow/react"
import { usePopoverAnchor } from "@/hooks/usePopoverAnchor"
import { DefaultNodeWrapper } from "../wrappers"
import { useMemo, useEffect } from "react"
import { useDiagramStore } from "@/store/context"
import { useShallow } from "zustand/shallow"
import { PopoverManager } from "@/components/popovers/PopoverManager"
import { DefaultNodeProps } from "@/types"
import { SfcJumpNodeSVG } from "@/components"
import { calculateMinWidth } from "@/utils"
import { LAYOUT } from "@/constants"
import { NodeToolbar } from "@/components/toolbars/NodeToolbar"
import { useDiagramModifiable } from "@/hooks/useDiagramModifiable"
import { useLabelWidth } from "@/hooks/useTextMeasurement"

export function SfcJump({
  id,
  width,
  height,
  data,
}: NodeProps<Node<DefaultNodeProps>>) {
  const { name } = data || {}
  const [anchorEl, anchorRef] = usePopoverAnchor()
  const isDiagramModifiable = useDiagramModifiable()

  const { setNodes } = useDiagramStore(
    useShallow((state) => ({
      setNodes: state.setNodes,
    }))
  )

  const fixedHeight = 32 // Fixed height for compact appearance

  const labels = useMemo(
    () => [{ text: name || "", font: LAYOUT.DEFAULT_FONT }],
    [name]
  )
  const { maxWidth: textWidth, measuredWithDiagramFont } = useLabelWidth(labels)
  const minWidth = calculateMinWidth(textWidth + 8, LAYOUT.DEFAULT_PADDING) + 12

  // Auto-expand/shrink width when text changes. Only a width measured with
  // the diagram font may reach the diagram, so wait until it has loaded.
  useEffect(() => {
    if (
      measuredWithDiagramFont &&
      width &&
      (width !== minWidth || height !== fixedHeight || isDiagramModifiable)
    ) {
      setNodes(
        (prev) =>
          prev.map((node) => {
            if (node.id === id) {
              return {
                ...node,
                width: minWidth,
                height: fixedHeight,
                measured: {
                  ...node.measured,
                  width: minWidth,
                  height: fixedHeight,
                },
              }
            }
            return node
          }),
        { persist: isDiagramModifiable }
      )
    }
  }, [
    minWidth,
    width,
    height,
    id,
    setNodes,
    isDiagramModifiable,
    measuredWithDiagramFont,
  ])

  if (!width || !height) {
    return null
  }

  const finalWidth = Math.max(width, minWidth)
  const finalHeight = fixedHeight

  return (
    <DefaultNodeWrapper width={finalWidth} height={finalHeight} elementId={id}>
      <NodeToolbar elementId={id} />

      <div ref={anchorRef}>
        <SfcJumpNodeSVG
          width={finalWidth}
          height={finalHeight}
          data={data}
          id={id}
        />
      </div>

      <PopoverManager anchorEl={anchorEl} elementId={id} type="default" />
    </DefaultNodeWrapper>
  )
}
