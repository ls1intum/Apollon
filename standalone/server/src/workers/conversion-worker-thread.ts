// Side-effect import: installs jsdom + Inter font registration + browser-API
// shims before anything touches `window`/`document` or the apollon library.
// Runs in its own thread so those globals never leak into the main process.
import "./jsdom-shims.js"
import { readFileSync } from "node:fs"
import { parentPort } from "node:worker_threads"
import pdfMake from "pdfmake/build/pdfmake.js"
import { Canvas, loadImage } from "canvas"
import type { UMLModel } from "@tumaet/apollon"
import { ConversionService } from "../services/conversion-service.js"
import { INTER_FACES, interFacePath } from "./interFonts.js"
import { InvalidModelGeometryError } from "../services/node-geometry.js"
import { RENDER_LIMITS } from "../services/render-limits.js"

export type ConversionFormat = "svg" | "png" | "pdf"

export type ConversionOptions = {
  scale?: number
  embedFonts?: boolean
}

type WorkerRequest = ConversionOptions & {
  id: number
  model: UMLModel
  format: ConversionFormat
}

type WorkerResponse =
  | { id: number; ok: true; mime: string; data: string | Uint8Array }
  | { id: number; ok: false; error: string; code?: string }

const PNG_MIN_SCALE = 1
const PNG_MAX_SCALE = 4
const PNG_DEFAULT_SCALE = 2

const service = new ConversionService()

// pdfmake draws SVG text in the first family of its `font-family` that it has
// registered, and in its bundled Roboto otherwise. Register the Inter faces the
// layout was measured with, so the PDF shows the editor's font at the editor's
// widths.
pdfMake.addVirtualFileSystem(
  Object.fromEntries(
    Object.values(INTER_FACES).map((face) => [
      face,
      readFileSync(interFacePath(face)).toString("base64"),
    ])
  )
)
pdfMake.setFonts({ Inter: INTER_FACES })

// Skia (the SVG rasterizer behind @napi-rs/canvas) lays down ~20% less ink than
// a browser for the same Inter glyphs — it does no stem darkening — so PNG text
// reads thinner than the editor/SVG. A hairline same-colour stroke calibrated
// against the browser (≈0.0156em) restores the weight at both 400 and 700. This
// is a raster-only concern; the vector SVG/PDF are served unchanged.
const STEM_DARKEN_EM = 0.0156

// The library's compat export is already portable (CSS variables, relative units
// and dominant-baseline all resolved). For PNG the raster needs the target pixel
// size (upscaling a natural-size bitmap blurs text) and the stem-darkening above.
function prepareForPng(svg: string, width: number, height: number): string {
  const doc = new DOMParser().parseFromString(svg, "image/svg+xml")
  doc.documentElement.setAttribute("width", String(width))
  doc.documentElement.setAttribute("height", String(height))

  doc.querySelectorAll("text").forEach((text) => {
    const fill = text.getAttribute("fill") || "#000000"
    if (fill === "none") return
    const fontSize = parseFloat(text.getAttribute("font-size") ?? "16") || 16
    text.setAttribute("stroke", fill)
    text.setAttribute("paint-order", "stroke")
    text.setAttribute("stroke-linejoin", "round")
    text.setAttribute("stroke-width", String(STEM_DARKEN_EM * fontSize))
    text.querySelectorAll("tspan").forEach((tspan) => {
      const tspanSize = parseFloat(tspan.getAttribute("font-size") ?? "")
      if (tspanSize)
        tspan.setAttribute("stroke-width", String(STEM_DARKEN_EM * tspanSize))
    })
  })

  return new XMLSerializer().serializeToString(doc)
}

async function render({
  format,
  model,
  scale,
  embedFonts,
}: WorkerRequest): Promise<{ mime: string; data: string | Uint8Array }> {
  // PDF and PNG already have the Inter faces registered in this worker.
  const { svg, clip } = await service.convertToSvg(
    model,
    format === "svg" && embedFonts !== false
  )

  // Bound the output size: a diagram spanning an enormous area would otherwise
  // allocate a matching bitmap or page. Reported as a 422 via the geometry code.
  const area = clip.width * clip.height
  if (!Number.isFinite(area) || area > RENDER_LIMITS.maxPixels) {
    throw new InvalidModelGeometryError(
      `Diagram is too large to render (${Math.ceil(clip.width)}×${Math.ceil(clip.height)}px).`
    )
  }

  if (format === "svg") {
    return { mime: "image/svg+xml", data: svg }
  }

  if (format === "png") {
    const requested = Number.isFinite(scale)
      ? Math.min(PNG_MAX_SCALE, Math.max(PNG_MIN_SCALE, scale as number))
      : PNG_DEFAULT_SCALE
    // Lower the scale rather than fail when the bitmap would exceed the cap.
    const factor =
      area > 0
        ? Math.min(requested, Math.sqrt(RENDER_LIMITS.maxPixels / area))
        : requested
    const width = Math.ceil(clip.width * factor)
    const height = Math.ceil(clip.height * factor)
    const image = await loadImage(
      Buffer.from(prepareForPng(svg, width, height))
    )
    const canvas = new Canvas(width, height)
    const ctx = canvas.getContext("2d")
    // Flatten onto white — a transparent PNG reads as black in most viewers.
    ctx.fillStyle = "#ffffff"
    ctx.fillRect(0, 0, width, height)
    ctx.drawImage(image, 0, 0, width, height)
    return { mime: "image/png", data: canvas.toBuffer("image/png") }
  }

  const doc = pdfMake.createPdf({
    content: [{ svg }],
    pageSize: { width: clip.width, height: clip.height },
    pageMargins: 0,
    defaultStyle: { font: "Inter" },
  })
  return {
    mime: "application/pdf",
    data: new Uint8Array(await doc.getBuffer()),
  }
}

parentPort?.on("message", async (message: WorkerRequest) => {
  let response: WorkerResponse
  try {
    const { mime, data } = await render(message)
    response = { id: message.id, ok: true, mime, data }
  } catch (error) {
    const code = (error as { code?: string })?.code
    response = {
      id: message.id,
      ok: false,
      error:
        error instanceof Error ? error.stack || error.message : String(error),
      ...(code ? { code } : {}),
    }
  }
  parentPort?.postMessage(response)
})
