// Wire examples independent of the current importer. The v3 cases follow
// Apollon v3.4.6. The saved v4 shapes reproduce imports made before #944.
// Node also loads this file directly in the cross-renderer checks.
export function historicalModels() {
  const box = (x: number, y: number, width: number, height: number) => ({
    x,
    y,
    width,
    height,
  })
  const v3 = (
    type: string,
    elements: object,
    relationships: Record<string, object> = {}
  ) => ({
    type,
    version: "3.0.0",
    size: { width: 800, height: 600 },
    elements,
    relationships,
    assessments: {},
    interactive: { elements: {}, relationships: {} },
  })
  const link = (type: string, name: string) => ({
    type,
    id: "e",
    name,
    source: { element: "a", direction: "Right" },
    target: { element: "b", direction: "Left" },
    path: [],
  })
  const v4Node = (
    id: string,
    type: string,
    name: string,
    x: number,
    y: number,
    width: number,
    height: number
  ) => ({
    id,
    type,
    position: { x, y },
    width,
    height,
    measured: { width, height },
    data: { name },
  })
  const saved = (type: string, nodes: object[], edges: object[] = []) => ({
    version: "4.2.0",
    id: "saved",
    title: "",
    type,
    nodes,
    edges,
    assessments: {},
  })
  const edge = (type: string, data: object) => ({
    id: "e",
    type,
    source: "a",
    target: "b",
    sourceHandle: "right",
    targetHandle: "left",
    data: { points: [], ...data },
  })

  // BPMNPoolUpdate transfers existing tasks to the new lane. ModelState.toModel
  // accumulates ancestor offsets, so v3 stores absolute bounds at every depth.
  const pool = {
    id: "pool",
    type: "BPMNPool",
    name: "Order",
    bounds: box(70, 90, 600, 240),
  }
  const lane = {
    id: "lane",
    type: "BPMNSwimlane",
    name: "Shipping",
    owner: "pool",
    bounds: box(110, 210, 560, 120),
  }
  const task = {
    type: "BPMNTask",
    owner: "lane",
    taskType: "default",
    marker: "none",
  }
  const subsystem = (displayStereotype: boolean) =>
    v3("ComponentDiagram", {
      a: {
        id: "a",
        type: "Subsystem",
        name: "Payments",
        stereotype: "subsystem",
        displayStereotype,
        bounds: box(50, 35, 320, 240),
      },
    })
  // SfcTransitionUpdate stores a JSON condition even after clearing its text.
  const cleared = JSON.stringify({ isNegated: false, displayName: "" })
  const sfc = {
    a: { id: "a", type: "SfcStart", name: "Init", bounds: box(20, 0, 160, 70) },
    b: { id: "b", type: "SfcStep", name: "Run", bounds: box(300, 0, 160, 70) },
  }
  const communication = (messages: unknown, extra: object = {}) =>
    saved(
      "CommunicationDiagram",
      [
        v4Node("a", "communicationObjectName", "Sender", 0, 0, 160, 80),
        v4Node("b", "communicationObjectName", "Receiver", 400, 0, 160, 80),
      ],
      [edge("CommunicationLink", { messages, ...extra })]
    )
  return {
    populatedPool: v3(
      "BPMN",
      {
        pool,
        lane,
        a: { ...task, id: "a", name: "Pack", bounds: box(160, 230, 120, 60) },
        b: { ...task, id: "b", name: "Ship", bounds: box(400, 230, 120, 60) },
      },
      { e: { ...link("BPMNFlow", ""), flowType: "sequence" } }
    ),
    savedPool: saved(
      "BPMN",
      [
        v4Node("pool", "bpmnPool", "Order", 70, 90, 600, 240),
        {
          ...v4Node("lane", "bpmnswimlane", "Shipping", 40, 120, 560, 120),
          parentId: "pool",
        },
        {
          ...v4Node("a", "bpmnTask", "Pack", 50, 20, 120, 60),
          parentId: "lane",
        },
        {
          ...v4Node("b", "bpmnTask", "Ship", 290, 20, 120, 60),
          parentId: "lane",
        },
      ],
      [
        edge("BPMNSequenceFlow", {
          flowType: "sequence",
          isManuallyLayouted: false,
        }),
      ]
    ),
    subsystemShown: subsystem(true),
    subsystemHidden: subsystem(false),
    clearedCondition: v3("Sfc", sfc, { e: link("SfcTransition", cleared) }),
    savedChart: saved(
      "Sfc",
      [
        v4Node("a", "sfcStart", "Init", 20, 0, 160, 70),
        v4Node("b", "sfcStep", "Run", 300, 0, 160, 70),
        v4Node("table", "sfcActionTable", "", 300, 130, 200, 60),
        {
          ...v4Node(
            "second",
            "sfcactiontablerow",
            '["R","Release"]',
            0,
            30,
            200,
            30
          ),
          parentId: "table",
        },
        {
          ...v4Node(
            "first",
            "sfcactiontablerow",
            '["N","Start pump"]',
            0,
            0,
            200,
            30
          ),
          parentId: "table",
        },
      ],
      [edge("SfcTransition", { label: cleared, isManuallyLayouted: false })]
    ),
    savedLegend: saved("ClassDiagram", [
      v4Node("key", "colorlegend", "Ready", 10, 10, 160, 60),
    ]),
    // A caller can version its envelope independently of the enclosed model.
    numericEnvelope: {
      version: 2,
      model: communication([], { flowType: 1 }),
    },
    mixedMessages: communication([
      { id: "e-message-1", text: "Hi", direction: "source" },
      { name: "Bye", direction: "target" },
    ]),
    damagedMessages: communication("broken"),
  }
}
