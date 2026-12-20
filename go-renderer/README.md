# Native Go SVG renderer

This experimental module turns Apollon v4 JSON into SVG. It runs without a browser, React, jsdom, Node.js or a result cache. The existing TypeScript server continues to handle production exports, including PNG and PDF.

## Render a diagram

Use the Go version in [go.mod](go.mod). From this directory, run

```sh
go run ./cmd/render ../standalone/webapp/tests/fixtures/flowchart.json > /tmp/flowchart.svg
```

The Go API is `diagram.Render(raw)` or `diagram.Options{Fonts: fonts, StrictGlyphs: true}.Render(raw)`. Both return SVG bytes and an error. Pass the JSON model directly or place it in a `model` field as an object or JSON string. The renderer rejects unsupported versions, diagram types, node types and relationship types. Inputs are limited to 4 MiB, 1,000 nodes and 2,000 edges.

| Model type        | [Example input](../standalone/webapp/tests/fixtures/) |
| ----------------- | ----------------------------------------------------- |
| ClassDiagram      | class-diagram.json                                    |
| UseCaseDiagram    | use-case-diagram.json                                 |
| ActivityDiagram   | activity-diagram.json                                 |
| ObjectDiagram     | object-diagram.json                                   |
| Flowchart         | flowchart.json                                        |
| PetriNet          | petri-net.json                                        |
| ReachabilityGraph | reachability-graph.json                               |
| SyntaxTree        | syntax-tree.json                                      |

For local benchmarks, run `go run ./cmd/render -listen 127.0.0.1:8080` and POST JSON to `/api/converter/svg?embedFonts=false`. The benchmark endpoint has no authentication. Keep it on loopback and use trusted inputs.

## Text and fonts

Latin-1 measurements use generated Inter advances and kerning. For mixed scripts the renderer normalizes text for measurement, resolves bidirectional runs and shapes glyphs with go-text's HarfBuzz implementation. Wrapping and truncation use Unicode line and grapheme boundaries. The SVG retains text so it remains selectable.

Use `diagram.LoadFonts` or repeat `-font` for Inter and each required script fallback in preference order. TTF, OTF and TTC files are supported. For example, to check a model with Greek or Cyrillic labels, run

```sh
fonts=../standalone/server/assets/fonts
go run ./cmd/render -strict-glyphs \
  -font "$fonts/Inter-Regular.ttf" -font "$fonts/Inter-Bold.ttf" \
  -font "$fonts/Inter-Italic.ttf" ../standalone/webapp/tests/fixtures/class-diagram.json > /tmp/class.svg
```

With no font files, the renderer uses Go Regular for shaping beyond Latin-1. Missing graphemes get an estimated width of one em. Use `-strict-glyphs` to fail on missing coverage. Fonts are external, as with `embedFonts=false`. The viewer needs matching fonts for consistent glyphs and line lengths. Coverage alone cannot guarantee identical shaping across platforms.

Chromium on Linux can round the painted edges of glyphs outwards, affecting underlines and the exported viewBox. When targeting Linux Chromium with fractional advances (`--font-render-hinting=none`), use `-pixel-aligned-ink` or `Options.PixelAlignedInk` together with the font files. The browser check selects these settings on Linux. Default platform hinting can give different measurements.

## Routing and validation

The router handles distributed slots, pinned anchors, obstacle avoidance, manually placed bends, line jumps and self-loops. It follows the editor's choice of paths even when an opposite-side self-loop crosses its own node. [notation.go](notation.go) lists the supported node and edge types. The tests cover representative layouts and can’t guarantee a match for every editor option or input.

From this directory, run the Go tests and check the generated metrics. Regeneration and the drift check require `hb-shape` from HarfBuzz (`libharfbuzz-bin` on Ubuntu).

```sh
go test -race ./...
go vet ./...
go -C tools/layoutgen test ./...
go -C tools/layoutgen run . -check
```

After an intentional change to the editor's constants, handle definitions or Inter fonts, run `go generate .` and review [layout_gen.go](layout_gen.go). The generator reads the TypeScript sources and font files directly. The routing and drawing algorithms are maintained in Go.

The optional browser comparison uses the monorepo's JavaScript development dependencies. From the repository root, run

```sh
pnpm install --frozen-lockfile
pnpm build:lib
pnpm --filter @tumaet/webapp exec node node_modules/@playwright/test/cli.js install chromium
node go-renderer/tools/check-browser.mjs
```

The check exports each model through the live editor in Chromium and the Go CLI. It compares dimensions, viewBox, every connector path by ID and every rasterized pixel in the same browser. Inputs include the webapp fixtures, [additional models](testdata/models) and deterministic variants covering Unicode, colors, labels, obstacles, shifted nodes and all 16 self-loop side pairs. A missing connector fails the check even if both exports omitted it.
