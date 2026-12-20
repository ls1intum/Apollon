// Run after pnpm build. Measure the compiled worker without HTTP overhead.
// The reference uses the browser scheduler and layout stylesheet in the
// same simulated DOM as the worker.
import "../dist/src/workers/jsdom-shims.js"
import { ApollonEditor } from "@tumaet/apollon"
import { once } from "node:events"
import { readFileSync, readdirSync } from "node:fs"
import { Worker } from "node:worker_threads"
import { ConversionService } from "../dist/src/services/conversion-service.js"

const fixtures = new URL("../../webapp/tests/fixtures/", import.meta.url)
const files = readdirSync(fixtures).filter((file) => file.endsWith(".json"))
const service = new ConversionService()
const worker = new Worker(
  new URL("../dist/src/workers/conversion-worker-thread.js", import.meta.url)
)
let id = 0

async function render(model, format) {
  worker.postMessage({ id: ++id, model, format })
  const [result] = await once(worker, "message")
  if (!result.ok) throw new Error(result.error)
  return result.data
}

function median(values) {
  const sorted = values.toSorted((a, b) => a - b)
  const mid = Math.floor(sorted.length / 2)
  return sorted.length % 2 ? sorted[mid] : (sorted[mid - 1] + sorted[mid]) / 2
}

try {
  const reference = []
  const svg = []
  const pdf = []
  for (const file of files) {
    const model = JSON.parse(readFileSync(new URL(file, fixtures), "utf8"))
    const start = performance.now()
    const expected = await ApollonEditor.exportModelAsSvg(
      service.prepareModel(structuredClone(model)),
      { svgMode: "compat" }
    )
    const beforeSvg = performance.now()
    const actual = await render(model, "svg")
    const beforePdf = performance.now()
    if (actual !== expected.svg) throw new Error(`SVG mismatch in ${file}`)
    const document = await render(model, "pdf")
    const end = performance.now()
    if (Buffer.from(document.subarray(0, 5)).toString() !== "%PDF-") {
      throw new Error(`Invalid PDF for ${file}`)
    }
    reference.push(beforeSvg - start)
    svg.push(beforePdf - beforeSvg)
    pdf.push(end - beforePdf)
  }
  process.stdout.write(
    `Matched ${files.length} SVGs and rendered ${pdf.length} PDFs.\n`
  )
  for (const [label, times] of Object.entries({ reference, svg, pdf })) {
    process.stdout.write(`${label} median ${median(times).toFixed(1)} ms\n`)
  }
} finally {
  await worker.terminate()
}
