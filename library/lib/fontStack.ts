/**
 * The diagram text font stack — single source of truth for the measured,
 * rendered, and exported font (must stay byte-identical across all three, or
 * the editor measures one face and renders another and nodes overlap).
 *
 * It leads with `Apollon Inter`: the Inter faces Apollon bundles, under a
 * family name of their own, so a host page's own Inter — another build, or only
 * some of its faces — can never stand in for them and change how diagrams
 * measure. `Inter` follows for renderers that register the font by its real
 * name (resvg, jsPDF, the conversion server's canvas). See
 * `lib/fonts/diagramFont.ts`.
 *
 * Dependency-free leaf module on purpose: `MultilineText` / `svgTextLayout` read
 * these at import-init, and `constants.ts` transitively imports those via the
 * node SVGs — defining the stack here (and re-exporting from `constants.ts`)
 * keeps it initialised first, avoiding a temporal-dead-zone crash on the cycle.
 */
export const FONT_FAMILY =
  '"Apollon Inter", Inter, system-ui, Avenir, Helvetica, Arial, sans-serif'

/** The family Apollon declares its bundled Inter faces under. */
export const DIAGRAM_FONT_FAMILY = "Apollon Inter"

/** Canvas `measureText` / rendered text size for diagram labels, in CSS px. */
export const DEFAULT_FONT_SIZE = 16
