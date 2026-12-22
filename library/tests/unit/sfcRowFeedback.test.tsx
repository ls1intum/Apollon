import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { act, fireEvent, screen, within } from "@testing-library/react"
import { ApollonEditor } from "@/apollon-editor"
import { ApollonMode, type Assessment } from "@/typings"
import { importDiagram } from "@/utils/versionConverter"
import { historicalModels } from "../fixtures/historicalModels"

// v3 let tutors assess each action row. Those rows were elements of their own,
// and are now part of the table that shows them.
const assessed = (ids: string[]) => {
  const { savedChart } = historicalModels()
  return importDiagram({
    ...savedChart,
    assessments: Object.fromEntries(
      ids.map((id, i): [string, Assessment] => [
        id,
        {
          modelElementId: id,
          elementType: "SfcActionTableRow",
          score: i + 1,
          feedback: `Feedback for ${id}`,
        },
      ])
    ),
  })
}

describe("feedback on SFC action rows", () => {
  let editor: ApollonEditor | undefined
  let container: HTMLElement

  const open = async (ids: string[], readonly: boolean) => {
    container = document.createElement("div")
    document.body.appendChild(container)
    await act(async () => {
      editor = new ApollonEditor(container, {
        mode: ApollonMode.Assessment,
        readonly,
        model: assessed(ids),
      })
    })
  }
  const reveal = (id: string) =>
    act(async () => editor!.revealAssessment(id, { reveal: false }))
  const popover = () =>
    document.querySelector<HTMLElement>(".apollon-popover") ??
    expect.fail("no popover is open")

  beforeEach(() => {
    vi.stubGlobal(
      "DOMMatrixReadOnly",
      class {
        m22 = 1
      }
    )
  })

  afterEach(async () => {
    await act(async () => editor?.destroy())
    container.remove()
    vi.unstubAllGlobals()
  })

  it("shows a student the saved feedback of the revealed row", async () => {
    await open(["first"], true)
    await reveal("first")

    expect(
      within(popover()).getByText("Feedback for first")
    ).toBeInTheDocument()
    expect(within(popover()).getByText("N Start pump")).toBeInTheDocument()
    expect(within(popover()).getAllByText("Action row")).toHaveLength(2)
    // A reader cannot change anything.
    expect(within(popover()).queryAllByRole("textbox")).toHaveLength(0)
  })

  it("lets a tutor edit the saved feedback of a row", async () => {
    await open(["second"], false)
    await reveal("second")

    const field = within(popover()).getByDisplayValue("Feedback for second")
    await act(async () => {
      fireEvent.change(field, { target: { value: "Better" } })
    })
    expect(editor!.model.assessments.second).toMatchObject({
      modelElementId: "second",
      elementType: "SfcActionTableRow",
      score: 1,
      feedback: "Better",
    })
  })

  it("lets a tutor assess a row without feedback", async () => {
    await open([], false)
    await reveal("first")

    const [, row] = within(popover()).getAllByRole("textbox", {
      name: "Feedback",
    })
    await act(async () => {
      fireEvent.change(row, { target: { value: "New" } })
    })
    expect(editor!.model.assessments).toEqual({
      first: expect.objectContaining({
        modelElementId: "first",
        elementType: "actionRow",
        feedback: "New",
      }),
    })
  })

  it("marks each assessed row and the table on the canvas", async () => {
    await open(["first", "second", "table"], true)

    const node = container.querySelector('.react-flow__node[data-id="table"]')!
    const badges = node.querySelectorAll(".apollon-assessment-icon circle")
    const centers = Array.from(badges, (badge) => [
      Number(badge.getAttribute("cx")),
      Number(badge.getAttribute("cy")),
    ])
    expect(centers).toHaveLength(3)
    // The badges have a radius of 14 and must not cover each other.
    for (const [i, a] of centers.entries())
      for (const b of centers.slice(i + 1))
        expect(Math.hypot(a[0] - b[0], a[1] - b[1])).toBeGreaterThan(28)
  })

  it("does not mark rows without feedback", async () => {
    await open(["second"], true)
    expect(screen.queryAllByText("Release")).not.toHaveLength(0)
    expect(container.querySelectorAll(".apollon-assessment-icon")).toHaveLength(
      1
    )
  })
})
