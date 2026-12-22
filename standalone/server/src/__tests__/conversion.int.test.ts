import { describe, it, expect, beforeAll, afterAll } from "vitest"
import request from "supertest"
import { once } from "node:events"
import { Worker } from "node:worker_threads"
import { existsSync, readFileSync, readdirSync } from "node:fs"
import path from "node:path"
import { pathToFileURL } from "node:url"
import { buildApp } from "../http/app.js"
import { loadConfig } from "../config.js"
import { SERVER_VERSION } from "../version.js"
import { getRedis } from "./setup.js"
import {
  ConversionResource,
  QueueFullError,
} from "../resources/conversion-resource.js"

// Drive the COMPILED worker — the real production artifact. Running it in its
// own thread keeps the jsdom globals it installs out of this shared test
// process (vitest runs with isolate:false). Needs a prior server build; CI
// builds before the test runs.
const workerPath = path.resolve(
  import.meta.dirname,
  "../../dist/src/workers/conversion-worker-thread.js"
)
const fixturePath = path.resolve(
  import.meta.dirname,
  "../../../webapp/tests/fixtures/class-diagram.json"
)
const loadModel = () => JSON.parse(readFileSync(fixturePath, "utf8"))

type WorkerResult =
  | { id: number; ok: true; mime: string; data: string | Uint8Array }
  | { id: number; ok: false; error: string }

function renderViaWorker(
  model: unknown,
  format: "svg" | "png" | "pdf"
): Promise<WorkerResult> {
  const worker = new Worker(workerPath)
  return new Promise<WorkerResult>((resolve, reject) => {
    worker.once("message", resolve)
    worker.once("error", reject)
    worker.postMessage({ id: 1, model, format })
  }).finally(() => void worker.terminate())
}

const isPdf = (b: Buffer) => b.subarray(0, 5).toString("latin1") === "%PDF-"
const isPng = (b: Buffer) =>
  b.subarray(0, 8).equals(Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]))

const asBuffer = (res: request.Response) => res.body as Buffer
const collectBinary = (
  res: request.Response,
  cb: (e: null, b: Buffer) => void
) => {
  const chunks: Buffer[] = []
  res.on("data", (c: Buffer) => chunks.push(Buffer.from(c)))
  res.on("end", () => cb(null, Buffer.concat(chunks)))
}

describe("conversion worker", () => {
  it("has a compiled artifact to drive", () => {
    expect(
      existsSync(workerPath),
      `built worker missing at ${workerPath} — run \`pnpm --filter @tumaet/server build\` first`
    ).toBe(true)
  })

  it("renders a model to svg, png and pdf", async () => {
    const model = loadModel()

    const svg = await renderViaWorker(model, "svg")
    if (!svg.ok) throw new Error(svg.error)
    expect(svg.mime).toBe("image/svg+xml")
    expect(String(svg.data)).toContain('xmlns="http://www.w3.org/2000/svg"')

    const png = await renderViaWorker(model, "png")
    if (!png.ok) throw new Error(png.error)
    expect(png.mime).toBe("image/png")
    expect(isPng(Buffer.from(png.data as Uint8Array))).toBe(true)

    const pdf = await renderViaWorker(model, "pdf")
    if (!pdf.ok) throw new Error(pdf.error)
    expect(pdf.mime).toBe("application/pdf")
    expect(isPdf(Buffer.from(pdf.data as Uint8Array))).toBe(true)
  })

  it("keeps every fixture connector, including mid-side handles, in the compiled worker", async () => {
    const worker = new Worker(workerPath)
    try {
      const fixtures = path.dirname(fixturePath)
      for (const file of readdirSync(fixtures).filter((name) =>
        name.endsWith(".json")
      )) {
        const model = JSON.parse(
          readFileSync(path.join(fixtures, file), "utf8")
        )
        if (!model.edges.length) continue
        const response = once(worker, "message")
        worker.postMessage({ id: 1, model, format: "svg", embedFonts: false })
        const [result] = (await response) as [WorkerResult]
        if (!result.ok) throw new Error(file + ": " + result.error)
        for (const edge of model.edges) {
          expect
            .soft(
              String(result.data).includes(`id="${edge.id}"`),
              `${file} missing ${edge.id}`
            )
            .toBe(true)
        }
      }
    } finally {
      await worker.terminate()
    }
  })

  it("refuses to return a partial SVG for an unresolvable connector", async () => {
    const model = loadModel()
    model.edges[0].targetHandle = "unknown-side"
    const result = await renderViaWorker(model, "svg")
    expect(result.ok).toBe(false)
    if (!result.ok)
      expect(result.error).toContain(
        `Could not render connector "${model.edges[0].id}"`
      )
  })

  it("draws PDF text in the editor's Inter faces, italic included", async () => {
    // An abstract class and method render in italic, so all four faces occur.
    const model = loadModel()
    const abstractClass = model.nodes.find(
      (node: { type: string }) => node.type === "class"
    )
    abstractClass.data.isAbstract = true
    abstractClass.data.methods[0].isAbstract = true

    const pdf = await renderViaWorker(model, "pdf")
    if (!pdf.ok) throw new Error(pdf.error)

    // Embedded subsets are named `ABCDEF+<PostScript name>`.
    const fonts = new Set(
      [
        ...Buffer.from(pdf.data as Uint8Array)
          .toString("latin1")
          .matchAll(/\/BaseFont\s*\/[A-Z]{6}\+([\w-]+)/g),
      ].map(([, name]) => name)
    )
    expect([...fonts].sort()).toEqual([
      "Inter-Bold",
      "Inter-BoldItalic",
      "Inter-Italic",
      "Inter-Regular",
    ])
  })

  it("measures text with all four Inter faces", async () => {
    // Abstract text is measured in italic; without the italic faces the canvas
    // would measure it in another face than the editor and size the box apart.
    const shimUrl = pathToFileURL(
      path.resolve(import.meta.dirname, "../../dist/src/workers/jsdom-shims.js")
    ).href
    const worker = new Worker(
      `const { parentPort } = require("node:worker_threads")
       import(${JSON.stringify(shimUrl)})
         .then(() => import("canvas"))
         .then(({ GlobalFonts }) => parentPort.postMessage(
           GlobalFonts.families.find((f) => f.family === "Inter")?.styles ?? []
         ))`,
      { eval: true }
    )
    try {
      const styles = await new Promise<{ weight: number; style: string }[]>(
        (resolve, reject) => {
          worker.once("message", resolve)
          worker.once("error", reject)
        }
      )
      expect(
        styles.map(({ weight, style }) => `${style} ${weight}`).sort()
      ).toEqual(["italic 400", "italic 700", "normal 400", "normal 700"])
    } finally {
      await worker.terminate()
    }
  })
})

describe("POST /api/converter", () => {
  let app: ReturnType<typeof buildApp>

  beforeAll(async () => {
    // The resource resolves the worker from its own dir, which under vitest is
    // src/ (no built .js); point it at the dist artifact instead.
    process.env.CONVERTER_WORKER_PATH = workerPath
    const redis = await getRedis()
    app = buildApp({ config: loadConfig(), redis, autoLogging: false })
  })
  afterAll(() => {
    delete process.env.CONVERTER_WORKER_PATH
  })

  it("reports its status and the server version", async () => {
    const res = await request(app).get("/api/converter/status")
    expect(res.status).toBe(200)
    expect(res.headers["content-type"]).toMatch(/application\/json/)
    expect(res.body).toEqual({ status: "OK", version: SERVER_VERSION })
    expect(SERVER_VERSION).toMatch(/^\d+\.\d+\.\d+/)
  })

  it("returns svg for a valid model", async () => {
    const res = await request(app)
      .post("/api/converter/svg")
      .send({ model: loadModel() })
      .buffer(true)
      .parse(collectBinary)
    expect(res.status).toBe(200)
    expect(res.headers["content-type"]).toMatch(/image\/svg\+xml/)
    expect(asBuffer(res).toString("utf8")).toContain(
      'xmlns="http://www.w3.org/2000/svg"'
    )
  })

  it("negotiates SVG compression and preserves the standalone font data by default", async () => {
    const download = (encoding: string, query = "") =>
      request(app)
        .post("/api/converter/svg" + query)
        .set("Accept-Encoding", encoding)
        .send(loadModel())
        .buffer(true)
        .parse(collectBinary)
        .expect(200)
    const full = await download("gzip;q=0, identity")
    const compressed = await download("gzip")
    expect(full.headers["content-encoding"]).toBeUndefined()
    expect(full.headers.vary).toMatch(/Accept-Encoding/i)
    expect(compressed.headers["content-encoding"]).toBe("gzip")
    expect(asBuffer(compressed).equals(asBuffer(full))).toBe(true)
    expect(asBuffer(full).toString()).toContain("@font-face")
    const compact = await download("identity", "?embedFonts=false")
    const svg = asBuffer(compact).toString()
    expect(svg).not.toContain("@font-face")
    expect(svg).toContain("Animal")
    expect(svg).toContain("edge-inheritance-dog-animal")
    expect(svg).toBe(
      asBuffer(full)
        .toString()
        .replace(/<style[^>]*>\s*@font-face[\s\S]*?<\/style>/, "")
    )
    expect(asBuffer(await download("identity")).equals(asBuffer(full))).toBe(
      true
    )
  })

  it.each(["svg", "pdf", "png"])(
    "renders each identical %s request independently",
    async (format) => {
      let renders = 0
      const resource = {
        render: async () => ({ mime: "text/plain", data: String(++renders) }),
      } as unknown as ConversionResource
      const api = buildApp({
        config: loadConfig(),
        redis: await getRedis(),
        autoLogging: false,
        conversionResource: resource,
      })
      const model = loadModel()
      const convert = () =>
        request(api)
          .post("/api/converter/" + format)
          .send(model)
          .expect(200)
      const pair = await Promise.all([convert(), convert()])
      const results = [...pair, await convert()]
      expect(results.map((res) => res.text).sort()).toEqual(["1", "2", "3"])
      for (const res of results) {
        expect(res.headers["cache-control"]).toBe("no-store")
      }
    }
  )

  it("returns png for a valid model", async () => {
    const res = await request(app)
      .post("/api/converter/png")
      .send({ model: loadModel() })
      .buffer(true)
      .parse(collectBinary)
    expect(res.status).toBe(200)
    expect(res.headers["content-type"]).toMatch(/image\/png/)
    expect(isPng(asBuffer(res))).toBe(true)
  })

  it("returns pdf for a valid model", async () => {
    const res = await request(app)
      .post("/api/converter/pdf")
      .send({ model: loadModel() })
      .buffer(true)
      .parse(collectBinary)
    expect(res.status).toBe(200)
    expect(res.headers["content-type"]).toMatch(/application\/pdf/)
    expect(isPdf(asBuffer(res))).toBe(true)
  })

  it("rejects a request without a model", async () => {
    const res = await request(app)
      .post("/api/converter/svg")
      .send({ model: null })
    expect(res.status).toBe(400)
  })

  it("rejects a malformed stringified model with 400, not 500", async () => {
    const res = await request(app)
      .post("/api/converter/svg")
      .send({ model: "{ not valid json" })
    expect(res.status).toBe(400)
  })

  it("requires a JSON request", async () => {
    const res = await request(app)
      .post("/api/converter/svg")
      .set("Content-Type", "text/plain")
      .send(JSON.stringify({ model: loadModel() }))
    expect(res.status).toBe(415)
    expect(res.body.error).toBe("UNSUPPORTED_MEDIA_TYPE")
  })

  it("rejects an oversized diagram with 422 before it is queued", async () => {
    const model = loadModel()
    model.nodes[0].width = 1e7
    const res = await request(app).post("/api/converter/svg").send({ model })
    expect(res.status).toBe(422)
    expect(res.body.error).toBe("INVALID_PARAMS")
  })

  it("rejects a diagram whose rendered area exceeds the cap with 422", async () => {
    const model = loadModel()
    const node = model.nodes[0]
    node.width = node.height = 20_000
    node.measured = { width: 20_000, height: 20_000 }
    const res = await request(app).post("/api/converter/png").send({ model })
    expect(res.status).toBe(422)
    expect(res.body.message).toMatch(/too large/)
  })

  it("rejects a connector to an unknown handle with 422, not 500", async () => {
    const model = loadModel()
    model.edges[0].targetHandle = "unknown-side"
    const res = await request(app).post("/api/converter/svg").send({ model })
    expect(res.status).toBe(422)
    expect(res.body.error).toBe("INVALID_PARAMS")
    expect(res.body.message).toContain(model.edges[0].id)
  })

  it("exports a diagram that still has a connector to a deleted node", async () => {
    const model = loadModel()
    model.edges[0].target = "deleted"
    const res = await request(app)
      .post("/api/converter/svg")
      .send({ model })
      .buffer(true)
      .parse(collectBinary)
    expect(res.status).toBe(200)
    const svg = asBuffer(res).toString("utf8")
    expect(svg).not.toContain(`id="${model.edges[0].id}"`)
    expect(svg).toContain(`id="${model.edges[1].id}"`)
  })

  it("marks renders as plain downloads", async () => {
    const res = await request(app)
      .post("/api/converter/svg")
      .send({ model: loadModel() })
    expect(res.headers["x-content-type-options"]).toBe("nosniff")
    expect(res.headers["content-security-policy"]).toContain(
      "default-src 'none'"
    )
  })

  it("maps a full queue to a typed 503 RENDERER_BUSY with Retry-After", async () => {
    const busy = {
      render: () =>
        Promise.reject(new QueueFullError("Conversion queue is full")),
    } as unknown as ConversionResource
    const redis = await getRedis()
    const busyApp = buildApp({
      config: loadConfig(),
      redis,
      autoLogging: false,
      conversionResource: busy,
    })
    const res = await request(busyApp)
      .post("/api/converter/svg")
      .send({ model: loadModel() })
    expect(res.status).toBe(503)
    expect(res.body.error).toBe("RENDERER_BUSY")
    expect(res.headers["retry-after"]).toBe("2")
    expect(res.headers["cache-control"]).toBe("no-store")
  })
})
