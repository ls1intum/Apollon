import assert from "node:assert/strict"
import { createRequire } from "node:module"
import { stdout } from "node:process"
import { fileURLToPath } from "node:url"
import { build } from "esbuild"

const libraryRoot = fileURLToPath(new URL("../", import.meta.url))
const probes = [
  { entry: "model", symbol: "UMLDiagramType", maxBytes: 5_000 },
  { entry: "model", symbol: "importDiagram", maxBytes: 20_000 },
  { entry: "", symbol: "ApollonEditor", maxBytes: 1_780_000 },
]

for (const { entry, symbol, maxBytes } of probes) {
  const packageName = ["@tumaet/apollon", entry].filter(Boolean).join("/")
  const { outputFiles } = await build({
    stdin: {
      contents: `export { ${symbol} } from "${packageName}"`,
      resolveDir: libraryRoot,
    },
    bundle: true,
    format: "esm",
    minify: true,
    splitting: true,
    outdir: "consumer-bundle",
    write: false,
  })
  const bytes = outputFiles.reduce((sum, file) => sum + file.contents.length, 0)
  stdout.write(`${packageName} (${symbol}): ${bytes} / ${maxBytes} bytes\n`)
  assert(bytes <= maxBytes, `${packageName} (${symbol}) exceeded its budget`)
}

const fromLibrary = createRequire(new URL("../package.json", import.meta.url))
const fromReactFlow = createRequire(fromLibrary.resolve("@xyflow/react"))
assert.equal(
  fromLibrary.resolve("@xyflow/system"),
  fromReactFlow.resolve("@xyflow/system"),
  "Apollon and its React Flow peer must resolve the same @xyflow/system"
)
