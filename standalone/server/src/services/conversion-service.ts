import {
  ApollonEditor,
  importDiagram,
  type UMLModel,
  type SVG,
} from "@tumaet/apollon"
import { findUnsupportedLabels } from "./glyph-coverage.js"
import { assertValidNodeGeometry } from "./node-geometry.js"

export class ConversionService {
  private normalizeModelForServerRender = (model: UMLModel): UMLModel => {
    return {
      ...model,
      edges: (model.edges ?? []).map((edge, index) => ({
        ...edge,
        id:
          edge.id ??
          `${edge.source ?? "source"}-${edge.target ?? "target"}-${index}`,
        sourceHandle: edge.sourceHandle ?? "right",
        targetHandle: edge.targetHandle ?? "left",
        data: {
          ...(edge.data ?? {}),
          points: edge.data?.points ?? [],
        },
      })),
    }
  }

  prepareModel(model: UMLModel): UMLModel {
    const imported = importDiagram(model)
    // Fail loud on corrupt geometry rather than fabricate a wrong-sized box in a
    // graded export (relayed to a 422 via the worker — see conversion-resource).
    assertValidNodeGeometry(imported)
    return this.normalizeModelForServerRender(imported)
  }

  convertToSvg = async (model: UMLModel, embedFonts = true): Promise<SVG> => {
    const normalizedModel = this.prepareModel(model)
    // Integrity signal for grading: text outside the bundled Latin Inter renders
    // in a fallback face and may not match the student's editor. Surface it so a
    // grader can review such a submission rather than trust a divergent image.
    const unsupported = findUnsupportedLabels(normalizedModel)
    if (unsupported.length > 0) {
      // eslint-disable-next-line no-console
      console.warn(
        `[apollon-export] ${unsupported.length} label(s) contain glyphs outside ` +
          `the bundled font and may not match the editor`
      )
    }

    const svgExport = (await ApollonEditor.exportModelAsSvg(normalizedModel, {
      svgMode: "compat",
      headless: true,
      embedFonts,
    })) as SVG

    if (
      typeof svgExport?.svg === "string" &&
      typeof svgExport.clip?.width === "number" &&
      typeof svgExport.clip?.height === "number"
    ) {
      return svgExport
    }
    throw new Error("Failed to extract SVG: invalid export format")
  }
}
