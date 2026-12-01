import { defineConfig, type Plugin } from "vite"
import react from "@vitejs/plugin-react"
import dts from "vite-plugin-dts"
import { resolve } from "path"
import { readFileSync } from "fs"
import type {
  ExtractorMessage,
  IExtractorInvokeOptions,
} from "@microsoft/api-extractor"

// vite-plugin-dts rolls the .d.ts up with @microsoft/api-extractor, which has no
// release for the project's TypeScript major yet. It therefore analyses with its
// own older bundled TypeScript and prints a "consider upgrading API Extractor"
// notice on every entry point. The rolled .d.ts is correct regardless, so drop
// that one non-actionable console notice (the "using bundled version X" preamble
// is left as-is). Remove this once api-extractor supports the project's TS major.
const dtsInvokeOptions: IExtractorInvokeOptions = {
  messageCallback(message: ExtractorMessage) {
    if (message.messageId === "console-compiler-version-notice") {
      message.handled = true
    }
  },
}

// The bundled Inter woff2 is base64-inlined into style.css (and index.js via
// `?inline`), so the SIL Open Font License binary ships inside our artifacts.
// The OFL requires its license text to travel with the font, so emit it into
// dist as a sibling file.
function emitFontLicense(): Plugin {
  return {
    name: "apollon-emit-font-license",
    apply: "build",
    generateBundle() {
      this.emitFile({
        type: "asset",
        fileName: "LICENSE-InterFont",
        source: readFileSync(
          resolve(__dirname, "lib/assets/fonts/LICENSE-InterFont"),
          "utf8"
        ),
      })
    },
  }
}

// `style.css` carries the Inter faces as base64 `@font-face` rules, so every
// page of a host that loads it downloads the whole font. Emit a font-free copy
// beside it, `editor.css`: hosts that load that one get the faces from the
// editor, which registers only those a diagram uses (lib/fonts/diagramFont.ts).
// Fails the build if the two ever stop differing by exactly the font rules.
function emitEditorStylesheet(): Plugin {
  const FONT_FACE = /@font-face\s*\{[^}]*\}/g
  return {
    name: "apollon-emit-editor-stylesheet",
    apply: "build",
    // After Vite's CSS plugin, which adds style.css to the bundle.
    enforce: "post",
    generateBundle(_, bundle) {
      const style = Object.values(bundle).find(
        (asset) =>
          asset.type === "asset" && asset.fileName === "assets/style.css"
      )
      if (!style || style.type !== "asset") {
        this.error("assets/style.css was not emitted")
      }
      const css = String(style.source)
      const fontFaces = css.match(FONT_FACE) ?? []
      const editorCss = css.replace(FONT_FACE, "")
      if (fontFaces.length === 0 || /@font-face|data:font\//.test(editorCss)) {
        this.error(
          `editor.css must be style.css without its ${fontFaces.length} @font-face rules`
        )
      }
      this.emitFile({
        type: "asset",
        fileName: "assets/editor.css",
        source: editorCss,
      })

      // The woff2 faces may only sit in their own lazy chunks (and the legacy
      // style.css). Anywhere else — the main entry, a shared chunk — every
      // page that imports the editor would download the font again.
      const faceChunk = /^inter-\d+-(?:normal|italic)-[\w-]+\.js$/
      // A woff2 file starts with "wOF2", base64 "d09GMg".
      const woff2Data = "data:font/woff2;base64,d09GMg"
      const leaked = Object.values(bundle)
        .filter(
          (output) =>
            output.type === "chunk" &&
            !faceChunk.test(output.fileName) &&
            output.code.includes(woff2Data)
        )
        .map((output) => output.fileName)
      if (leaked.length > 0) {
        this.error(`woff2 font data outside a face chunk: ${leaked.join(", ")}`)
      }
    },
  }
}

// Single build pass — `dist/{index,internals,export,model}.js`.
//
// EVERY runtime dependency a consumer can install from `@tumaet/apollon` is
// externalized: the React family (react / react-dom / @xyflow/react), the UI
// primitives (Base UI, lucide), @dnd-kit, zustand, @chenglou/pretext, and
// the CRDT singletons (yjs / y-protocols). The host's bundler resolves and
// de-duplicates them and gets full SBOM attribution for each — instead of a
// minified copy inlined into one chunk and invisible to supply-chain tooling.
//
// This is the only published shape: `import { ApollonEditor } from
// "@tumaet/apollon"` for bundler hosts of any framework (Angular, Vue, Svelte —
// e.g. Artemis), and `import { Apollon } from "@tumaet/apollon"` for React
// hosts. Both render on the host's single React copy — one entry, no per-host or
// inlined build variants. CDN / no-bundler users load it via a CDN that resolves
// the peers (e.g. esm.sh); the React family / xyflow / yjs / y-protocols are
// declared as required peerDependencies.
//
// `@tumaet/ui` (Apollon's private, unpublishable design-system package) and its
// styling utilities (cmdk / class-variance-authority / clsx / tailwind-merge)
// stay BUNDLED — a consumer cannot install them, so they are not externalized.

// React-family peers — externalized so the editor renders on the host's single
// React 19 copy. (The React Compiler, target "19", emits `import { c } from
// "react/compiler-runtime"`, kept external so it resolves to the consumer's
// React 19, not a bundled copy.)
const REACT_PEERS = [
  "react",
  "react-dom",
  "react/jsx-runtime",
  "react/jsx-dev-runtime",
  "react/compiler-runtime",
  "react-dom/client",
  "@xyflow/react",
  // Routing uses low-level coordinate helpers not re-exported by React Flow.
  // The exact compatible system package is a direct dependency.
  "@xyflow/system",
]

// `@tumaet/apollon` declares in `dependencies`, externalized like the peers
// above. Base UI + lucide are imported both directly AND through the bundled
// `@tumaet/ui`, so externalizing them here also de-duplicates @tumaet/ui's copy.
// Base UI + zustand use subpath regexes (`@base-ui/react/menu`,
// `zustand/middleware`) — Rollup treats subpaths as distinct ids, so an exact
// specifier would still inline them.
const RUNTIME_DEPS = [
  /^@base-ui\/react(\/.*)?$/,
  "lucide-react",
  /^@dnd-kit\//,
  /^zustand(\/.*)?$/,
  "@chenglou/pretext",
]

// The edge-routing Worker imports enums and edge helpers from @xyflow/system,
// whose single entry also imports d3-zoom and d3-drag for pan and zoom. d3-zoom
// declares no `sideEffects`, so the bundler keeps the whole pan/zoom stack —
// d3-transition, d3-interpolate, d3-color — in a Worker that only computes
// geometry. Nothing the Worker runs calls into d3, so its bundle treats d3 as
// side-effect free and drops it. Mirrored in standalone/webapp/vite.config.ts.
const D3_MODULE =
  /[\\/]node_modules[\\/](?:\.pnpm[\\/][^\\/]+[\\/]node_modules[\\/])?d3-[^\\/]+[\\/]/

// Pure routing kernel loaded by a module Worker. It contains no JSX and must not
// receive React Refresh's browser-only `window` preamble in Vite dev mode.
const ROUTING_KERNEL =
  /library\/lib\/(?:utils\/geometry\/|utils\/(?:edgeUtils|connectionModes)\.ts|edges\/Connection\.ts)/

export default defineConfig({
  worker: {
    rolldownOptions: {
      treeshake: {
        moduleSideEffects: (id: string) =>
          D3_MODULE.test(id) ? false : undefined,
      },
    },
  },
  // Runtime assets emitted by the published library (notably the geometry
  // Worker) must resolve beside dist/index.js in whichever host installs the
  // package, never from that host application's `/assets` root.
  base: "./",
  plugins: [
    react({
      exclude: ROUTING_KERNEL,
      babel: { plugins: [["babel-plugin-react-compiler", { target: "19" }]] },
    }),
    dts({
      include: ["lib"],
      // vite-plugin-dts 5 renamed `rollupTypes` → `bundleTypes`: bundle every
      // entry into one self-contained .d.ts via @microsoft/api-extractor.
      bundleTypes: {
        // api-extractor otherwise leaves @tumaet/ui external; bundle it so the
        // rolled .d.ts is self-contained (no dependency on the private workspace
        // package).
        bundledPackages: ["@tumaet/ui"],
        // Silence api-extractor's non-actionable TS-version notice (see above).
        invokeOptions: dtsInvokeOptions,
      },
      // The JS build aliases @tumaet/ui to its TS source so the runtime inlines
      // into dist. For TYPES, resolve the package's published declarations (via
      // package.json `exports#types`) instead, so the rolled-up .d.ts doesn't
      // inline raw .ts source.
      aliasesExclude: [/^@tumaet\/ui/],
    }),
    // style.css and the lazy font chunks base64-inline Inter — OFL clause 2
    // requires the license to travel with the artifact.
    emitFontLicense(),
    emitEditorStylesheet(),
  ],
  build: {
    copyPublicDir: false,
    outDir: "dist",
    emptyOutDir: true,
    cssCodeSplit: false,
    // Library mode inlines every asset as a `data:` URL whatever this limit
    // says, so the woff2 files end up in style.css's `@font-face` rules and, one
    // per face, in lazy chunks the editor imports when a diagram needs that face
    // (lib/fonts/interFaces.ts). Stated explicitly for fonts so a Vite change to
    // that behaviour can't quietly emit files the published CSS can't resolve.
    assetsInlineLimit: (filePath) =>
      /\.woff2?($|\?)/.test(filePath) ? true : undefined,
    lib: {
      entry: {
        index: resolve(__dirname, "lib/index.tsx"),
        internals: resolve(__dirname, "lib/internals.ts"),
        export: resolve(__dirname, "lib/export/index.ts"),
        model: resolve(__dirname, "lib/model.ts"),
      },
      formats: ["es"],
      cssFileName: "style",
    },
    rollupOptions: {
      // The `@tumaet/apollon/export` renderers are optionalDependencies the
      // consumer installs — keep them (and resvg's `?url` wasm subpath) external
      // so they never enter any published chunk; the lazy `import()`s in
      // lib/export resolve them from the host's node_modules.
      //
      // yjs is a CRDT whose runtime relies on module-level singletons
      // (`instanceof AbstractType`, shared Doc/transaction state). A bundled copy
      // would be a second, private Yjs that can't interoperate with the host's —
      // wasted bytes and a correctness hazard for hosts that already use Yjs.
      // Keep it (and the y-protocols helpers built on it) external so the host
      // provides exactly one instance; declared as a required peerDependency.
      external: [
        /^@resvg\/resvg-wasm/,
        "jspdf",
        "svg2pdf.js",
        "yjs",
        /^y-protocols(\/.*)?$/,
        ...REACT_PEERS,
        ...RUNTIME_DEPS,
      ],
      output: {
        assetFileNames: "assets/[name][extname]",
        entryFileNames: "[name].js",
        // The `<Apollon>` component and hooks ship from the main entry. Mark
        // only the `index` chunk `"use client"` (Rollup strips source-level
        // directives, so re-add it here) so React Server Component / Next.js App
        // Router consumers can import the component without re-wrapping it; the
        // `internals` / `export` chunks stay directive-free.
        banner: (chunk) => (chunk.name === "index" ? '"use client";' : ""),
      },
    },
    // Vite 8 minifies with Oxc, which drops `debugger` by default, so no `drop`
    // needed.
    minify: true,
  },
  resolve: {
    alias: {
      "@": resolve(__dirname, "lib"),
      // Consume the shared UI package from source so the published dist stays
      // self-contained (@tumaet/ui is inlined — never externalized — because it
      // is private and unpublishable).
      "@tumaet/ui": resolve(__dirname, "../packages/ui/src"),
    },
  },
})
