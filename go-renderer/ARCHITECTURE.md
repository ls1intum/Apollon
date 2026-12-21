# Maintaining the native renderer

Start at [Options.Render](render.go). Both export formats use the same v4 parser, geometry, routes, text measurements and drawing order. The public entry points accept model JSON. The CLI and the loopback benchmark server call these entry points.

## Where a change belongs

| Stage    | Responsibility                                                                                                                     | Main files                                                                                                                         |
| -------- | ---------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| Input    | Decode the envelope, enforce limits and version, normalize historical v4 representations and validate diagram membership           | [model.go](model.go), [compatibility.go](compatibility.go), [notation.go](notation.go), [edge_registry.go](edge_registry.go)       |
| Geometry | Register a node's size, drawing function, port shape and optional extra ink. Resolve parent offsets and measure before routing     | [registry.go](registry.go), [nodes.go](nodes.go), [bounds.go](bounds.go)                                                           |
| Labels   | Fit lines to the shape, measure each row once and use the same positions for bounds and drawing                                    | [node_labels.go](node_labels.go), [wrapping.go](wrapping.go), [typography.go](typography.go)                                       |
| Routing  | Produce a path for each edge in model coordinates, then resolve interface orientations                                             | [solve.go](solve.go), [components.go](components.go)                                                                               |
| Drawing  | Apply CSS rounding after routing. Include labels and decorations in the viewBox, paint parents before children and draw edges last | [render.go](render.go), [edges.go](edges.go), [label.go](label.go)                                                                 |
| PDF      | Read the renderer's internal SVG vocabulary, write vector paths and embed font subsets with Unicode mappings                       | [pdf.go](pdf.go), [pdf_svg.go](pdf_svg.go), [pdf_paths.go](pdf_paths.go), [pdf_text.go](pdf_text.go), [pdf_fonts.go](pdf_fonts.go) |

Keep layout and painting v4-only. [legacy.go](legacy.go) and [legacy_edges.go](legacy_edges.go) import historical inputs before normal validation. Preserve object enumeration order, nested member IDs and the distinction between absolute and parent-relative coordinates. The generator reads the four type and handle maps from the [editor importer](../library/lib/utils/versionConverter.ts). Run `go generate` after changing those maps. Put compatibility decisions for the resulting v4 records in [compatibility.go](compatibility.go). For example, the presence of the old manual-layout flag indicates migrated endpoints, even when its value is false.

## Adding a diagram type

1. Add the diagram to the editor's [diagram types](../library/lib/types/DiagramType.ts) and its elements to the [model records](../library/lib/modelElementTypes.ts). Run `pnpm --filter @tumaet/apollon gen:schema` at the repository root. Review the v4 schema diff.
2. Install HarfBuzz's `hb-shape`. Run `go generate .` inside `go-renderer`. Commit the updated [layout_gen.go](layout_gen.go). The [generator](tools/layoutgen) extracts identifiers, parent types, handles, geometry, routing parameters, swatches and Inter metrics. If an editor expression changes form, teach the generator that form and test the failure case. Avoid hand edits to generated data.
3. Add a `notations` entry using the generated identifiers. Specify allowed nodes and whether straight edges store only interior points. Register each new node once in `nodeDefinitions`. Reuse an existing measurement or drawing function when the geometry matches. Reserve `shared` for annotations valid in every notation.
4. Register each relationship in `edgeDefinitions` with its diagram, annotation, marker and line style. Use `noAnnotation` explicitly when the editor ignores an imported caption. Decode structured fields once during normalization. Implement any custom shape, port geometry, label placement and edge markers. Include ink outside a node's box in its extent. If drawing needs a new SVG primitive, implement it in the PDF reader and add a vector PDF test. Check a narrow label, a nested node if applicable and every new relationship.
5. Check in small v4 examples under [testdata/models](testdata/models) covering each new identifier. Use unique filenames across this directory and the webapp fixtures. Add a `symbols` entry and a label probe in [diagrams.mjs](tools/diagrams.mjs). Update the expected counts in [check-browser.mjs](tools/check-browser.mjs) and the [README](README.md#routing-and-validation). Keep existing probes stable when extending the seeded sequence.
6. Run the [native and browser checks](README.md#routing-and-validation). Inspect the first differing path or viewBox before investigating pixel differences. Add a focused Go test for the underlying rule and a browser case in [review-cases.mjs](tools/review-cases.mjs), [label-cases.mjs](tools/label-cases.mjs), [layout-cases.mjs](tools/layout-cases.mjs) or [route-cases.mjs](tools/route-cases.mjs). Give Unicode examples a stable name and specify the required fallback next to the text.

## Routing invariants

- [Placement](placement.go), [seats](seats.go) and [terminals](terminals.go) choose sides, distribute ports and construct candidates. Directions point out of the node at **both** ends. A pinned side and ratio constrain the endpoint throughout the search.
- [Manual routing](router.go) projects saved endpoints and repairs moved legs. Keep authored bends where both legs can still leave the nodes outwards.
- [Self-loops](loop.go) participate in route refinement. A named handle can lie a pixel outside the node, while a pin is on the border. Align both stubs on a shared side and use the same obstacle search as other edges when a loop conflicts with a node or neighbor.
- [The solver](solve.go) sorts and compacts candidate slices once before retries. Always retain the shortened slice. The discarded tail contains zero values that would create a spurious port at the origin.
- [Joint search](joint.go) uses the [lattice](lattice.go) to score paths and avoid walls. If a preferred turn is blocked, try the editor's aligned bend only when all three legs are clear. Otherwise relax the turn while retaining the pins. An exhausted search can connect two aligned, facing ports through an enclosure as a last resort. A search budget error must propagate.
- [Refinement](refine.go) considers interactions with other routes. For a side proposal, count crossings strictly inside both segments. For completed routes, include arrivals at a bend and take the higher count across the two orientations. Test an isolated edge first, then a group where occupancy and traversal order matter.

## Export geometry

Use the editor's compatibility SVG as the reference. Keep shape extents separate from routing obstacles. For example, the BPMN annotation's bracket extends beyond its node on three sides and its backing rectangle ends one pixel before the right edge. Swimlane headers contribute both unrotated and rotated ink. The browser reports the node-local bounding rectangle in single precision before the exporter adds the node offset.

[Component layout](components.go) computes the space left by the icon and stereotype, then positions the fitted name. A deployment node gets one underline spanning the combined text block, even when it wraps to several lines. [Bounds](bounds.go) defers that line until the outer viewport is known because the browser quantizes the scaled font size. An imported title box can be shorter than the editor's resize minimum and have no space for a description.

## Text and fonts

Keep a node's fitted lines, font weight and ink extents together in `labelLayout`. Compute the baseline once for each row so painting and bounds use the same position. Share the [line breaking rules](wrapping.go) across shapes. If the editor measures a member in a different style than it paints, document the distinction and test a label at the width threshold.

[Typography](typography.go) owns simple-label eligibility, the generated Inter measurements and the full shaping path. [PDF text](pdf_text.go) uses the same advances and placement rules. Inter takes precedence in both formats, even for spaces next to fallback glyphs. Keep mutable shaping state local to a conversion. Test changes with both formats, including an accented pair, a combining sequence and a right-to-left label. Verify font updates against HarfBuzz and check copied PDF text as well as appearance. The bidi segmenter supplies embedding levels. Reorder runs once per line while retaining the logical rune ranges used for PDF text selection. The pinned go-text revision preserves positioning for accented pairs. Rerun those tests when updating it.

PDF readers can use either the logical label in `ActualText` or the font's `ToUnicode` map when searching and copying. Map each cluster once, even when a mark is painted separately. The same outline can represent different text in different clusters. Preserve those distinctions when assigning character codes and subsetting the font. [PDF text tests](pdf_bidi_test.go) check the glyph mappings, extracted labels and visual placement separately.

## Quality checks

The [workflow](../.github/workflows/go-renderer.yml) runs the race detector, vet, Staticcheck on both Go modules and a cyclomatic complexity limit of 25 per handwritten production function. It runs these additional checks from `go-renderer` without race instrumentation.

```sh
go test -run '^$' -fuzz '^FuzzPinnedRoute$' -fuzztime=15s .
go test -run '^$' -fuzz '^FuzzLabel$' -fuzztime=15s .
APOLLON_CHECK_PERFORMANCE=1 go test -count=1 -v -run '^TestPerformanceBudgets$' -benchtime=500ms .
```

[Performance budgets](performance_test.go) use three samples per fixture and format. The median time, allocated bytes and allocation count must each fit the budget. The time limits allow for shared CI runners. For changes to the hot path, compare repeated `-benchmem` runs on the same machine and explain any budget adjustment in the PR.
