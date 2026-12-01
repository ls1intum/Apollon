---
id: install
title: Install
description: Install @tumaet/apollon and its peer dependencies — React host vs non-React host.
---

# Install

:::info Requires React 19
Apollon renders on React 19 (`react` / `react-dom` `^19`). On React 18 the
install fails with an `ERESOLVE` peer error — upgrade your host to React 19 first.
:::

```sh
npm install @tumaet/apollon
```

npm 7+, pnpm 8+, and Bun install the five required peers automatically, so the
one-liner is all most setups need. Yarn never installs peers; the per-host
commands below list them explicitly (use them with Yarn, or whenever you want
to pin the peer versions yourself).

## React hosts

You already have `react` and `react-dom` — add the remaining peers:

```sh
npm install @tumaet/apollon @xyflow/react yjs y-protocols
```

```tsx
import { Apollon } from "@tumaet/apollon"
import "@tumaet/apollon/editor.css"
```

The `<Apollon>` component, hooks, and provider render on the React you already
have — see [React](/library/embedding/react).

## Non-React hosts (Angular, Vue, Svelte, vanilla)

Install all five peers. The API is imperative —
`new ApollonEditor(container, options)` — and the editor renders its own React
tree inside the container, so your own code never imports React:

```sh
npm install @tumaet/apollon \
  react react-dom \
  @xyflow/react \
  yjs y-protocols
```

```ts
import { ApollonEditor } from "@tumaet/apollon"
import "@tumaet/apollon/editor.css"
```

## Stylesheet and font

`@tumaet/apollon/editor.css` holds the editor's styles and nothing else. Diagram
text is measured and drawn in Inter, which Apollon bundles: the editor loads the
faces a diagram uses when it first shows one — regular and bold, and italic
only for abstract elements and «include» / «extend». A page without an editor
downloads none of it, and nothing has to be copied into your build or served
separately. The faces arrive as lazy chunks of the package's JavaScript,
inlined as `data:` URLs, so a Content Security Policy needs `font-src data:`.

Apollon declares these faces under a family name of its own, `Apollon Inter`,
and measures diagrams only with them. That keeps every page, the Apollon server
and the exports on the same metrics. Your page's own fonts are left alone: if
it sets its interface in Inter, any build of it, the editor neither uses nor
overrides those faces. Don't declare `Apollon Inter` yourself.

A text-fitted size, such as a class widened to fit its longest attribute, is
saved into the diagram only once it was measured with those faces. If they
can't load (blocked by a Content Security Policy, say), the editor still draws
every label in full with a fallback font, but leaves the saved sizes as they
were rather than store widths that differ between browsers and systems.

`@tumaet/apollon/style.css` (before 5.6 the only stylesheet) still works. It
is `editor.css` plus all four faces inlined as `@font-face` rules, so every page
that loads it downloads about 290 KB of font, gzipped, whether it shows a
diagram or not. Prefer `editor.css`; `style.css` will be removed in the next
major release.

## Peer dependencies

| Peer            | Range     | Powers                                                |
| --------------- | --------- | ----------------------------------------------------- |
| `react`         | `^19.0.0` | the editor's rendering                                |
| `react-dom`     | `^19.0.0` | the editor's rendering                                |
| `@xyflow/react` | `^12.9.0` | the diagram canvas                                    |
| `yjs`           | `^13.6.0` | the document model, undo/redo, and live collaboration |
| `y-protocols`   | `^1.0.6`  | collaboration sync/awareness                          |

npm 7+, pnpm 8+, and Bun auto-install missing required peers; **Yarn never
does** — add them explicitly there.
Apollon externalizes every runtime dependency, so a host that already uses React
or Yjs shares a single instance with the editor instead of a private, possibly
mismatched copy — no duplicate payload, and no "Invalid hook call" or
cross-instance-document errors.

## Optional: PNG / PDF export

SVG and JSON export are built in. The PNG/PDF renderers (`@resvg/resvg-wasm`,
`jspdf`, `svg2pdf.js`) ship as **optional dependencies** of `@tumaet/apollon`,
so a normal install brings them in automatically; import them from
`@tumaet/apollon/export`. Add them explicitly only if you install with
`--omit=optional` (or an optional install was skipped):

```sh
npm install @resvg/resvg-wasm jspdf svg2pdf.js
```

See [Export](/library/api/export) for usage and the per-bundler wasm setup (PNG
needs the resvg wasm; PDF needs nothing extra).

## No bundler (CDN)

On the CDN path, esm.sh resolves and serves the peers from the import URL
automatically — there is nothing extra to load. See
[Vanilla JS / CDN](/library/embedding/vanilla).

## Type definitions

Types ship with the package (`dist/index.d.ts`). Requires TypeScript 5.0+ with `moduleResolution: "bundler" | "node16" | "nodenext"`.
