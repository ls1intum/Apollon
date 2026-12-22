// Independent of Chromium and the native renderer. Agreement between
// renderers cannot prove that the imported model is valid editor input.
import assert from "node:assert/strict"
import { parseArgs } from "node:util"
import { importDiagram } from "../../library/dist/model.js"
import { artemisInputs, legacyCases } from "./legacy-cases.mjs"
import { validator } from "./model-schema.mjs"

const {
  values: { artemis },
} = parseArgs({ options: { artemis: { type: "string" } } })
const { types, validate } = validator()
const inputs = legacyCases()
if (artemis) {
  for (const [name, raw] of artemisInputs(artemis)) inputs.set(name, raw)
}
const covered = new Set()
const failures = []
for (const [name, raw] of inputs) {
  try {
    const model = JSON.parse(JSON.stringify(importDiagram(raw)))
    if (!validate(model)) {
      throw Error(
        validate.errors.map((e) => e.instancePath + " " + e.message).join(", ")
      )
    }
    // JSON Schema cannot express graph referential integrity.
    const nodeIds = new Set(model.nodes.map((n) => n.id))
    assert.equal(nodeIds.size, model.nodes.length, "duplicate node ID")
    for (const n of model.nodes) {
      if (n.parentId != null)
        assert(
          nodeIds.has(n.parentId),
          `missing parent ${n.parentId} for ${n.id}`
        )
    }
    assert.equal(
      new Set(model.edges.map((e) => e.id)).size,
      model.edges.length,
      "duplicate edge ID"
    )
    for (const e of model.edges) {
      if (e.type === "CommunicationLink" && e.data?.messages != null) {
        assert(Array.isArray(e.data.messages), `invalid messages on ${e.id}`)
        const ids = e.data.messages.map((m) => m.id)
        assert(
          ids.every(Boolean) && new Set(ids).size === ids.length,
          `missing or duplicate message ID on ${e.id}`
        )
      }
      assert(
        nodeIds.has(e.source) && nodeIds.has(e.target),
        `missing endpoint for ${e.id}`
      )
    }
    const reopened = importDiagram(structuredClone(model))
    assert.deepEqual(
      JSON.parse(JSON.stringify(reopened)),
      model,
      "save and reload changed the model"
    )
    covered.add(model.type)
  } catch (error) {
    failures.push(`${name}  ${error.message}`)
  }
}
if (failures.length) throw Error(failures.join("\n"))
if (artemis)
  assert.deepEqual(covered, new Set(types), "historical coverage changed")
console.log(
  `Validated ${inputs.size} imports across ${covered.size} diagram types against the v4 schema`
)
