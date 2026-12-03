import assert from "node:assert/strict"
import { readFileSync } from "node:fs"

const read = (file) =>
  readFileSync(new URL(`../${file}`, import.meta.url), "utf8")
const version = read(".nvmrc").trim()
assert.match(version, /^\d+\.\d+\.\d+$/, ".nvmrc must pin a Node release")

for (const service of ["server", "webapp"]) {
  const file = `standalone/${service}/Dockerfile`
  const pinned = read(file).match(/^ARG NODE_IMAGE=node:(\d+\.\d+\.\d+)[-@]/m)
  assert.equal(pinned?.[1], version, `${file} must use Node ${version}`)
}

const types = read("pnpm-workspace.yaml").match(
  /^  "@types\/node": "(\d+)\.\d+\.\d+"$/m
)
assert.equal(
  types?.[1],
  version.split(".")[0],
  "@types/node must match the Node runtime major"
)
console.log(`Verified Node ${version} across development and standalone images`)
