import pkg from "../package.json" with { type: "json" }

/**
 * Version of the running server, read from its own manifest so it cannot drift
 * from the release. `tsc` emits the manifest next to the compiled output
 * (`dist/package.json`), which keeps this import valid in the production image.
 */
export const SERVER_VERSION: string = pkg.version
