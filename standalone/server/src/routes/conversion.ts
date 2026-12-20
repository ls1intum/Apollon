import { Hono, type Context } from "hono"
import { compress } from "hono/compress"
import type { UMLModel } from "@tumaet/apollon"
import type { AppEnv } from "../http/env.js"
import {
  ConversionResource,
  QueueFullError,
} from "../resources/conversion-resource.js"
import { Errors } from "../http/errors.js"
import type { ConversionFormat } from "../workers/conversion-worker-thread.js"
import { SERVER_VERSION } from "../version.js"
import { assertRenderableModel } from "../services/render-limits.js"

interface Deps {
  /**
   * Lazy provider for the shared `ConversionResource`. Returning the same
   * instance on every call gives the converter + embed routes one worker
   * thread and one render queue; lazy construction keeps suites that never
   * render from spawning the worker.
   */
  getResource: () => ConversionResource
}

function parseModel(body: unknown): UMLModel | undefined {
  const raw =
    body && typeof body === "object" && "model" in body
      ? (body as { model: unknown }).model
      : body
  if (typeof raw === "string") {
    // A stringified model — return undefined (→ 400) on malformed JSON rather
    // than letting the SyntaxError surface as a 500.
    try {
      return JSON.parse(raw) as UMLModel
    } catch {
      return undefined
    }
  }
  if (raw && typeof raw === "object") return raw as UMLModel
  return undefined
}

export function mountConversionRoutes({ getResource }: Deps): Hono<AppEnv> {
  const router = new Hono<AppEnv>()

  const convert = (format: ConversionFormat) => async (c: Context<AppEnv>) => {
    const contentType = c.req.header("content-type")?.split(";")[0]?.trim()
    if (contentType?.toLowerCase() !== "application/json") {
      throw Errors.unsupportedMediaType()
    }
    let body: unknown
    try {
      body = await c.req.json()
    } catch {
      body = undefined
    }
    const model = parseModel(body)
    if (!model) {
      return c.json({ error: "Model must be defined!" }, 400)
    }
    // Reject oversized or implausible models before they take a queue slot.
    assertRenderableModel(model)

    const options =
      format === "png"
        ? {
            scale: Number(
              c.req.query("scale") ?? (body as { scale?: number })?.scale
            ),
          }
        : {
            embedFonts:
              format === "svg" && c.req.query("embedFonts") !== "false",
          }

    try {
      const { mime, data } = await getResource().render(format, model, options)
      c.header("cache-control", "no-store")
      c.header("content-type", mime)
      // The result is a download, never a page: keep browsers from sniffing it
      // into something else or giving it any capabilities.
      c.header("x-content-type-options", "nosniff")
      c.header("content-security-policy", "default-src 'none'; sandbox")
      // The worker hands back a Node `Buffer` (a `Uint8Array`) or a string;
      // both are valid Response bodies at runtime, but Hono's `c.body` Data
      // type wants `Uint8Array<ArrayBuffer>`, so widen the Buffer's nominal
      // buffer type without copying.
      const out =
        typeof data === "string" ? data : (data as Uint8Array<ArrayBuffer>)
      return c.body(out, 200)
    } catch (error) {
      // Queue saturation is transient — surface it as a typed 503 (with a
      // Retry-After header) through the shared error handler.
      if (error instanceof QueueFullError) throw Errors.rendererBusy()
      throw error
    }
  }

  // Health check for the clients of the converter (Artemis shows `version` on its admin health page).
  router.get("/converter/status", (c) =>
    c.json({ status: "OK", version: SERVER_VERSION }, 200)
  )
  router.post(
    "/converter/svg",
    compress({ contentTypeFilter: /^image\/svg\+xml/i }),
    convert("svg")
  )
  router.post("/converter/png", convert("png"))
  router.post("/converter/pdf", convert("pdf"))

  return router
}
