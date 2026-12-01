---
id: assessment
title: Assessment & read-only
description: Render a non-editable diagram, attach scores and feedback to elements, highlight elements, and react to the element being assessed.
---

# Assessment & read-only

Apollon has a grading workflow on top of the editor: switch the editor into
**assessment mode**, attach a score and feedback to individual diagram elements,
highlight elements, and subscribe to which element the grader selected. The same
`readonly` switch also gives you a plain non-editable **viewer**. This is the
workflow [Artemis](https://artemis.tum.de/) uses to grade modeling exercises.

## Read-only viewer

Pass `readonly` to render a diagram nobody can edit — for previews, summaries,
or a graded result.

```tsx
import { Apollon, type UMLModel } from "@tumaet/apollon"
import "@tumaet/apollon/editor.css"

export function DiagramViewer({ model }: { model: UMLModel }) {
  return <Apollon readonly defaultModel={model} style={{ height: 400 }} />
}
```

Imperatively, it's the `readonly` constructor option (toggle later with
`editor.setReadonly(true)`):

```ts
import { ApollonEditor, type UMLModel } from "@tumaet/apollon"

function mountViewer(container: HTMLElement, model: UMLModel) {
  return new ApollonEditor(container, { model, readonly: true })
}
```

## Assessment mode

Construct the editor in `ApollonMode.Assessment` (or call
`editor.setMode(ApollonMode.Assessment)` later), then attach an `Assessment` to
each element you grade with `addOrUpdateAssessment`.

```ts
import { ApollonEditor, ApollonMode, type Assessment } from "@tumaet/apollon"
import "@tumaet/apollon/editor.css"

const container = document.getElementById("apollon")
if (!container) throw new Error("#apollon container missing")

const editor = new ApollonEditor(container, { mode: ApollonMode.Assessment })

const assessment: Assessment = {
  modelElementId: "node-1",
  elementType: "Class",
  score: 2,
  feedback: "Good — but the association multiplicity is missing.",
}
editor.addOrUpdateAssessment(assessment)

// Assessments live on the model, keyed by element id:
const all: Record<string, Assessment> = editor.model.assessments
```

### The `Assessment` shape

| Field                | Type                                                                             | Notes                                                                                     |
| -------------------- | -------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| `modelElementId`     | `string`                                                                         | The diagram element this assessment grades. Required.                                     |
| `elementType`        | `string`                                                                         | The element's type (e.g. `"Class"`). Required.                                            |
| `score`              | `number`                                                                         | Points awarded. Required.                                                                 |
| `title`              | `string?`                                                                        | Short headline. Empty shows "Positive", "Needs Revision" or "Feedback" by the score.      |
| `feedback`           | `string?`                                                                        | The description for the student.                                                          |
| `dropInfo`           | `unknown?`                                                                       | Host metadata, kept as is. An `AssessmentGradingInstruction` links a grading instruction. |
| `label`              | `string?`                                                                        | Short label shown on the element.                                                         |
| `labelColor`         | `string?`                                                                        | CSS color for the label.                                                                  |
| `correctionStatus`   | `{ status: "CORRECT" \| "INCORRECT" \| "NOT_VALIDATED"; description?: string }?` | For automated/suggested feedback review.                                                  |
| `feedbackSuggestion` | `"suggested" \| "adapted"?`                                                      | Marks feedback from an AI suggestion; the editor sets `"adapted"` on the first change.    |

### Grading instructions

A host can let graders drop a grading instruction on an element: a drag whose
`text/plain` data is an `AssessmentGradingInstruction` as JSON. The editor
stores it in `dropInfo` and takes its `credits` as the points, which stay
locked until the grader removes the link. Its `feedback` becomes the
description only if that is empty or came from the previous instruction, and
the student sees it whenever the description is empty.

```ts
import type { AssessmentGradingInstruction } from "@tumaet/apollon"

function startInstructionDrag(
  event: DragEvent,
  instruction: AssessmentGradingInstruction
) {
  event.dataTransfer?.setData("text/plain", JSON.stringify(instruction))
}
```

## Drive the canvas from a feedback list

A host that lists feedback beside the diagram has a problem the list alone
cannot solve: an entry says _what_ a tutor wrote, never _where_ it applies. The
reader is left matching text against boxes by eye.

`revealAssessment` closes that loop. It selects the element, opens its feedback
popover, and pans the canvas to it — keeping the reader's zoom, because the zoom
is theirs.

```ts
import { ApollonEditor } from "@tumaet/apollon"

function showFeedbackFor(
  editor: ApollonEditor,
  feedback: { elementId: string }
) {
  editor.revealAssessment(feedback.elementId)
}

// Closing the list, or deselecting, puts the canvas back:
function clearFeedback(editor: ApollonEditor) {
  editor.revealAssessment(null)
}
```

Pass `{ reveal: false }` to select without panning — useful when the element is
already on screen and moving the canvas would be disorienting.

Pair it with `subscribeToAssessmentSelection` for the other direction, so
clicking an element marks its entry in the list. Together the two halves explain
each other instead of sitting side by side.

The popover only opens in `ApollonMode.Assessment`. In assessment **with**
`readonly` — a student reading a graded diagram — it opens the read-only
feedback popover; without `readonly`, the tutor's editable one.

## Highlight elements

`setElementHighlights` rings elements by id with a CSS color — e.g. to mark the
elements that still need feedback. It draws an outline rather than a fill, so use
**opaque** colors: the element's own content, including its assessment badge,
stays fully visible underneath. Highlights are ephemeral: they are not serialized into
the model and not shared over collaboration. Pass `null` or an empty map to clear.

To color a whole **group** of attributes/methods at once — e.g. by a build
result — address them by tag first; see
[Element tags & group coloring](./element-tags).

```ts
import { ApollonEditor } from "@tumaet/apollon"

function highlightMissing(editor: ApollonEditor) {
  editor.setElementHighlights(
    new Map([
      ["node-2", "#0d6efd"],
      ["node-5", "#0d6efd"],
    ])
  )
}
```

## React to the element being assessed

`subscribeToAssessmentSelection` fires with the ids of the elements the grader
selected, so you can show the matching feedback form. Like every `subscribeTo*`
method it returns a numeric id you pass to `editor.unsubscribe` to tear down.

```ts
import { ApollonEditor } from "@tumaet/apollon"

function watchAssessmentSelection(editor: ApollonEditor) {
  const subId = editor.subscribeToAssessmentSelection((selectedElementIds) => {
    // open the feedback form for selectedElementIds[0], etc.
    console.log("assessing", selectedElementIds)
  })
  return () => editor.unsubscribe(subId)
}
```

## See also

- [Model contract](/library/api/model-contract) — the `UMLModel` and `Assessment` shapes in full.
- [Overlay controls](/library/api/overlay-controls) — inject a feedback panel into the editor canvas.
