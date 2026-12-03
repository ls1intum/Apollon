import { NodeProps, type Node } from "@xyflow/react"
import { usePopoverAnchor } from "@/hooks/usePopoverAnchor"
import { DefaultNodeWrapper, NodeResizer } from "../wrappers"
import { useHandleOnResize } from "@/hooks"
import { BPMN_DATA_OBJECT_MIN_SIZE } from "@/constants"
import { PopoverManager } from "@/components/popovers/PopoverManager"
import { useDiagramModifiable } from "@/hooks/useDiagramModifiable"
import { BPMNDataObjectProps } from "@/types"
import { BPMNDataObjectNodeSVG } from "@/components"
import { NodeToolbar } from "@/components/toolbars/NodeToolbar"

export function BPMNDataObject({
  id,
  width,
  height,
  data,
  parentId,
}: NodeProps<Node<BPMNDataObjectProps>>) {
  const [anchorEl, anchorRef] = usePopoverAnchor()
  const { onResize } = useHandleOnResize(parentId)
  const isDiagramModifiable = useDiagramModifiable()

  if (!width || !height) {
    return null
  }

  return (
    <DefaultNodeWrapper width={width} height={height} elementId={id}>
      <NodeToolbar elementId={id} />

      <NodeResizer
        isVisible={isDiagramModifiable}
        onResize={onResize}
        minHeight={BPMN_DATA_OBJECT_MIN_SIZE.height}
        minWidth={BPMN_DATA_OBJECT_MIN_SIZE.width}
      />
      <div ref={anchorRef}>
        <BPMNDataObjectNodeSVG
          width={width}
          height={height}
          id={id}
          data={data}
          showAssessmentResults={!isDiagramModifiable}
        />
      </div>
      <PopoverManager
        anchorEl={anchorEl}
        elementId={id}
        type="BPMNDataObject"
      />
    </DefaultNodeWrapper>
  )
}
