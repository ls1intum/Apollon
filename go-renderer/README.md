# Native Go SVG and PDF renderer

This experimental module converts all 13 Apollon v4 diagram types to SVG and searchable vector PDF. It also reads historical v2 and v3 models in memory. It runs in pure Go without a browser, JavaScript, C bindings or a result cache. Production exports still use the TypeScript server.

See the [maintainer guide](ARCHITECTURE.md) for the rendering pipeline, routing rules and steps to add a diagram type.

## Render a diagram

Use the Go version in [go.mod](go.mod). From this directory, run

```sh
go run ./cmd/render ../standalone/webapp/tests/fixtures/flowchart.json > /tmp/flowchart.svg
go run ./cmd/render -format pdf testdata/models/20.json > /tmp/classes.pdf
```

Use `diagram.Render(raw)` for SVG and `diagram.RenderPDF(raw)` for PDF. Both methods are also available on `diagram.Options` and return `([]byte, error)`. Pass the JSON model directly or place it in a `model` field as an object or JSON string. The renderer rejects unsupported versions, diagram types, node types and relationship types. Inputs are limited to 4 MiB, 1,000 nodes and 2,000 edges.

| Model type           | [Example input](../standalone/webapp/tests/fixtures/) |
| -------------------- | ----------------------------------------------------- |
| ClassDiagram         | class-diagram.json                                    |
| UseCaseDiagram       | use-case-diagram.json                                 |
| ActivityDiagram      | activity-diagram.json                                 |
| ObjectDiagram        | object-diagram.json                                   |
| Flowchart            | flowchart.json                                        |
| PetriNet             | petri-net.json                                        |
| ReachabilityGraph    | reachability-graph.json                               |
| SyntaxTree           | syntax-tree.json                                      |
| CommunicationDiagram | communication-diagram.json                            |
| ComponentDiagram     | component-diagram.json                                |
| DeploymentDiagram    | deployment-diagram.json                               |
| BPMN                 | bpmn.json                                             |
| Sfc                  | sfc.json                                              |

For local benchmarks, run `go run ./cmd/render -listen 127.0.0.1:8080` and POST JSON to `/api/converter/svg?embedFonts=false` or `/api/converter/pdf`. The benchmark endpoint has no authentication. Keep it on loopback and use trusted inputs.

## Native viewers

`Options.RenderView(raw, dark)` returns the PDF page of `RenderPDF` with the position of each element, for viewers that highlight and select elements. `View.HitTest` finds the element at a point. The dark variant replaces black and white with the editor's dark theme. `Render` and `RenderPDF` do not collect regions. The [mobile module](mobile/README.md) builds this API as a library for iOS and Android.

## Vector PDF

`RenderPDF` uses the SVG geometry produced by the same layout pass as `Render`. A streaming lexer reads only this internal SVG vocabulary. There is no public endpoint for arbitrary SVG input. The writer emits vector paths, selectable text and Unicode mappings. One diagram unit maps to one PDF point, with proportional scaling for pages exceeding 14,400 points on either axis.

SVG references external fonts by default. Use `diagram.Options{EmbedInter: true}.Render(raw)` for a self-contained SVG. It embeds only the Inter faces the labels use, as the compressed WOFF2 files of the editor. A face is embedded as the complete TrueType file instead if a label needs an Inter character outside the editor's Latin, Greek and Cyrillic subset, such as `→`. Additional fallback families still need to be installed in the viewer.

Regular, bold, italic and bold italic use the exact Inter 4.001 files from [the TypeScript server](../standalone/server/src/workers/interFonts.ts). The [font files](fonts) and their [license](fonts/LICENSE-InterFont) ship with this standalone module because Go embeds files inside the module. Tests check the four files byte for byte. When updating Inter, copy all four files and the license from `../standalone/server/assets/fonts/` and regenerate the measurements. The compressed files are copies of `../library/lib/assets/fonts/inter-*.woff2`, also checked byte for byte. After running `gen:fonts` in the library, copy them again. If the script's character ranges changed, update `compressedInter` in [`svg_fonts.go`](svg_fonts.go).

The process shares immutable font data. Each PDF embeds only the glyphs it uses. Labels with contextual punctuation and complex scripts use OpenType shaping. Simple identifiers and member declarations use generated Inter advances and pair adjustments, verified against HarfBuzz. PDF rendering returns an error if no font covers a required glyph. For additional scripts, supply a licensed, embeddable font with TrueType outlines via `-font` or `Options.Fonts`. Color emoji fonts and CFF outlines are unsupported for PDF embedding.

## SVG text and fonts

SVG and PDF share a fast path for simple ASCII identifiers and member declarations. For other labels, including accented pairs such as `ÄV`, the renderer normalizes text for measurement, resolves bidirectional runs and shapes glyphs with go-text's HarfBuzz implementation. Wrapping and truncation use Unicode line and grapheme boundaries. The SVG retains text so it remains selectable.

Both formats always prefer the four bundled Inter faces. `diagram.LoadFonts` and repeated `-font` arguments add fallbacks after Inter, in preference order. TTF, OTF and TTC files are supported for layout. For example, to check a model with Japanese labels, supply a font covering those characters.

```sh
go run ./cmd/render -strict-glyphs -font /path/to/NotoSansJP-Regular.ttf model.json > /tmp/model.svg
```

Missing graphemes get an estimated width of one em. Use `-strict-glyphs` to fail on missing coverage. Fonts are external, as with `embedFonts=false`. The viewer needs matching fonts for consistent glyphs and line lengths. Coverage alone cannot guarantee identical shaping across platforms.

Chromium on Linux can round the painted edges of glyphs outwards, affecting underlines and the exported viewBox. When targeting Linux Chromium with fractional advances (`--font-render-hinting=none`), use `-pixel-aligned-ink` or `Options.PixelAlignedInk`. The browser check selects these settings on Linux. Default platform hinting can give different measurements.

## Routing and validation

The router handles distributed slots, pinned anchors, obstacle avoidance, manually placed bends, line jumps and self-loops. It follows the editor's choice of paths even when an opposite-side self-loop crosses its own node. When moved pins invalidate a saved bend, Go shifts the affected lane or inserts a detour to keep both terminal legs pointing outwards. Paths can differ from the editor when it doubles back over the same line, for example after a target moves behind its source or when aligned pins face the same direction. A blocked preferred turn triggers a search for a detour with the same pins. For an enclosed endpoint with no route, the editor's last resort can cross a wall between aligned, facing ports. Reaching a search limit returns an error. See [notation.go](notation.go) for node membership and [edge_registry.go](edge_registry.go) for relationship types, label rules, markers and line styles.

Both APIs and the CLI accept v2 arrays, v3 ID-keyed collections and v4 models. The importer projects legacy drawing data onto the internal v4 representation without storing a converted copy. It handles up to 10,000 legacy element records including class and object members. The normal node and connector limits still apply. The renderer does not migrate grading or editor metadata and must not be used to rewrite a submission.

V2 elements and connectors follow the editor’s ID ordering. Message arrays keep their authored order. The renderer recovers legacy messages in previously saved v4 files. It also recovers a BPMN data association when a sequence flow still carries the old spaced spelling and routing flag and touches a data object or store. The editor retires this legacy spelling on load to preserve later changes.

Migrated connectors retain their old endpoints even with `isManuallyLayouted: false`. Go projects those bends onto the current handles, accepts `objectName` in communication diagrams and resolves component children relative to their parent.

The compatibility target is the editor’s v4 export. V4 has no BPMN lane shape. A legacy lane becomes a named pool within its pool and keeps its ID, tasks, colors and position. Legacy messages use `name` and identify the sender. The importer converts them to `text` and the receiving end. A message without a direction uses the v3 default. Both legacy BPMN data association spellings produce data association connectors. Named class links retain the path and endpoint labels while ignoring the imported caption. A relationship’s extra `data.name` field has no visual effect. The v3 `Subsystem` visibility flag controls its header. Old v4 imports with unresolved legends, lanes, action table rows and transitions are also supported, including lanes and rows dragged out of their parent. A detached row becomes a table with a single row, and connectors to a folded row move to its table. A cleared v3 condition hides the transition bar. Explicit v4 choices take precedence. SFC conditions preserve legacy strings such as `true`, `0` and `null`. Only a nonempty object containing exclusively the recognized fields (string `displayName`, boolean `showBar` or `isNegated`) inside the label is interpreted as a structured condition. The [wire examples](testdata/sfc-conditions.json) are shared with the editor tests.

From this directory, run the Go tests and check the generated metrics. Regeneration and the drift check require `hb-shape` from HarfBuzz (`libharfbuzz-bin` on Ubuntu).

```sh
go test -race ./...
go vet ./...
go test -run '^$' -bench 'Benchmark(Render|PDF)' -benchmem
go -C tools/layoutgen test ./...
go -C tools/layoutgen run . -check
go -C tools/layoutgen test -tags=integration -count=1 .
```

To check every fixture with independent PDF tools, install Poppler, qpdf and HarfBuzz. The optional Devanagari test verifies that copying text recovers the original clusters.

```sh
APOLLON_CHECK_PDF=1 \
APOLLON_DEVANAGARI_FONT=/usr/share/fonts/truetype/noto/NotoSansDevanagari-Regular.ttf \
go test -count=1 -race ./...
```

The registry tests compare TypeScript records with the v4 schema and require fixtures for each diagram, node and connector. PDF tests check font identity, text extraction, page size, rounded geometry, rasterization, unsupported glyphs and concurrent rendering. For mixed-direction text they check the position of digits in a rasterized PDF and the logical label returned by text extraction. For SFC conditions the tests also check extracted text and look for the negation line in the rasterized PDF. Benchmarks include layout, conversion, subsetting and PDF serialization for each request. They exclude process startup and network overhead.

After an intentional change to the editor's model identifiers, palette, geometry, routing constants, [parent node types](../library/lib/utils/geometry/nodeGeometry.ts), handle definitions or Inter fonts, run `go generate .` and review [layout_gen.go](layout_gen.go). The generator reads the TypeScript sources and font files directly. The integration tests change stroke constants and the default font size in temporary copies, regenerate the data and inspect the resulting SVG geometry and text baselines. The routing and drawing algorithms are maintained in Go.

The browser comparison in CI uses the monorepo's JavaScript development dependencies. From the repository root, run

```sh
pnpm install --frozen-lockfile
pnpm build:lib
node go-renderer/tools/check-imports.mjs --artemis ../Artemis
pnpm --filter @tumaet/webapp exec node node_modules/@playwright/test/cli.js install chromium
node go-renderer/tools/check-browser.mjs --pdf --artemis ../Artemis
```

The separate `import-schema` job uses the built library and the [v4 JSON Schema](../library/schema/uml-model-4.schema.json). It validates 56 historical Artemis inputs and 17 local cases after import, checks IDs and references, and verifies that saving and reopening leaves the model unchanged. It runs without a browser or Go. The [historical editor examples](../library/tests/fixtures/historicalModels.ts) also have [explicit expectations](../library/tests/unit/historicalImport.test.ts) for lanes, task positions, detached shapes, header visibility, transition bars, row order and message direction.

Use the [Artemis revision pinned by CI](../.github/workflows/go-renderer.yml) for the 60 cross-repository examples. The runner gives Go the original 56 v2/v3 models and four v4 examples. It compares each legacy SVG and PDF byte for byte with Go rendering the editor’s v4 import, then checks the browser export. Omit `--artemis` to run the local corpus alone. Omit `--pdf` to skip PDF checks. With `--pdf`, CI runs qpdf on all 3,263 exports. For 30 cases it first verifies the missing-glyph error with Inter alone, then renders with a [test font](testdata/fonts). Repeat `--font <path>` to try additional PDF fallbacks before the test font.

Use `--suite routes` to run the 508 connector and self-loop examples from the layout suite separately. Use `--suite review` for 14 regressions covering pinned routes, enclosures, member colors and kerning plus 17 local import cases. These include the 13 historical and compatibility examples, SFC transitions and table rows, reachability graphs with color legends, v2 paint order and Petri net capacities. Together with the Artemis inputs they exercise historical models of all 13 diagram types. Use `--suite labels` for 206 cases covering wrapping, attribute styles, Unicode, relationship captions and SFC conditions. With `--artemis`, this suite includes two more cases that compare a migrated class relationship with and without a name.

| CI suite             | SVG comparisons | Inputs                                                                                                                                                                                               |
| -------------------- | --------------: | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--suite regression` |             897 | 208 label cases, 14 review cases, 17 local import cases, 125 fixtures, 335 variants, 130 position and label probes, eight Apollon examples, four v4 Artemis examples and 56 raw v2/v3 Artemis inputs |
| `--suite layout`     |           1,066 | 558 header, underline, whitespace, swimlane, metadata and SFC cases, 396 relationship label cases and 112 self-loops                                                                                 |
| `--suite structures` |           1,300 | 100 distinct trees per diagram type, with five to fourteen nodes each                                                                                                                                |

The [generator](tools/diagrams.mjs) validates the new trees against the v4 schema. It reconstructs adjacency from the emitted diagram, sorts child signatures recursively and chooses the least signature across all possible roots. Changing IDs, orientation, labels, node types, geometry or style cannot inflate the count. The generator focuses on trees. The regression suite also exercises loops, crossings, containers and manual bends.

The check exports each model through the live editor in Chromium and the Go CLI. It requires well-formed SVG from both implementations and compares dimensions, viewBox, every connector path by ID and every rasterized pixel in the same browser. Inputs include the webapp fixtures, [additional models](testdata/models) and deterministic variants covering Unicode, colors, labels, obstacles, shifted nodes and all 16 self-loop side pairs. A missing connector fails the check even if both exports omitted it.

The deployment fixture includes a legacy off-center handle on a four-port interface. The browser comparison uses the equivalent cardinal handle on the reference side to keep React Flow from discarding that edge. For fractional Artemis layouts the harness centers the browser viewport on a whole pixel at unit zoom. This prevents a race between initial fit and node measurement from changing half-pixel handle coordinates. Go receives the unmodified v4 model. The pixel comparison covers SVG. PDF rasterization can vary with font hinting and anti-aliasing in different viewers.
