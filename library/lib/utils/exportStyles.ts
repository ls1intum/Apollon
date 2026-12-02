import baseCss from "@xyflow/react/dist/base.css?inline"
import componentsCss from "../../../packages/ui/dist/components.css?inline"
import appCss from "@/styles/app.css?inline"
import {
  diagramFaceOf,
  hasDiagramGlyph,
  type DiagramFace,
} from "@/fonts/diagramFace"
import { FONT_FAMILY } from "@/fontStack"
import {
  DIAGRAM_ELEMENT_SELECTOR,
  shouldRenderElement,
  type ExportFilterOptions,
} from "./exportUtils"

/**
 * Layout CSS the off-screen export mount needs to be self-contained, so a
 * consumer rendering headlessly never has to import `@tumaet/apollon/style.css`
 * for the export to be correct.
 *
 * The load-bearing rule is React Flow's `base.css` `.react-flow__node {
 * position: absolute }`: Apollon positions each connection `<Handle>` with an
 * inline `left/top: "X%"` (see `DefaultNodeWrapper`), and a percentage offset
 * resolves against the nearest *positioned* ancestor. React Flow sets the
 * node's transform/size inline but not `position` — that comes only from
 * `base.css`. Without it `.react-flow__node` is `position: static`, the handle
 * `%` offsets resolve against the wrong box, React Flow's on-mount
 * `getBoundingClientRect` handle measurement is wrong, and edges route through
 * the node boxes (the symptom reported for browser/Playwright exports). The
 * same `base.css` also positions `.react-flow__viewport/.react-flow__edges`,
 * which the `getBoundingClientRect`-based bounds math in `exportUtils` relies on.
 *
 * `app.css` adds `.apollon-canvas { flex: 1; ... }` so the canvas fills the
 * 4000×4000 mount container.
 *
 * The @tumaet/ui `components.css` (design tokens + embed-safe primitive styles,
 * Tailwind-/Preflight-free and asset-free) is concatenated too, so a headless
 * mount resolves the same `--apollon-*` tokens app.css relies on without
 * `@import`-ing it from app.css (which must stay `@import`-free, below).
 *
 * WARNING: `app.css` is inlined verbatim into this lazy chunk. It must stay
 * free of `@font-face`, `url(...)`, and `@import`, or those assets leak into
 * this chunk (the Inter font is shipped separately, see fonts/diagramFont.ts).
 *
 * Reached only via a dynamic `import()` in `exportModelAsSvg`, so Rollup emits
 * it as its own chunk and these ~26 KB of CSS-as-string stay out of the main
 * bundle.
 */
export const EXPORT_LAYOUT_CSS = `${baseCss}\n${componentsCss}\n${appCss}`

/**
 * Inspect the actual SVG labels, including spans whose weight or slant differs
 * from the surrounding text. The export gives these labels the diagram font.
 * Reading the rendered labels also picks up generated text, such as stereotypes.
 */
export const renderedDiagramFaces = (
  container: HTMLElement,
  options?: ExportFilterOptions
): DiagramFace[] => {
  const faces = new Map<string, DiagramFace>()
  for (const label of container.querySelectorAll(
    ".react-flow__viewport text"
  )) {
    if (!shouldRenderElement(label.closest(DIAGRAM_ELEMENT_SELECTOR), options))
      continue
    const text = document.createTreeWalker(label, NodeFilter.SHOW_TEXT)
    while (text.nextNode()) {
      if (!hasDiagramGlyph(text.currentNode.textContent ?? "")) continue
      const { fontStyle, fontWeight } = getComputedStyle(
        text.currentNode.parentElement!
      )
      const face = diagramFaceOf(
        `${fontStyle} ${fontWeight} 16px ${FONT_FAMILY}`
      )!
      faces.set(`${face.style}/${face.weight}`, face)
    }
  }
  return [...faces.values()]
}
