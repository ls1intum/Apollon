import type { Meta, StoryObj } from "@storybook/react-vite"
import type { UMLModel } from "@tumaet/apollon"
import { expect, within } from "storybook/test"
import { PlaygroundDefaultModel } from "@/constants/playgroundDefaultDiagram"
import { EditorProvider } from "@/contexts/EditorContext"
import { usePersistenceModelStore } from "@/stores/usePersistenceModelStore"
import { resetPersistenceStore } from "../../stories/_support/persistence"
import { AssessmentDataBox } from "./AssessmentDataBox"

const nodeSize = { width: 200, height: 110 }
const feedbackModel: UMLModel = {
  ...PlaygroundDefaultModel,
  nodes: [
    { id: "account", name: "Account" },
    { id: "ledger", name: "Ledger" },
  ].map<UMLModel["nodes"][number]>(({ id, name }, index) => ({
    id,
    type: "class",
    position: { x: index * 250, y: 0 },
    ...nodeSize,
    measured: nodeSize,
    data: { name },
  })),
  assessments: {
    account: {
      modelElementId: "account",
      elementType: "class",
      score: 2,
      feedback: "Clear responsibility",
    },
    ledger: { modelElementId: "ledger", elementType: "class", score: 1 },
  },
}

function seedPlayground(model: UMLModel) {
  resetPersistenceStore()
  const now = "2026-06-15T10:00:00.000Z"
  usePersistenceModelStore.setState({
    models: {
      [model.id]: {
        id: model.id,
        model,
        lastModifiedAt: now,
        createdAt: now,
        favorite: false,
      },
    },
  })
}

const meta = {
  title: "Webapp/Misc/AssessmentDataBox",
  component: AssessmentDataBox,
  tags: ["autodocs"],
  parameters: { layout: "centered" },
  decorators: [
    (Story) => (
      <EditorProvider>
        <div className="w-80">
          <Story />
        </div>
      </EditorProvider>
    ),
  ],
  args: { assessmentSelectedElements: ["account"] },
  beforeEach: () => seedPlayground(feedbackModel),
} satisfies Meta<typeof AssessmentDataBox>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}

export const Empty: Story = {
  args: { assessmentSelectedElements: [] },
  beforeEach: () => seedPlayground(PlaygroundDefaultModel),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByText(/no feedback yet/i)).toBeVisible()
  },
}

export const HighlightsSelectedFeedback: Story = {
  tags: ["test", "!autodocs", "!dev"],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(
      canvas.getByRole("button", { name: /account/i })
    ).toHaveAttribute("aria-current", "true")
    await expect(
      canvas.getByRole("button", { name: /ledger/i })
    ).not.toHaveAttribute("aria-current", "true")
    await expect(canvas.getByText("Clear responsibility")).toBeVisible()
  },
}
