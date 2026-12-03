import { dirname, resolve } from "node:path"
import { fileURLToPath } from "node:url"
import type { Plugin } from "vite"

// Cross-package source resolution shared by the Storybook vitest config
// (vitest.config.storybook.ts). vite.config.ts keeps its OWN inline copy of this
// logic on purpose: importing a sibling module from vite.config crashes Vite's
// esbuild config loader in the CI Playwright container, so the two must be kept
// in sync by hand. This file lives at the package root (not under build/, which
// is gitignored) so it is committed and present on a fresh checkout.
const here =
  typeof __dirname !== "undefined"
    ? __dirname
    : dirname(fileURLToPath(import.meta.url))

// Resolve the editor library and design system from source so Storybook gets
// real HMR + Fast Refresh on their components.
export const apollonAliases = [
  { find: "assets", replacement: resolve(here, "assets") },
  { find: "@tumaet/apollon", replacement: resolve(here, "../../library/lib") },
  { find: "@tumaet/ui", replacement: resolve(here, "../../packages/ui/src") },
]

const libraryRoot = `${resolve(here, "../../library").replace(/\\/g, "/")}/`
const libRoot = resolve(here, "../../library/lib")
const webappRoot = resolve(here, "src")

// Match the webapp resolver so static imports and lazy assets both resolve
// relative to the workspace that imports them.
export const apollonAliasResolver: Plugin = {
  name: "apollon-alias-resolver",
  enforce: "pre",
  async resolveId(source, importer) {
    if (!source.startsWith("@/")) return null
    const root =
      importer?.replace(/\\/g, "/").startsWith(libraryRoot) === true
        ? libRoot
        : webappRoot
    return this.resolve(resolve(root, source.slice(2)), importer, {
      skipSelf: true,
    })
  },
}
