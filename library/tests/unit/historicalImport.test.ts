import Ajv from "ajv"
import { describe, expect, it } from "vitest"
import { convertV3MessagesToV4, importDiagram } from "@/utils/versionConverter"
import { parseSfcCondition } from "@/edges/labelTypes/sfcCondition"
import schema from "../../schema/uml-model-4.schema.json"
import { historicalModels } from "../fixtures/historicalModels"

const ajv = new Ajv({ strict: false })
const validate = ajv.compile(schema)

describe("historical editor output", () => {
  for (const [name, raw] of Object.entries(historicalModels())) {
    it(`imports ${name} into a schema-valid model and survives a save and reload`, () => {
      const first = importDiagram(structuredClone(raw))
      const serialized = JSON.parse(JSON.stringify(first))
      expect(validate(serialized), ajv.errorsText(validate.errors)).toBe(true)
      expect(importDiagram(structuredClone(serialized))).toEqual(serialized)
    })
  }

  it.each(["populatedPool", "savedPool"] as const)(
    "keeps tasks and their connector in the same canvas positions for %s",
    (key) => {
      const { nodes, edges } = importDiagram(historicalModels()[key])
      expect(nodes.map((n) => n.id)).toEqual(["pool", "a", "b"])
      expect(nodes[1]).toMatchObject({
        parentId: "pool",
        position: { x: 90, y: 140 },
      })
      expect(nodes[2]).toMatchObject({
        parentId: "pool",
        position: { x: 330, y: 140 },
      })
      expect(edges[0]).toMatchObject({
        type: "BPMNSequenceFlow",
        source: "a",
        target: "b",
      })
    }
  )

  it("rejects orphaned lanes and connectors directly to a lane", () => {
    const { savedPool, populatedPool } = historicalModels()
    savedPool.nodes.splice(0, 1)
    expect(() => importDiagram(savedPool)).toThrow(/belong to a pool/)
    populatedPool.relationships.e = {
      ...populatedPool.relationships.e,
      target: { element: "lane", direction: "Left" },
    }
    expect(() => importDiagram(populatedPool)).toThrow(/connector endpoint/)
  })

  it("ignores an envelope revision but requires a supported model version", () => {
    const { numericEnvelope } = historicalModels()
    const { version, edges } = importDiagram(numericEnvelope)
    expect(version).toBe("4.2.0")
    expect(edges[0].data).toMatchObject({ flowType: 1 })
    expect(() =>
      importDiagram({
        version: "4.2.0",
        model: { ...numericEnvelope.model, version: 2 },
      })
    ).toThrow(/Unsupported diagram format/)
  })

  it("uses the v3 subsystem visibility toggle", () => {
    const { subsystemShown, subsystemHidden } = historicalModels()
    for (const [raw, visible] of [
      [subsystemShown, true],
      [subsystemHidden, false],
    ] as const) {
      expect(importDiagram(raw).nodes[0]).toMatchObject({
        type: "componentSubsystem",
        data: { name: "Payments", isComponentSubsystemHeaderShown: visible },
      })
    }
  })

  it.each(["clearedCondition", "savedChart"] as const)(
    "hides the v3 condition bar for %s",
    (key) => {
      const { edges } = importDiagram(historicalModels()[key])
      expect(edges[0].type).toBe("SfcDiagramEdge")
      expect(parseSfcCondition(edges[0].data.label)).toMatchObject({
        displayName: "",
        showBar: false,
      })
    }
  )

  it("leaves explicit bars and literal labels intact", () => {
    for (const label of [
      '{"displayName":"","showBar":true}',
      "ready",
      '{"displayName":"ready","isNegated":true}',
    ]) {
      const model = historicalModels().clearedCondition
      model.relationships.e = { ...model.relationships.e, name: label }
      expect(importDiagram(model).edges[0].data.label).toBe(label)
    }
  })

  it("recovers child rows in visual order and keeps legend text", () => {
    const { savedChart, savedLegend } = historicalModels()
    const { nodes } = importDiagram(savedChart)
    expect(nodes.map((n) => n.id)).toEqual(["a", "b", "table"])
    expect(nodes[2].data.actionRows).toEqual([
      { id: "first", identifier: "N", name: "Start pump" },
      { id: "second", identifier: "R", name: "Release" },
    ])
    expect(importDiagram(savedLegend).nodes[0]).toMatchObject({
      type: "colorDescription",
      data: { name: "Ready" },
    })
  })

  it("reserves existing IDs even if a generated ID would collide", () => {
    const { mixedMessages, damagedMessages } = historicalModels()
    const messages = importDiagram(mixedMessages).edges[0].data.messages
    expect(messages).toEqual([
      { id: "e-message-1", text: "Hi", direction: "source" },
      {
        id: expect.not.stringMatching(/^e-message-1$/),
        text: "Bye",
        direction: "source",
      },
    ])
    const later = convertV3MessagesToV4(
      [
        { name: "Hi", direction: "source" },
        { id: "e-message-0", text: "Bye", direction: "target" },
        { id: "e-message-0-1", text: "Later", direction: "target" },
      ],
      "e"
    )
    expect(later.map((m) => m.id)).toEqual([
      "e-message-0-2",
      "e-message-0",
      "e-message-0-1",
    ])
    expect(importDiagram(damagedMessages).edges[0].data.messages).toEqual([])
  })
})
