# @tumaet/server

## 5.7.1

### Patch Changes

- [#939](https://github.com/ls1intum/Apollon/pull/939) [`ef79c68`](https://github.com/ls1intum/Apollon/commit/ef79c68ff0174772824afa8bb646486cbab580f3) Thanks [@krusche](https://github.com/krusche)! - Keep connectors attached to intermediate points on a node when exporting diagrams to SVG, PNG or PDF on a server. If a connector refers to a connection point that does not exist, the export now reports an error instead of leaving the connector out.

- [#936](https://github.com/ls1intum/Apollon/pull/936) [`bf486c9`](https://github.com/ls1intum/Apollon/commit/bf486c993992b2d08cadc8f185a62e99eb85c27a) Thanks [@krusche](https://github.com/krusche)! - Export diagrams faster with the conversion API or with `headless: true` in `ApollonEditor.exportModelAsSvg()` under jsdom. Request smaller SVGs with `?embedFonts=false` when your app already supplies Inter.

- Updated dependencies [[`ef79c68`](https://github.com/ls1intum/Apollon/commit/ef79c68ff0174772824afa8bb646486cbab580f3), [`3d51dcf`](https://github.com/ls1intum/Apollon/commit/3d51dcf5675a8986d885a176d9ea7ab45c9a4103), [`bf486c9`](https://github.com/ls1intum/Apollon/commit/bf486c993992b2d08cadc8f185a62e99eb85c27a), [`f5bc7fe`](https://github.com/ls1intum/Apollon/commit/f5bc7fe0531f4a0b5f65335915d595e6e655a0d9)]:
  - @tumaet/apollon@5.7.1

## 5.7.0

### Minor Changes

- [#923](https://github.com/ls1intum/Apollon/pull/923) [`4f6da42`](https://github.com/ls1intum/Apollon/commit/4f6da42862f0fa24019db3914a488287202acc4b) Thanks [@krusche](https://github.com/krusche)! - Operators and connected systems such as the Artemis admin health page can now see which Apollon server version is running, because the converter status check reports it.

### Patch Changes

- [#909](https://github.com/ls1intum/Apollon/pull/909) [`cd4f039`](https://github.com/ls1intum/Apollon/commit/cd4f03916f7851a6d9d3bb2180ff4743e25f21d3) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Deployments can take verified daily database backups and remove older copies after a successful backup. Recovery keeps erased diagrams, versions and version notes out of the restored data and requires new write links.

- [#909](https://github.com/ls1intum/Apollon/pull/909) [`cd4f039`](https://github.com/ls1intum/Apollon/commit/cd4f03916f7851a6d9d3bb2180ff4743e25f21d3) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Restrict shared diagram deletion to its creator, allow creators to reset write links through the API, and remove confirmed write tokens from the address bar.

- [#928](https://github.com/ls1intum/Apollon/pull/928) [`3df98cb`](https://github.com/ls1intum/Apollon/commit/3df98cbba7edebac1513ad74d63fa05fd94eec3e) Thanks [@krusche](https://github.com/krusche)! - The converter now checks diagrams before rendering them. Requests that aren't JSON get a clear `415`, diagrams that are unreasonably large get a `422` that says what was exceeded, and very large PNGs are rendered at a lower scale instead of failing.

- Updated dependencies []:
  - @tumaet/apollon@5.7.0

## 5.6.0

### Patch Changes

- [#901](https://github.com/ls1intum/Apollon/pull/901) [`2ffb56c`](https://github.com/ls1intum/Apollon/commit/2ffb56c3b36eeea0f00ecc1442bd015a4199eadb) Thanks [@krusche](https://github.com/krusche)! - Self-hosted servers can now store diagrams in Valkey with its JSON module (for example the `valkey/valkey-bundle` image) as well as in Redis Stack.

- [#907](https://github.com/ls1intum/Apollon/pull/907) [`36860d1`](https://github.com/ls1intum/Apollon/commit/36860d1d801a7c22f9097a4cb1d584af2b60aaba) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - PDF exports from the conversion API now show diagram text in the editor's font, Inter, instead of Roboto, so labels keep the widths their boxes were sized for. Abstract classes and methods are now measured and drawn in Inter's italic faces in both PDF and PNG exports.

- Updated dependencies [[`79f256a`](https://github.com/ls1intum/Apollon/commit/79f256adf0a0c83692becd6b4c900bf39d401f41), [`a5246ca`](https://github.com/ls1intum/Apollon/commit/a5246ca6b32f0df533f8fd994b56dcf0e156bb03), [`c91dbcc`](https://github.com/ls1intum/Apollon/commit/c91dbcc8bd7a6d4a2c3c366150fe04a9f239ed12), [`96858fa`](https://github.com/ls1intum/Apollon/commit/96858fa14c16c5480aa4932a831d837aed84b0bd), [`9bb48a4`](https://github.com/ls1intum/Apollon/commit/9bb48a46ab38cfc96771373af42026b14cb75d6e), [`1844b98`](https://github.com/ls1intum/Apollon/commit/1844b980776b90b837dbcc47e249076f306c3a88), [`97ae21b`](https://github.com/ls1intum/Apollon/commit/97ae21b26f81065a5976aa1eaa9ab2ad33600499)]:
  - @tumaet/apollon@5.6.0

## 5.5.1

### Patch Changes

- [#897](https://github.com/ls1intum/Apollon/pull/897) [`79358a9`](https://github.com/ls1intum/Apollon/commit/79358a9e5e01a05cab8b276b9092497c42544541) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Runs the server on Node.js 24.22.3, which fixes the high-severity HTTP/2 and TLS vulnerabilities from the Node.js November 2026 security release, and ships the pending Hono security updates. A self-hosted server run outside Docker now needs Node.js 24.22.3 or newer.

- Updated dependencies [[`6c9f9d5`](https://github.com/ls1intum/Apollon/commit/6c9f9d562e4066a76070b3ebffff74bf1ed89d9d), [`db86141`](https://github.com/ls1intum/Apollon/commit/db8614117b4927a4fdb111dd7e9bed3ce1faea3f)]:
  - @tumaet/apollon@5.5.1

## 5.5.0

### Patch Changes

- [#864](https://github.com/ls1intum/Apollon/pull/864) [`6a69d2a`](https://github.com/ls1intum/Apollon/commit/6a69d2a3096cbae6e0a0a737bad6b267e69a0663) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Review links now prevent changes even when the URL view is changed. Editing requires a write link; older shares remain readable and can be copied into a new share to edit.

  Server-rendered previews and exports also avoid repeated viewport transform errors.

- [#877](https://github.com/ls1intum/Apollon/pull/877) [`a365003`](https://github.com/ls1intum/Apollon/commit/a365003a3d9ac546fa24433b9d38e50cd07d46b7) Thanks [@renovate](https://github.com/apps/renovate)! - Updates the editor's underlying libraries to their latest fixes, including React 19.3.1, Base UI 1.9, lucide-react 1.61 and Zustand 5.0.16, with no change to the public API.

- Updated dependencies [[`2b00e5f`](https://github.com/ls1intum/Apollon/commit/2b00e5f3e204334d216e5f7a177c1d0ea57e4075), [`a365003`](https://github.com/ls1intum/Apollon/commit/a365003a3d9ac546fa24433b9d38e50cd07d46b7)]:
  - @tumaet/apollon@5.5.0

## 5.4.0

### Patch Changes

- Updated dependencies [[`c88673a`](https://github.com/ls1intum/Apollon/commit/c88673ad6e2fe20fc85be4adc6b1d297db8c115e), [`bace1fd`](https://github.com/ls1intum/Apollon/commit/bace1fd1cc63885c67a81f64e16e6cbd4f54bb76), [`b9b7283`](https://github.com/ls1intum/Apollon/commit/b9b7283fa22a0498443410334f2e3532d4b19079), [`957b733`](https://github.com/ls1intum/Apollon/commit/957b733274bff1e3adb9f7640e86653839b59116)]:
  - @tumaet/apollon@5.4.0

## 5.3.1

### Patch Changes

- Updated dependencies [[`90e28f4`](https://github.com/ls1intum/Apollon/commit/90e28f48312dc2d4f8f43079f713c98b671cebc0)]:
  - @tumaet/apollon@5.3.1

## 5.3.0

### Patch Changes

- Updated dependencies [[`dc7f071`](https://github.com/ls1intum/Apollon/commit/dc7f071a1998cdab30f33a15db5ee4400c341732), [`8e88cb2`](https://github.com/ls1intum/Apollon/commit/8e88cb2988a8ad6c9b3dedd763e0fd03f31af5c4)]:
  - @tumaet/apollon@5.3.1

## 5.2.0

### Patch Changes

- Updated dependencies [[`f7fd4a5`](https://github.com/ls1intum/Apollon/commit/f7fd4a58f32aec0b8442ba501d9304d2f98b5983), [`25b2e47`](https://github.com/ls1intum/Apollon/commit/25b2e47f649861254a0e770edb52582a793b0ece), [`1ed1d1e`](https://github.com/ls1intum/Apollon/commit/1ed1d1e002dcf91bbfc770dec1cfff1a673f1591), [`5d90428`](https://github.com/ls1intum/Apollon/commit/5d9042806b5052c68722c323bc0475488c459568), [`1eaf5be`](https://github.com/ls1intum/Apollon/commit/1eaf5be6a4a7e69c3fc40f79a247b5d7c731caf4), [`75769ce`](https://github.com/ls1intum/Apollon/commit/75769ce4010707154d5dc7dd94b0bad4cb069965), [`f7fd4a5`](https://github.com/ls1intum/Apollon/commit/f7fd4a58f32aec0b8442ba501d9304d2f98b5983), [`512affe`](https://github.com/ls1intum/Apollon/commit/512affe3d3c8abb258da832bff6b800dcfaacb89), [`991d9c1`](https://github.com/ls1intum/Apollon/commit/991d9c1b3ab8404f2d9564e6ecdefd9e0d9a0bbb), [`cd5b5f1`](https://github.com/ls1intum/Apollon/commit/cd5b5f1f5465763e4c966c8286045c635d121c3d), [`3f37c97`](https://github.com/ls1intum/Apollon/commit/3f37c97b0a8b159ff896e2acbc43cf536936d533), [`cec0a4c`](https://github.com/ls1intum/Apollon/commit/cec0a4c895fc361bba203f5f2931447b5494e7e1)]:
  - @tumaet/apollon@5.3.1

## 5.1.1

### Patch Changes

- Updated dependencies [[`ecad49e`](https://github.com/ls1intum/Apollon/commit/ecad49ea7c88e0e4c90994bab37d9d80efef2712), [`ecad49e`](https://github.com/ls1intum/Apollon/commit/ecad49ea7c88e0e4c90994bab37d9d80efef2712), [`ecad49e`](https://github.com/ls1intum/Apollon/commit/ecad49ea7c88e0e4c90994bab37d9d80efef2712), [`ecad49e`](https://github.com/ls1intum/Apollon/commit/ecad49ea7c88e0e4c90994bab37d9d80efef2712)]:
  - @tumaet/apollon@5.3.1

## 5.1.0

### Patch Changes

- Updated dependencies [[`e108b79`](https://github.com/ls1intum/Apollon/commit/e108b79955d159104db6809077ca4d7255ae1a20), [`8905b71`](https://github.com/ls1intum/Apollon/commit/8905b714f4815e5ade163e9144b424b97f13859c), [`43d2739`](https://github.com/ls1intum/Apollon/commit/43d2739873d1ed9e65a72ef14caf5e3f2a0e1833), [`0ac2478`](https://github.com/ls1intum/Apollon/commit/0ac2478749e3deef74f3ddadbae6dc87191c56a2), [`0ac2478`](https://github.com/ls1intum/Apollon/commit/0ac2478749e3deef74f3ddadbae6dc87191c56a2), [`474029e`](https://github.com/ls1intum/Apollon/commit/474029ea8c2fbc39b73fd86b2f6e91e5bef9ceee), [`930b10c`](https://github.com/ls1intum/Apollon/commit/930b10c2fbf3e7c4b5c8b5afe5b430c44700dbf7), [`882b88c`](https://github.com/ls1intum/Apollon/commit/882b88cf517f2caaeb2e189d7df7a7b3282a1bf6), [`cba2d71`](https://github.com/ls1intum/Apollon/commit/cba2d7113457a8df4e3337a72d1574b79a33690c), [`9c4782c`](https://github.com/ls1intum/Apollon/commit/9c4782c639d051100440f1141bde877ae8d4928a)]:
  - @tumaet/apollon@5.3.1

## 5.0.1

### Patch Changes

- Updated dependencies [[`82ef0af`](https://github.com/ls1intum/Apollon/commit/82ef0af97792d17495f318ebdfee908ba0cdbf13)]:
  - @tumaet/apollon@5.3.1

## 5.0.0

### Patch Changes

- [#786](https://github.com/ls1intum/Apollon/pull/786) [`16e90a7`](https://github.com/ls1intum/Apollon/commit/16e90a739b5e50938fd9276660494b317473d6ca) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Modernize the standalone runtimes, behavior-preserving.

  **Server:** migrate Express 5 → Hono 4 + `@hono/node-server` (both zero-runtime-dependency), dropping `express`/`cors`/`cookie`/`pino-http` and ~18 transitives. Routes, status codes, response bodies/headers, the owner-cookie HMAC, CORS policy, the zod error envelopes and the yjs collaboration WebSocket relay are all preserved. Runtime majors bumped: zod 4, redis 6 (RESP2-pinned to keep raw reply shapes), pino 10, ulid 3, and `dotenv` replaced by Node's built-in `util.parseEnv`.

  **Webapp:** replace `@ionic/react` (imported only for `isPlatform()` UA checks) with a 45-line vendored `platform.ts`, cutting the Stencil runtime from the initial bundle (~−47% initial gzip) and de-duplicating the editor; `uuid` → native `crypto.randomUUID`.

- Updated dependencies [[`16e90a7`](https://github.com/ls1intum/Apollon/commit/16e90a739b5e50938fd9276660494b317473d6ca), [`e4a44f2`](https://github.com/ls1intum/Apollon/commit/e4a44f200c864e8684d01bf4113968c7dfc7fa96), [`e4a44f2`](https://github.com/ls1intum/Apollon/commit/e4a44f200c864e8684d01bf4113968c7dfc7fa96), [`91d36ad`](https://github.com/ls1intum/Apollon/commit/91d36addd69f1982c79df1dfc68c8a5da17e7f8a)]:
  - @tumaet/apollon@5.3.1

## 4.9.0

### Minor Changes

- [#677](https://github.com/ls1intum/Apollon/pull/677) [`41059b1`](https://github.com/ls1intum/Apollon/commit/41059b1c93e4edc483c8f0c039d4378a7bab2489) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Embed your diagrams anywhere. Drop one into a README, an issue, a pull request, or any page as a Markdown image — it renders inline as a polished framed card with the diagram, its title, and an "Open in Apollon" button, matches light and dark themes, and updates as you keep editing — or paste a ready-made iframe snippet. The share dialog gains an "Embed" panel with copy-paste code, and embedding needs no sign-in or tokens: the diagram link is the key, exactly like opening it in the editor. Sharing now leads with live collaboration by default, and the dialog uploads a single shared copy whose access (collaborate, edit, or feedback) you can switch without ever creating duplicates. Embedded diagrams stay alive as long as they're viewed, so they won't quietly disappear from a README, and a popular one stays fast no matter how many people open it.

### Patch Changes

- [#677](https://github.com/ls1intum/Apollon/pull/677) [`41059b1`](https://github.com/ls1intum/Apollon/commit/41059b1c93e4edc483c8f0c039d4378a7bab2489) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Server-rendered diagram images and PDFs now include edges that connect to a node's in-between anchor points. Previously such an edge was silently dropped from the export, so a diagram could come out with its boxes but a missing connection.

- [#677](https://github.com/ls1intum/Apollon/pull/677) [`41059b1`](https://github.com/ls1intum/Apollon/commit/41059b1c93e4edc483c8f0c039d4378a7bab2489) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Server-rendered diagram images and PDFs now place edge labels on their edge (at the path midpoint) instead of at a fallback point off to the side. Edge-relative decorators (e.g. the SFC transition condition) are positioned the same way.

- Updated dependencies [[`8251733`](https://github.com/ls1intum/Apollon/commit/8251733a965e9fd3cd0beb7565e3abf138a895d5), [`d03f562`](https://github.com/ls1intum/Apollon/commit/d03f562b3fabfc92e7cff870fe08061d678926f6), [`2115fe3`](https://github.com/ls1intum/Apollon/commit/2115fe3d2c787a9055e6d9fbeab61a122eaaf6eb), [`295a627`](https://github.com/ls1intum/Apollon/commit/295a627e1067c0d23fd71ef3e26c8554a4a6e073), [`515777b`](https://github.com/ls1intum/Apollon/commit/515777ba6a45c0110adfa24c1fdb76251d0e9636), [`451ca97`](https://github.com/ls1intum/Apollon/commit/451ca97872d1afb5478e628179151f7acc71aab7)]:
  - @tumaet/apollon@5.3.1

## 4.8.0

### Patch Changes

- Updated dependencies [[`82942cd`](https://github.com/ls1intum/Apollon/commit/82942cddec7d3dd33711d3f38eba92e10c1da0c9), [`5013fc6`](https://github.com/ls1intum/Apollon/commit/5013fc632ea0e18c9fce5baf1f66f1d50617a358), [`5d4a8dd`](https://github.com/ls1intum/Apollon/commit/5d4a8dd5d6d34d1c26d4258a99aadc02faca1c17), [`1bb280d`](https://github.com/ls1intum/Apollon/commit/1bb280d23f9a4cfb9339a04b2311c1c50aeffae7)]:
  - @tumaet/apollon@5.3.1

## 4.7.0

### Minor Changes

- [#765](https://github.com/ls1intum/Apollon/pull/765) [`6fe657c`](https://github.com/ls1intum/Apollon/commit/6fe657cfabbb1f60936d03b758039fe1e7fade6f) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Render saved models to SVG and PNG over HTTP, not just PDF.

  `POST /api/converter/svg` and `POST /api/converter/png` join the existing `/api/converter/pdf`, so a model can be converted to any of the three formats in a single request. PNG accepts a `scale` parameter (query or body, `1`–`4`, default `2`), renders sharply at that resolution, and is flattened onto a white background so it isn't transparent. All three share one render worker and queue and inherit the portable `compat` SVG (text centres like the editor everywhere) from `@tumaet/apollon`. SVG and PDF are served verbatim; only the PNG raster is touched — sized to the target resolution and given a hairline stem-darkening stroke so it doesn't read thinner than the vector outputs (Skia lays down less ink than a browser). See the new [Conversion API](https://ls1intum.github.io/Apollon/library/api/conversion-api) reference.

### Patch Changes

- [#765](https://github.com/ls1intum/Apollon/pull/765) [`6fe657c`](https://github.com/ls1intum/Apollon/commit/6fe657cfabbb1f60936d03b758039fe1e7fade6f) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Render text-sized diagrams correctly in the headless SVG/PDF export.

  The server renders under jsdom, which has no canvas, so text measurement degraded to a crude estimate and text-sized diagrams (class, object, communication, sfc) came out with overlapping elements. The export now measures with a real Skia-backed canvas and the bundled Inter font, so node sizes match the editor across all diagram types — no browser required.

  It also guards grading integrity: a submission containing glyphs outside the bundled font's coverage is logged (they would render in a fallback face that may not match the editor), and a node with missing or invalid dimensions is rejected with a `422` naming the node, instead of being silently given a default size.

- Updated dependencies [[`6fe657c`](https://github.com/ls1intum/Apollon/commit/6fe657cfabbb1f60936d03b758039fe1e7fade6f), [`6fe657c`](https://github.com/ls1intum/Apollon/commit/6fe657cfabbb1f60936d03b758039fe1e7fade6f), [`21c6f99`](https://github.com/ls1intum/Apollon/commit/21c6f9914b1ab24d79fa6f6d6527ca6260db8c43), [`1fc31cc`](https://github.com/ls1intum/Apollon/commit/1fc31cc7c1d2c8dedb3555edb5d5d063f572acae)]:
  - @tumaet/apollon@5.3.1

## 4.6.0

### Patch Changes

- Updated dependencies [[`1fdb9bc`](https://github.com/ls1intum/Apollon/commit/1fdb9bc70b2fcfc119619876d595b36eebb36f8a), [`dfb4479`](https://github.com/ls1intum/Apollon/commit/dfb4479bbf15671a6332c96b659efd9dd31c127b)]:
  - @tumaet/apollon@5.3.1

## 4.5.1

### Patch Changes

- [#741](https://github.com/ls1intum/Apollon/pull/741) [`2360882`](https://github.com/ls1intum/Apollon/commit/2360882ff2ae4195b1d195d675695dcf1f8158b3) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Fix Apollon PDF export (`POST /api/converter/pdf`), which returned 500 on every request after the pdfmake 0.2 → 0.3 upgrade: fonts were registered through the removed `pdfMake.vfs` setter and `getBuffer` used the dropped callback overload, so every render crashed in svg-to-pdfkit. The worker now registers fonts via `addVirtualFileSystem()` and awaits the Promise-based `getBuffer()`. Operators: redeploy the server to restore diagram PDF export.

- [#740](https://github.com/ls1intum/Apollon/pull/740) [`a00ecae`](https://github.com/ls1intum/Apollon/commit/a00ecaeea33ffee78f448303fb54d31416a6ff6f) Thanks [@tamang29](https://github.com/tamang29)! - Operators can enable the mobile app origins for the server CORS allowlist through the Docker deployment configuration.

## 4.5.0

### Patch Changes

- [#701](https://github.com/ls1intum/Apollon/pull/701) Thanks [@tamang29](https://github.com/tamang29)! - `CORS_ORIGIN` now accepts a comma-separated allowlist, so you can permit the mobile app origins (`capacitor://localhost`, `ionic://localhost`) alongside the web app without loosening CORS to a wildcard. Operators: add the mobile origins to `CORS_ORIGIN` when shipping the apps.

- [#689](https://github.com/ls1intum/Apollon/pull/689) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - The Redis Stack container now persists to the `/data` volume (`--dir /data`). It previously defaulted to `/var/lib/redis-stack` — the container's ephemeral layer — so diagrams written between deploys could be silently lost. Operators: redeploy the database so it picks up the corrected data directory.

- Updated dependencies:
  - @tumaet/apollon@5.3.1

## 4.4.1

No server-side changes; released alongside [`@tumaet/webapp@4.4.1`](../webapp/CHANGELOG.md#441).

## 4.4.0

### Major Changes

- [#657](https://github.com/ls1intum/Apollon/pull/657) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Migrates diagram storage from Redis `STRING` keys to RedisJSON on Redis Stack 7.4, with a sibling `:meta` HASH per diagram. API routes move from `/api/<id>` to `/api/diagrams/<id>`. `OWNER_SECRET` (≥ 32 chars) is now required. Deployment runbook in the [GitHub Release](https://github.com/ls1intum/Apollon/releases/tag/v4.4.0).

### Minor Changes

- [#657](https://github.com/ls1intum/Apollon/pull/657) Thanks [@FelixTJDietrich](https://github.com/FelixTJDietrich)! - Versioning API at `/api/diagrams/<id>/versions` and atomic Lua functions (`commit_snapshot`, `restore_version`, `evict_with_priority`) loaded at boot. 30-minute server-side auto-snapshots; typed WebSocket control envelope for cross-tab version events.
