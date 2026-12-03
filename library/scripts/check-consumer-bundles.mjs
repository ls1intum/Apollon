import assert from "node:assert/strict"
import { createRequire } from "node:module"
import { stdout } from "node:process"
import { fileURLToPath } from "node:url"
import { build } from "esbuild"

const libraryRoot = fileURLToPath(new URL("../", import.meta.url))
const probes = [
  { entry: "model", symbol: "UMLDiagramType", maxBytes: 5_000 },
  { entry: "model", symbol: "importDiagram", maxBytes: 20_000 },
  { entry: "", symbol: "ApollonEditor", maxBytes: 1_550_000 },
]
// The previous 1.78 MB combined ceiling included a 228 kB font payload.
// Keep that allowance for executable code and budget the four lazy faces
// separately now that exports also embed italic text.
const maxEditorFontBytes = 365_000
const fontChunk = /^dist\/inter-(400|700)-(normal|italic)-[\w-]+\.js$/

for (const { entry, symbol, maxBytes } of probes) {
  const packageName = ["@tumaet/apollon", entry].filter(Boolean).join("/")
  const { metafile } = await build({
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
    metafile: true,
  })
  let bytes = 0
  let fontBytes = 0
  for (const output of Object.values(metafile.outputs)) {
    const source = output.entryPoint
    if (
      !entry &&
      source &&
      fontChunk.test(source) &&
      Object.keys(output.inputs).length === 1 &&
      source in output.inputs
    ) {
      fontBytes += output.bytes
    } else {
      bytes += output.bytes
    }
  }
  stdout.write(`${packageName} (${symbol}): ${bytes} / ${maxBytes} bytes\n`)
  assert(bytes <= maxBytes, `${packageName} (${symbol}) exceeded its budget`)
  if (!entry) {
    stdout.write(
      `Editor lazy font payload: ${fontBytes} / ${maxEditorFontBytes} bytes\n`
    )
    assert(
      fontBytes <= maxEditorFontBytes,
      "The editor's lazy font payload exceeded its budget"
    )
  }
}

const fromLibrary = createRequire(new URL("../package.json", import.meta.url))
const fromReactFlow = createRequire(fromLibrary.resolve("@xyflow/react"))
assert.equal(
  fromLibrary.resolve("@xyflow/system"),
  fromReactFlow.resolve("@xyflow/system"),
  "Apollon and its React Flow peer must resolve the same @xyflow/system"
)
