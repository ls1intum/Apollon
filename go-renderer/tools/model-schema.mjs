import { createRequire } from "node:module"

export function validator() {
  const req = createRequire(
    new URL("../../library/package.json", import.meta.url)
  )
  const Ajv = req("ajv")
  const schema = req("./schema/uml-model-4.schema.json")
  return {
    types: schema.definitions.UMLDiagramType.enum,
    validate: new Ajv({ strict: false }).compile(schema),
  }
}
