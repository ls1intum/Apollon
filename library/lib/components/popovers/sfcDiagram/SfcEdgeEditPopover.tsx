import { useReactiveEdge } from "@/hooks"
import { Checkbox, TextField } from "@/components/ui"
import { EdgeStyleEditor } from "@/components/styleEditor"
import { PopoverProps } from "../types"
import { useLabels } from "@/i18n/useLabels"
import { PopoverLayout, PopoverSection } from "../PopoverLayout"
import { useReactFlow } from "@xyflow/react"
import { useState, useCallback, useEffect } from "react"
import { CustomEdgeProps } from "@/edges"
import {
  parseSfcCondition,
  type SfcCondition,
} from "@/edges/labelTypes/sfcCondition"

// A new transition starts with its bar enabled once the user enters a name.
const newCondition: SfcCondition = {
  isNegated: false,
  displayName: "",
  showBar: true,
}

export const SfcEdgeEditPopover: React.FC<PopoverProps> = ({ elementId }) => {
  const t = useLabels()
  const { updateEdgeData } = useReactFlow()
  const edge = useReactiveEdge(elementId)

  const [edgeData, setEdgeData] = useState(
    () => parseSfcCondition(edge?.data?.label) ?? newCondition
  )

  useEffect(() => {
    if (edge) {
      setEdgeData(parseSfcCondition(edge.data?.label) ?? newCondition)
    }
  }, [edge])

  const updateCondition = useCallback(
    (change: Partial<SfcCondition>) => {
      const next = { ...edgeData, ...change }
      setEdgeData(next)
      updateEdgeData(elementId, {
        label: next.displayName ? JSON.stringify(next) : undefined,
      })
    },
    [edgeData, updateEdgeData, elementId]
  )

  if (!edge) return null

  const edgeDataCustom = edge.data as CustomEdgeProps

  return (
    <PopoverLayout title={t.edge}>
      <EdgeStyleEditor
        label={t.style}
        edgeData={edgeDataCustom}
        handleDataFieldUpdate={(key, value) =>
          updateEdgeData(elementId, { [key]: value })
        }
      />

      <PopoverSection title={t.condition} divider>
        <TextField
          value={edgeData.displayName}
          onChange={(e) => updateCondition({ displayName: e.target.value })}
          placeholder={t.condition}
          fullWidth
        />

        {edgeData.displayName && (
          <>
            <Checkbox
              checked={edgeData.showBar}
              onCheckedChange={(showBar) => updateCondition({ showBar })}
              label={t.showCrossbar}
            />

            <Checkbox
              checked={edgeData.isNegated}
              onCheckedChange={(isNegated) => updateCondition({ isNegated })}
              label={t.negatedCondition}
            />
          </>
        )}
      </PopoverSection>
    </PopoverLayout>
  )
}
