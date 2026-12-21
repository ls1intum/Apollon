// Differential test. The browser only supplies expected output.
// Run after pnpm build:lib and installing Playwright's Chromium.
import { execFileSync } from "node:child_process"
import { createRequire } from "node:module"
import {
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs"
import { join, resolve, basename } from "node:path"
import { labelCases, migratedLabels, unicodeVariants } from "./label-cases.mjs"
import { legacyCases } from "./legacy-cases.mjs"
import { layoutCases } from "./layout-cases.mjs"
import { routeCases } from "./route-cases.mjs"
import { reviewCases } from "./review-cases.mjs"
import { probes, structures } from "./diagrams.mjs"
import { parseArgs } from "node:util"
import assert from "node:assert/strict"
import { tmpdir } from "node:os"

const root = resolve(import.meta.dirname, "..")
const lib = resolve(root, "../library")
const web = resolve(root, "../standalone/webapp")
const { build } = createRequire(join(lib, "package.json"))("esbuild")
const { chromium } = createRequire(join(web, "package.json"))(
  "@playwright/test"
)
function fixtures() {
  const inputs = new Map()
  for (const dir of [
    join(web, "tests/fixtures"),
    join(root, "testdata/models"),
  ]) {
    for (const file of readdirSync(dir)
      .filter((n) => n.endsWith(".json"))
      .sort()) {
      const m = JSON.parse(readFileSync(join(dir, file), "utf8"))
      const key = basename(file, ".json")
      assert(!inputs.has(key), "Duplicate fixture " + key)
      inputs.set(key, m)
    }
  }
  return inputs
}

function variants(original, fonts) {
  const inputs = new Map()
  const variant = (name, base) => {
    assert(
      !original.has(name) && !inputs.has(name),
      "Duplicate variant " + name
    )
    const model = structuredClone(original.get(base))
    inputs.set(name, model)
    return model
  }
  for (const base of [
    "object-diagram",
    "syntax-tree",
    "flowchart",
    "petri-net",
    "reachability-graph",
  ]) {
    for (let i = 1; i < 20; i++) {
      const m = variant(base + "-" + i, base)
      m.nodes.forEach((n, j) => {
        n.position.x += 5 * (((3 * j + 7 * i) % 9) - 4)
        n.position.y += 5 * (((7 * j + 5 * i) % 9) - 4)
        const d = n.data
        if (i % 4 === 1)
          Object.assign(d, {
            fillColor: "#f9d5a8",
            strokeColor: "#255689",
            textColor: "#115e42",
          })
        if (n.type === "petriNetPlace") {
          d.tokens = (i + j) % 9
          if (i % 3 === 0) d.capacity = 12
        } else if (n.type === "objectName") {
          d.name = "item" + i + ": Type" + j
          d.attributes = Array.from({ length: 1 + ((i + j) % 3) }, (_, k) => ({
            id: j + "-a" + k,
            name: "id = " + (k + i),
          }))
          if (i % 2 === 0) d.methods = [{ id: j + "-m", name: "get()" }]
        } else if (m.type === "SyntaxTree")
          d.name = ["Add", "Term", "Root", "α", "β", "n"][j]
        else if (m.type === "ReachabilityGraph")
          Object.assign(d, {
            name: "(" + i + "," + j + ")",
            isInitialMarking: j === i % 4,
          })
        else if (m.type === "Flowchart" && i % 2)
          d.name = [
            "Begin",
            "Check order",
            "Ready?",
            "Retry",
            "Read item",
            "Apply",
            "End",
          ][j]
      })
      if (i % 4 === 2) for (const e of m.edges) e.data.strokeColor = "#255689"
      if (
        i % 3 === 1 &&
        ["PetriNet", "Flowchart", "ReachabilityGraph"].includes(m.type)
      )
        m.edges[0].data.label = "ok"
      if (i % 4 === 3 && ["PetriNet", "SyntaxTree"].includes(m.type)) {
        m.version = "4.2.0"
        m.edges[0].data.points = [{ x: 85 + i, y: 27 + i }]
      }
    }
  }
  const opposite = {
    left: "right",
    right: "left",
    top: "bottom",
    bottom: "top",
  }
  const sides = Object.keys(opposite)
  for (const a of sides)
    for (const b of sides) {
      const anchors = [[0.25, 0.75]]
      if (opposite[a] === b)
        anchors.push(
          [0.5, 0.5],
          [0.1, 0.3],
          [0.8, 0.3],
          [0.7, 0.5],
          [0.2, 0.8],
          [0.2, 0.7],
          [0.1, 0.1],
          [0.2, 0.21]
        )
      for (const [s, t] of anchors) {
        const e = variant(["loop", a, b, s, t].join("-"), "recursive-pinned")
          .edges[0]
        e.sourceHandle = a
        e.targetHandle = b
        e.data.sourceAnchor = { side: a, ratio: s }
        e.data.targetAnchor = { side: b, ratio: t }
      }
    }
  for (let i = 0; i < 8; i++) {
    const m = variant("obstacle-" + i, "edge-obstacle-drag")
    m.nodes[2].position = { x: 330 + i * 10, y: 325 + 25 * i }
  }
  unicodeVariants(variant, fonts)
  let seed = 932
  const shift = () => {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0
    return ((seed % 9) - 4) * 5
  }
  for (const name of [
    "50",
    "activity-50",
    "usecase-50",
    "perf-routing-30-nodes",
  ]) {
    for (let i = 0; i < 10; i++) {
      const m = variant(name + "-shift-" + i, name)
      for (const n of m.nodes)
        if (n.type !== "useCaseSystem") {
          n.position.x += shift()
          n.position.y += shift()
        }
    }
  }
  // Exercise the remaining notations with independent node sizes, layouts,
  // communication directions, interface sockets and BPMN symbols.
  for (const base of [
    "communication-diagram",
    "component-diagram",
    "deployment-diagram",
    "sfc",
    "bpmn",
  ]) {
    for (let i = 1; i <= 20; i++) {
      const m = variant(base + "-" + i, base)
      if (m.type === "BPMN") {
        // Mix task, event and gateway variants on the connected process.
        const palette = m.nodes.slice(10)
        m.nodes = m.nodes.slice(0, 10)
        m.edges = m.edges.filter(
          (e) =>
            m.nodes.some((n) => n.id === e.source) &&
            m.nodes.some((n) => n.id === e.target)
        )
        m.nodes.forEach((node, j) => {
          const choices = palette.filter((n) => n.type === node.type)
          if (choices.length) {
            const data = choices[(i + j) % choices.length].data
            node.data = {
              ...data,
              name: node.type === "bpmnTask" ? "Task " + (i + j) : data.name,
            }
          }
        })
      }
      if (m.type === "CommunicationDiagram") {
        for (const [j, e] of m.edges.entries()) {
          e.data.messages = Array.from(
            { length: 1 + ((i + j) % 3) },
            (_, k) => ({
              id: "m" + j + "-" + k,
              direction: (i + k) % 2 ? "source" : "target",
              text: k + 1 + ": read" + i + "()",
            })
          )
        }
      }
      for (const [j, node] of m.nodes.entries()) {
        if (!node.parentId) {
          node.position.x += i * 5
          node.position.y -= i * 5
        }
        if (m.type === "CommunicationDiagram" && j > 0)
          node.position.x += i * 10
        if (m.type === "Sfc" && node.type === "sfcActionTable")
          node.data.actionRows[0].name = "Run " + i
        if (m.type === "Sfc" && node.position.y > 200) node.position.y += i * 5
        if (node.type === "component" || node.type === "deploymentComponent") {
          node.data.isComponentHeaderShown = (i + j) % 3 !== 0
          node.data.name = "Service " + (i + j)
        }
        if (
          node.type === "componentInterface" ||
          node.type === "deploymentInterface"
        )
          node.data.name = "API " + (i + j)
        if (
          i % 2 &&
          !["sfcTransitionBranch", "sfcActionTable"].includes(node.type)
        )
          Object.assign(node.data, {
            fillColor: "#f9d5a8",
            strokeColor: "#255689",
            textColor: "#115e42",
          })
      }
      if (i % 4 === 0) for (const e of m.edges) e.data.strokeColor = "#255689"
    }
  }
  // A stored two-point route can become invalid when one endpoint moves.
  for (const [i, [source, target, x, y]] of [
    ["right", "left", -400, 200],
    ["bottom", "top", 300, -180],
    ["right", "bottom", -380, 200],
    ["right", "top", 440, 200],
    ["left", "right", 400, -200],
    ["bottom", "right", 400, -180],
    ["right", "left", -400, 0],
    ["right", "left", 165, 200],
    ["right", "right", -400, 200],
    ["right", "top", 110, -200],
    ["right", "top", 115, -200],
    ["right", "top", -400, 50],
    ["right", "top", -400, 55],
  ].entries()) {
    const m = variant("moved-pin-" + i, "manual-after-move")
    m.nodes[1].position = { x, y }
    const e = m.edges[0]
    e.sourceHandle = e.data.sourceAnchor.side = source
    e.targetHandle = e.data.targetAnchor.side = target
  }
  const elbow = variant("moved-elbow", "manual-after-move")
  elbow.nodes[1].position = { x: -400, y: 200 }
  const connector = elbow.edges[0]
  connector.targetHandle = connector.data.targetAnchor.side = "top"
  connector.data.points = [
    { x: 160, y: 20 },
    { x: 480, y: 20 },
    { x: 480, y: 200 },
  ]
  // Retain hand-placed bends, repairing only the legs invalidated by a move.
  const bent = (name, sourceX, targetX, targetY, side, points) => {
    const m = variant("manual-bends-" + name, "manual-after-move")
    m.nodes[0].position.x = sourceX
    m.nodes[1].position = { x: targetX, y: targetY }
    const e = m.edges[0]
    e.targetHandle = e.data.targetAnchor.side = side
    e.data.points = points.map(([x, y]) => ({ x, y }))
  }
  bent("shared", 0, 400, 200, "left", [
    [160, 20],
    [240, 20],
    [240, 220],
    [400, 220],
  ])
  bent("perpendicular", 0, -400, -200, "top", [
    [160, 20],
    [260, 20],
    [260, 90],
    [480, 90],
    [480, 200],
  ])
  bent("target", 0, -400, 200, "left", [
    [160, 20],
    [190, 20],
    [190, 120],
    [370, 120],
    [370, 220],
    [400, 220],
  ])
  bent("source", 700, 400, 200, "left", [
    [160, 20],
    [240, 20],
    [240, 150],
    [320, 150],
    [320, 220],
    [400, 220],
  ])
  for (const [i, name] of [
    "W".repeat(20),
    "W".repeat(45),
    "Order processing for international clients",
    "First line\nSecond line",
    "Cafe\u0301".repeat(5),
    "Überweisungsüberprüfung",
  ].entries()) {
    const m = variant("ellipse-" + i, "usecase-review")
    m.edges = []
    m.nodes = m.nodes.slice(0, 1)
    const n = m.nodes[0]
    n.data.name = name
    n.width = n.measured.width = 160
    n.height = n.measured.height = 100
  }
  return inputs
}

async function importLegacyCase(page, inputs, name, raw) {
  const model = await page.evaluate((m) => window.Editor.importDiagram(m), raw)
  assert.match(model.version, /^4\./)
  inputs.set(name, raw)
  return model
}

async function artemisCases(page, base, legacyInputs) {
  // Only the browser reference goes through TypeScript. Feed the original
  // v2/v3 JSON independently to Go and compare both native output formats.
  const cases = new Map()
  const compass =
    "src/test/resources/de/tum/cit/aet/artemis/modeling/compass/umlmodel"
  const helpers = "src/test/javascript/spec/helpers/sample/modeling/test-models"
  const paths = readdirSync(join(base, compass), { recursive: true })
    .filter((n) => n.endsWith(".json"))
    .sort()
    .map((n) => join(compass, n))
  paths.push(join(helpers, "class-diagram.json"))
  assert.equal(
    paths.length,
    56,
    "Use the Artemis revision pinned in go-renderer.yml"
  )
  for (const path of paths) {
    const raw = JSON.parse(readFileSync(join(base, path), "utf8"))
    cases.set(path, await importLegacyCase(page, legacyInputs, path, raw))
  }
  for (const path of [
    join(helpers, "class-diagram-v4.json"),
    ...["complete", "without-cart", "without-order-items"].map(
      (name) => "src/main/resources/demo/modeling/online-shop-" + name + ".json"
    ),
  ])
    cases.set(path, JSON.parse(readFileSync(join(base, path), "utf8")))
  return cases
}

function regressionCases(original) {
  const cases = probes(original)
  assert.equal(cases.size, 130)
  for (const path of [
    "docs/src/components/ApollonEmbed/heroModel.json",
    "standalone/webapp/app-store-screenshots/fixtures/apollon-platform.json",
    "standalone/webapp/app-store-screenshots/fixtures/order-fulfillment.json",
    ...["Adapter", "Bridge", "Command", "Factory", "Observer"].map(
      (name) => "standalone/webapp/assets/diagramTemplates/" + name + ".json"
    ),
  ])
    cases.set(path, JSON.parse(readFileSync(resolve(root, "..", path), "utf8")))
  return cases
}

function validator() {
  const req = createRequire(join(lib, "package.json"))
  const Ajv = req("ajv")
  const schema = req("./schema/uml-model-4.schema.json")
  return {
    types: schema.definitions.UMLDiagramType.enum,
    validate: new Ajv({ strict: false }).compile(schema),
  }
}

// Exercise both the explicit missing-glyph error and the actual PDF.
function checkPDF(binary, args, input, file, fallback, fonts) {
  const render = (extra = []) =>
    execFileSync(binary, [...args, "-format", "pdf", ...extra, input], {
      timeout: 20000,
      maxBuffer: 16000000,
      stdio: "pipe",
    })
  if (fallback) assert.throws(() => render(), /no PDF glyph for U\+[0-9A-F]+/)
  const document = render(
    fallback ? [...fonts, fallback].flatMap((f) => ["-font", f]) : []
  )
  writeFileSync(file, document)
  execFileSync("qpdf", ["--check", file], { timeout: 10000 })
}

async function compare({ model, actual, migrated, fallback }) {
  const { ApollonEditor, importDiagram } = window.Editor
  // Old exports can store off-centre handle names on four-port interfaces.
  // React Flow will drop those edges before the routing pass. Supply the
  // equivalent cardinal handle to the browser. Go always gets the raw model.
  const reference = structuredClone(model)
  for (const node of reference.nodes.filter((n) =>
    n.type.endsWith("Interface")
  )) {
    for (const edge of reference.edges)
      for (const which of ["source", "target"]) {
        if (edge[which] === node.id)
          edge[which + "Handle"] = edge[which + "Handle"]?.split("-")[0]
      }
  }
  // fitView may run before or after React Flow rounds the initial
  // measurements. On fractional imports that changes half-pixel handle
  // coordinates. Center the 4000px export surface at unit zoom on a
  // whole pixel, leaving every model coordinate and output untouched.
  const style = document.createElement("style")
  if (
    migrated &&
    reference.nodes.some((n) =>
      [n.width, n.height, n.position.x, n.position.y].some(
        (v) => !Number.isInteger(v)
      )
    )
  ) {
    const nodes = new Map(reference.nodes.map((n) => [n.id, n]))
    const offset = (axis, dimension) => {
      const positions = reference.nodes.map((n) => {
        let v = n.position[axis]
        const seen = new Set([n.id])
        for (
          let parent = nodes.get(n.parentId);
          parent;
          parent = nodes.get(parent.parentId)
        ) {
          if (seen.has(parent.id)) throw Error("Circular node hierarchy")
          seen.add(parent.id)
          v += parent.position[axis]
        }
        return v
      })
      const lo = Math.min(...positions)
      const hi = Math.max(
        ...positions.map(
          (p, i) => p + Math.round(reference.nodes[i][dimension])
        )
      )
      return Math.round(2000 - (lo + hi) / 2)
    }
    style.textContent =
      ".react-flow__viewport{transform:translate(" +
      offset("x", "width") +
      "px," +
      offset("y", "height") +
      "px) scale(1)!important}"
    document.head.append(style)
  }
  // "Inter" is the second family after the editor's own Apollon Inter.
  // Limit each fixture face to one export so it cannot change another case.
  let face
  let svg
  try {
    if (fallback) {
      face = new FontFace("Inter", "url(" + fallback + ")")
      await face.load()
      document.fonts.add(face)
    }
    const result = await ApollonEditor.exportModelAsSvg(
      importDiagram(reference),
      { svgMode: "compat", embedFonts: false }
    )
    svg = result.svg
  } finally {
    style.remove()
    if (face) document.fonts.delete(face)
  }
  const docs = [svg, actual].map((s) =>
    new DOMParser().parseFromString(s, "image/svg+xml")
  )
  for (const [i, doc] of docs.entries()) {
    const error = doc.querySelector("parsererror")
    if (error)
      return (
        (i === 0 ? "editor" : "native") +
        " SVG is invalid XML: " +
        error.textContent
      )
    if (doc.documentElement.localName !== "svg") return "missing SVG root"
  }
  // Keep the equality gate exact, but distinguish subpixel geometry
  // drift from a change that also affects the painted image.
  const differences = []
  for (const attr of ["width", "height", "viewBox"]) {
    const [a, b] = docs.map((d) => d.documentElement.getAttribute(attr))
    if (a !== b) differences.push(attr + " " + a + " vs " + b)
  }
  for (const e of model.edges) {
    const [a, b] = docs.map((d) => d.getElementById(e.id)?.getAttribute("d"))
    if (!a || a !== b) {
      differences.push("path " + e.id + " " + a + " vs " + b)
      break
    }
  }
  const pixels = await Promise.all(
    [svg, actual].map(async (s) => {
      // Image documents cannot access the host page's font face set.
      if (fallback)
        s = s.replace(
          /<svg[^>]*>/,
          (start) =>
            start +
            "<style>@font-face{font-family:Inter;src:url(" +
            fallback +
            ")}</style>"
        )
      const img = new Image()
      img.src = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(s)
      await img.decode()
      const canvas = document.createElement("canvas")
      canvas.width = img.naturalWidth
      canvas.height = img.naturalHeight
      const ctx = canvas.getContext("2d")
      ctx.drawImage(img, 0, 0)
      return new Uint32Array(
        ctx.getImageData(0, 0, canvas.width, canvas.height).data.buffer
      )
    })
  )
  if (
    pixels[0].length !== pixels[1].length ||
    pixels[0].some((v, i) => pixels[1][i] !== v)
  )
    differences.push("pixel mismatch")
  return differences.join(", ")
}

const dir = mkdtempSync(join(tmpdir(), "apollon-browser-"))
let browser
try {
  const binary = join(dir, "render")
  execFileSync("go", ["build", "-o", binary, "./cmd/render"], { cwd: root })
  const args = []
  // Match fractional advances on both platforms. Linux Chromium still
  // rounds the ink bounds of each glyph outwards when computing getBBox().
  const linux = process.platform === "linux"
  if (linux) args.push("-pixel-aligned-ink")
  const bundle = await build({
    entryPoints: [join(lib, "dist/index.js")],
    platform: "browser",
    format: "iife",
    globalName: "Editor",
    bundle: true,
    define: { "process.env.NODE_ENV": '"production"' },
    write: false,
  })
  browser = await chromium.launch({
    args: linux ? ["--font-render-hinting=none"] : [],
  })
  const page = await browser.newPage()
  // The bundle runs entirely in intercepted local requests.
  await page.route("**/*", (route) => {
    const path = new URL(route.request().url()).pathname
    if (path === "/")
      return route.fulfill({
        contentType: "text/html",
        body: '<!doctype html><body><script src="/bundle.js"></script></body>',
      })
    if (path === "/bundle.js")
      return route.fulfill({
        contentType: "application/javascript",
        body: bundle.outputFiles[0].text,
      })
    if (path.startsWith("/assets/"))
      return route.fulfill({ path: join(lib, "dist/assets", basename(path)) })
    return route.abort()
  })
  await page.goto("http://localhost/")
  // Give edge text the same measurement face as the exported SVG. An
  // otherwise unstyled host page inherits the OS default serif font.
  await page.addStyleTag({
    content: 'body { font-family: "Apollon Inter", Inter, sans-serif }',
  })
  const {
    values: { suite, artemis, pdf, font },
  } = parseArgs({
    options: {
      suite: { type: "string", default: "all" },
      artemis: { type: "string" },
      pdf: { type: "boolean" },
      font: { type: "string", multiple: true, default: [] },
    },
  })
  assert(
    [
      "regression",
      "structures",
      "artemis",
      "review",
      "labels",
      "layout",
      "routes",
      "all",
    ].includes(suite)
  )
  if (suite === "artemis")
    assert(artemis, "--suite artemis requires --artemis <checkout>")
  const legacyInputs = new Map()
  const groups = new Map()
  const { types, validate } = validator()
  const fallbacks = new Map()
  if (["all", "regression", "labels"].includes(suite)) {
    groups.set("labels", labelCases(fixtures(), validate, fallbacks))
    if (artemis) {
      const fixture = join(
        artemis,
        "src/test/javascript/spec/helpers/sample/modeling/test-models/class-diagram.json"
      )
      groups.set(
        "migrated-labels",
        await migratedLabels(
          page,
          JSON.parse(readFileSync(fixture, "utf8")),
          validate
        )
      )
    }
  }
  if (["all", "regression", "review"].includes(suite)) {
    const original = fixtures()
    groups.set("review", reviewCases(original, validate))
    if (suite !== "review") {
      const derived = variants(original, fallbacks)
      assert.equal(derived.size, 335)
      groups.set("fixtures", original)
      groups.set("variants", derived)
      groups.set("regression", regressionCases(original))
    }
  }
  if (["regression", "all", "review"].includes(suite)) {
    const imported = new Map()
    for (const [name, raw] of legacyCases()) {
      imported.set(name, await importLegacyCase(page, legacyInputs, name, raw))
    }
    groups.set("legacy", imported)
  }
  if (artemis && ["regression", "artemis", "all"].includes(suite))
    groups.set("artemis", await artemisCases(page, artemis, legacyInputs))
  if (suite === "all" || suite === "layout")
    groups.set("layout", layoutCases(fixtures(), validate))
  if (["all", "layout", "routes"].includes(suite))
    groups.set("routes", routeCases(fixtures(), validate))
  if (suite === "all" || suite === "structures")
    groups.set("structures", structures(types, validate))
  const input = join(dir, "model.json")
  const file = join(dir, "diagram.pdf")
  console.log("Chromium", browser.version())
  for (const [group, cases] of groups) {
    let errors = 0,
      edges = 0,
      pdfs = 0,
      expectedErrors = 0
    assert(cases.size > 0)
    for (const [name, model] of cases) {
      const legacy =
        (group === "artemis" || group === "legacy") && legacyInputs.get(name)
      writeFileSync(input, JSON.stringify(legacy || model))
      try {
        const family = fallbacks.get(name)
        const fallback = family && join(root, "testdata/fonts", family + ".ttf")
        const svgArgs = fallback
          ? [...args, "-font", fallback, "-strict-glyphs"]
          : args
        const actual = execFileSync(binary, [...svgArgs, input], {
          encoding: "utf8",
          timeout: 20000,
        })
        if (legacy) {
          const reference = join(dir, "imported.json")
          writeFileSync(reference, JSON.stringify(model))
          assert.equal(
            actual,
            execFileSync(binary, [...args, reference], { encoding: "utf8" }),
            "native legacy SVG differs from editor-imported v4"
          )
          if (pdf) {
            const renderPDF = (path) =>
              execFileSync(binary, [...args, "-format", "pdf", path], {
                timeout: 20000,
                maxBuffer: 16000000,
              })
            assert(
              renderPDF(input).equals(renderPDF(reference)),
              "native legacy PDF differs from editor-imported v4"
            )
          }
        }
        const mismatch = await page.evaluate(compare, {
          model,
          actual,
          migrated: group === "artemis" || group === "migrated-labels",
          fallback:
            fallback &&
            "data:font/ttf;base64," + readFileSync(fallback).toString("base64"),
        })
        if (pdf) {
          checkPDF(binary, args, input, file, fallback, font)
          pdfs++
          if (fallback) expectedErrors++
        }
        if (mismatch) throw Error(mismatch)
      } catch (e) {
        errors++
        console.error(name, e.message)
      }
      edges += model.edges.length
    }
    console.log(
      group,
      cases.size - errors,
      "of",
      cases.size,
      "exact,",
      edges,
      "connectors,",
      pdfs,
      "PDFs checked",
      expectedErrors,
      "expected missing glyph errors"
    )
    if (errors) process.exitCode = 1
    else if (pdf) {
      assert.equal(
        expectedErrors,
        Array.from(cases.keys()).filter((name) => fallbacks.has(name)).length
      )
      assert.equal(pdfs, cases.size)
    }
  }
} finally {
  await browser?.close()
  rmSync(dir, { recursive: true, force: true })
}
