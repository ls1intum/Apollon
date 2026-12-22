import { useDiagramStore } from "@/store"
import { useShallow } from "zustand/shallow"
import { SfcActionTableProps } from "@/types"
import { PopoverProps } from "../types"
import { GiveFeedbackAssessmentBox } from "../GiveFeedbackAssessmentBox"
import { useLabels } from "@/i18n/useLabels"
import { PopoverLayout } from "../PopoverLayout"
import { actionRowName } from "./actionRowName"

export const SfcActionTableGiveFeedbackPopover = ({
  elementId,
}: PopoverProps) => {
  const nodes = useDiagramStore(useShallow((state) => state.nodes))
  const t = useLabels()

  const node = nodes.find((node) => node.id === elementId)
  if (!node) return null

  const nodeData = node.data as SfcActionTableProps

  return (
    <PopoverLayout>
      <GiveFeedbackAssessmentBox
        elementId={elementId}
        name={nodeData.name}
        elementType="node"
        typeLabel={t.nodeTypeLabel(node.type)}
      />
      {(nodeData.actionRows ?? []).map((row) => (
        <GiveFeedbackAssessmentBox
          key={row.id}
          elementId={row.id}
          name={actionRowName(row)}
          elementType="actionRow"
          divider
        />
      ))}
    </PopoverLayout>
  )
}
