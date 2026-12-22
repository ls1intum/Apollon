import assert from "node:assert/strict"

// The third field names a test font when bundled Inter alone lacks a glyph.
// Keep it next to the text so reordering or adding cases cannot hide a failure.
const unicode = [
  ["greek", "Ελληνικά Αθήνα"],
  ["cyrillic", "Москва Петербург"],
  ["decomposed", "Cafe\u0301 Cre\u0300me"],
  ["ukrainian", "Привіт світе"],
  ["arabic", "مرحبا بالعالم", "notosansarabic"],
  ["hebrew", "שלום עולם", "notosanshebrew"],
  ["japanese", "東京の注文", "notosansjp"],
  ["hindi", "हिन्दी परीक्षण", "notosansdevanagari"],
  ["korean", "한글 주문", "notosanskr"],
  ["developer", "👩🏽‍💻 Developer", "notoemoji"],
  ["flag", "🇩🇪 Berlin", "notoemoji"],
  ["mixed-direction", "العربية 2026 UML", "notosansarabic"],
  ["devanagari", "बैंक खाता", "notosansdevanagari"],
  ["chinese", "客户订单管理", "notosanssc"],
  ["accents", "Crème brûlée"],
  ["thai", "สวัสดีค่ะ", "notosansthai"],
  ["family", "👨‍👩‍👧‍👦 Family", "notoemoji"],
  ["greek-tonos", "Γειά σου κόσμε"],
  ["arrow", "Zürich → München"],
  ["fullwidth", "ＡＢＣ１２３", "notosansjp"],
]

export function unicodeVariants(variant, fonts) {
  for (const [id, name, fallback] of unicode) {
    const key = "unicode-" + id
    const n = variant(key, "single-class").nodes[0]
    Object.assign(n.data, { name, attributes: [{ id: "field", name }] })
    n.width = n.measured.width = 240
    if (fallback) fonts.set(key, fallback)
  }
}

const labels = [
  ["profile", "Manage customer profile"],
  ["nbsp", "Verify\u00a0payment details"],
  ["history", "Analyse customer history"],
  ["approval", "Approve application"],
  ["process", "Process and save data"],
  ["transfer", "Überweisung bestätigen"],
  ["database", "Save changes to database"],
  ["token", "Refresh API access token"],
  ["order", "Create order for customer"],
  ["permissions", "Check user permissions"],
  ["spaces", "Approve   new contract"],
  ["method", "UserService.findById()"],
  ["email", "Request customer e-mail"],
  ["protocol", "Load HTTP/2 headers"],
  ["slash", "Cancel/modify booking"],
  ["hyphen", "Check-in/check-out"],
  ["compound", "Überweisungsauftragsstatus"],
  ["patterns", "Implement design-patterns"],
  ["paragraph", "New\n\nCustomer"],
  ["newline", "Book flight\nCheck ticket"],
  ["signature", "openFile(path: String)"],
  ["export", "Export order as PDF"],
  ["kerning", "ÅVÄV".repeat(4)],
  ["address", "customer@example.org"],
  ["brackets", "Use <PaymentService>"],
  ["emoji", "👩🏽‍💻 Developer team", "notoemoji"],
  ["greek", "Αποθήκευση αρχείου"],
  ["cyrillic", "Москва Петербург"],
  ["japanese", "新規ユーザーを登録する", "notosansjp"],
  ["bilingual", "Approve 中文 translation", "notosansjp"],
  ["ellipsis", "Select an option…"],
]

export function isolated(original, fixture, type) {
  const m = structuredClone(original.get(fixture))
  const n = m.nodes.find((node) => node.type === type)
  assert(n, fixture + " lacks " + type)
  delete n.parentId
  delete n.extent
  m.nodes = [n]
  m.edges = []
  return m
}

export function labelCases(original, validate, fonts) {
  const cases = new Map()
  for (const [fixture, type] of [
    ["flowchart", "flowchartProcess"],
    ["activity-diagram", "activityActionNode"],
    ["single-class", "class"],
    ["use-case-diagram", "useCase"],
    ["flowchart", "flowchartDecision"],
    ["single-class", "attribute"],
  ]) {
    const attribute = type === "attribute"
    for (const [id, name, fallback] of labels) {
      const m = isolated(original, fixture, attribute ? "class" : type)
      m.version = "4.2.0"
      const data = m.nodes[0].data
      if (attribute)
        Object.assign(data.attributes[0], { name, isAbstract: true })
      else data.name = name
      const key = type + "-" + id
      cases.set(key, m)
      // The short action has one visible row, "Approve…". The Chinese
      // characters never reach the PDF writer, so Inter must suffice.
      const truncated = type === "activityActionNode" && id === "bilingual"
      if (fallback && !truncated) fonts.set(key, fallback)
    }
  }
  for (const type of ["package", "colorDescription"]) {
    const m = isolated(original, "class-diagram", type)
    const n = m.nodes[0]
    n.data.name = "Review payment processing for international clients"
    n.width = n.measured.width = 140
    n.height = n.measured.height = 100
    cases.set("small-" + type, m)
  }
  for (const key of [
    "class-diagram",
    "object-diagram",
    "component-diagram",
    "deployment-diagram",
    "communication-diagram",
    "syntax-tree",
    "activity-diagram",
    "flowchart",
    "petri-net",
    "bpmn",
    "use-case-diagram",
    "reachability-graph",
  ]) {
    const m = structuredClone(original.get(key))
    const edge = m.edges[0]
    edge.data = { ...edge.data, label: "Ready" }
    cases.set("caption-" + key, m)
  }
  for (const [index, orientation] of ["horizontal", "vertical"].entries()) {
    for (const [kind, label] of [
      [
        "negated",
        JSON.stringify({
          displayName: "Ready",
          showBar: true,
          isNegated: true,
        }),
      ],
      [
        "no-bar",
        JSON.stringify({
          displayName: "Ready",
          showBar: false,
          isNegated: false,
        }),
      ],
      ["plain", "Ready"],
    ]) {
      const m = structuredClone(original.get("sfc"))
      const edge = m.edges[index]
      edge.data = { ...edge.data, label }
      cases.set("sfc-" + orientation + "-" + kind, m)
    }
  }
  assert.equal(cases.size, 206)
  for (const [name, model] of cases)
    assert(validate(model), name + " " + JSON.stringify(validate.errors))
  return cases
}

// Exercise the real v3 importer with and without a relationship name.
export async function migratedLabels(page, original, validate) {
  const cases = new Map()
  for (const name of ["", "Ready"]) {
    const input = structuredClone(original)
    Object.values(input.relationships)[0].name = name
    const m = await page.evaluate(
      (raw) => window.Editor.importDiagram(raw),
      input
    )
    assert(validate(m), JSON.stringify(validate.errors))
    assert.equal(m.edges[0].data.label, name)
    cases.set(name ? "imported-caption" : "imported-control", m)
  }
  return cases
}
