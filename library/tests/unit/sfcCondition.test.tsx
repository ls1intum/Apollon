import { fireEvent, render, screen } from "@testing-library/react"
import { ReactFlowProvider } from "@xyflow/react"
import { describe, expect, it } from "vitest"
import * as Y from "yjs"
import { SfcEdgeEditPopover } from "@/components/popovers/sfcDiagram/SfcEdgeEditPopover"
import { parseSfcCondition } from "@/edges/labelTypes/sfcCondition"
import { MetadataStoreContext } from "@/store/context"
import { createMetadataStore } from "@/store/metadataStore"
import cases from "../../../go-renderer/testdata/sfc-conditions.json"

describe("SFC condition wire format", () => {
  it.each(cases)("$name", ({ label, expected }) => {
    expect(parseSfcCondition(label)).toEqual(expected)
  })

  it.each([undefined, null, ""])(
    "omits the bar for an absent label (%j)",
    (label) => {
      expect(parseSfcCondition(label)).toBeUndefined()
    }
  )
})

describe("SFC condition popover", () => {
  function renderPopover(label?: string) {
    const edge = { id: "ab", source: "a", target: "b", data: { label } }
    render(
      <MetadataStoreContext value={createMetadataStore(new Y.Doc())}>
        <ReactFlowProvider defaultEdges={[edge]}>
          <SfcEdgeEditPopover elementId={edge.id} />
        </ReactFlowProvider>
      </MetadataStoreContext>
    )
    return screen.getByRole("textbox")
  }

  it("keeps a legacy literal visible after toggling its bar", () => {
    const input = renderPopover("true")
    expect(input).toHaveValue("true")
    const bar = screen.getByRole("checkbox", { name: "Show crossbar" })
    fireEvent.click(bar)
    expect(input).toHaveValue("true")
    expect(bar).not.toBeChecked()
  })

  it("starts a new condition with the bar enabled", () => {
    const input = renderPopover()
    fireEvent.change(input, { target: { value: "0" } })
    expect(input).toHaveValue("0")
    expect(
      screen.getByRole("checkbox", { name: "Show crossbar" })
    ).toBeChecked()
  })
})
