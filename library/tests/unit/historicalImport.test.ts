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
    "keeps the lane as a named pool around its tasks for %s",
    (key) => {
      const { nodes, edges } = importDiagram(historicalModels()[key])
      expect(nodes.map((n) => n.id)).toEqual(["pool", "lane", "a", "b"])
      expect(nodes[1]).toMatchObject({
        type: "bpmnPool",
        parentId: "pool",
        position: { x: 40, y: 120 },
        width: 560,
        height: 120,
        data: { name: "Shipping" },
      })
      expect(nodes[2]).toMatchObject({
        parentId: "lane",
        position: { x: 50, y: 20 },
      })
      expect(nodes[3]).toMatchObject({
        parentId: "lane",
        position: { x: 290, y: 20 },
      })
      expect(edges[0]).toMatchObject({
        type: "BPMNSequenceFlow",
        source: "a",
        target: "b",
      })
    }
  )

  it("keeps lane colors, feedback and quiz selections attached to the lane", () => {
    const { populatedPool } = historicalModels()
    const model = importDiagram({
      ...populatedPool,
      elements: {
        ...populatedPool.elements,
        lane: {
          ...(populatedPool.elements as Record<string, object>).lane,
          fillColor: "#ccffee",
          textColor: "#ab1234",
        },
      },
      assessments: {
        lane: { modelElementId: "lane", elementType: "BPMNSwimlane", score: 1 },
      },
      interactive: { elements: { lane: true }, relationships: {} },
    })
    const lane = model.nodes.find((n) => n.id === "lane")
    expect(lane?.data).toMatchObject({
      name: "Shipping",
      fillColor: "#ccffee",
      textColor: "#ab1234",
    })
    expect(model.assessments.lane).toMatchObject({ score: 1 })
    expect(model.interactive?.elements).toEqual({ lane: true })
  })

  it("opens a saved lane that was dragged out of its pool, with its connector", () => {
    const { nodes, edges } = importDiagram(historicalModels().detachedLane)
    expect(nodes.map((n) => n.id)).toEqual(["pool", "lane", "a", "b"])
    expect(nodes[1]).toMatchObject({
      type: "bpmnPool",
      position: { x: 90, y: 400 },
      data: { name: "Shipping" },
    })
    expect(nodes[1].parentId).toBeUndefined()
    expect(nodes[2].parentId).toBe("lane")
    expect(edges[0]).toMatchObject({
      source: "b",
      target: "lane",
      sourceHandle: "left",
      targetHandle: "top",
    })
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

  it("moves a connector from a folded row to its table", () => {
    const { nodes, edges } = importDiagram(historicalModels().detachedRow)
    expect(nodes[1].data.actionRows).toEqual([
      { id: "first", identifier: "N", name: "Start pump" },
    ])
    expect(edges[0]).toMatchObject({ target: "table", targetHandle: "top" })
  })

  it("opens a saved action row that was dragged out of its table", () => {
    const { nodes, edges } = importDiagram(historicalModels().detachedRow)
    expect(nodes.map((n) => n.id)).toEqual(["a", "table", "second"])
    // The row keeps its element ID, so feedback and connectors stay attached.
    expect(nodes[2]).toMatchObject({
      type: "sfcActionTable",
      position: { x: 300, y: 320 },
      width: 200,
      height: 30,
      measured: { width: 200, height: 30 },
    })
    expect(nodes[2].data).toEqual({
      name: "",
      actionRows: [{ id: "second-row", identifier: "R", name: "Release" }],
    })
    expect(edges[1]).toMatchObject({ target: "second", targetHandle: "left" })
  })

  it("leaves a connector from a lane or row without a port at the bottom", () => {
    const { detachedLane, detachedRow } = historicalModels()
    for (const [model, from] of [
      [detachedLane, "lane"],
      [detachedRow, "second"],
    ] as const) {
      model.edges = [
        { ...model.edges[0], source: from, target: "a", sourceHandle: "" },
      ] as object[]
      expect(importDiagram(model).edges[0]).toMatchObject({
        source: from,
        sourceHandle: "bottom",
      })
    }
  })

  it("opens a damaged row or table without data", () => {
    const { savedChart } = historicalModels()
    for (const node of savedChart.nodes) delete (node as { data?: object }).data
    const { nodes } = importDiagram(savedChart)
    expect(nodes.find((n) => n.id === "table")?.data.actionRows).toEqual([
      { id: "first", identifier: "", name: "" },
      { id: "second", identifier: "", name: "" },
    ])
  })

  // v3.4.6 CommunicationLinkMessage uses `values?.direction || "target"`.
  // The legacy target arrow is the source arrow in v4.
  it("keeps a message without a direction using the v3 default", () => {
    expect(
      convertV3MessagesToV4({ m: { id: "m", name: "call()" } }, "e")
    ).toEqual([{ id: "m", text: "call()", direction: "source" }])
    const { undirectedMessages } = historicalModels()
    expect(importDiagram(undirectedMessages).edges[0].data.messages).toEqual([
      { id: "1", text: "Hi", direction: "source" },
      { id: "2", text: "Bye", direction: "source" },
      { id: "3", text: "Later", direction: "source" },
    ])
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
