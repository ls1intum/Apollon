import { useDiagramStore } from "@/store"
import { useShallow } from "zustand/shallow"
import { SfcActionTableProps } from "@/types"
import { PopoverProps } from "../types"
import { SeeFeedbackAssessmentBox } from "../SeeFeedbackAssessmentBox"
import { useLabels } from "@/i18n/useLabels"
import { PopoverLayout } from "../PopoverLayout"
import { actionRowName } from "./actionRowName"

export const SfcActionTableSeeFeedbackPopover = ({
  elementId,
}: PopoverProps) => {
  const nodes = useDiagramStore(useShallow((state) => state.nodes))
  const t = useLabels()

  const node = nodes.find((node) => node.id === elementId)
  if (!node) return null

  const nodeData = node.data as SfcActionTableProps

  return (
    <PopoverLayout>
      <SeeFeedbackAssessmentBox
        elementId={elementId}
        name={nodeData.name}
        type={node.type ?? ""}
        typeLabel={t.nodeTypeLabel(node.type)}
      />
      {(nodeData.actionRows ?? []).map((row) => (
        <SeeFeedbackAssessmentBox
          key={row.id}
          elementId={row.id}
          name={actionRowName(row)}
          type={t.actionRow}
          divider
        />
      ))}
    </PopoverLayout>
  )
}
