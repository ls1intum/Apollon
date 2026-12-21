export interface SfcCondition {
  isNegated: boolean
  displayName: string
  showBar: boolean
}

function isCondition(value: unknown): value is Partial<SfcCondition> {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    return false
  }
  const fields = Object.entries(value)
  return (
    fields.length > 0 &&
    fields.every(([key, field]) =>
      key === "displayName"
        ? typeof field === "string"
        : (key === "isNegated" || key === "showBar") &&
          typeof field === "boolean"
    )
  )
}

// Legacy conditions can themselves be JSON, e.g. true or "Ready". Only the
// editor's condition object has special meaning. An absent label draws no bar.
export function parseSfcCondition(label: unknown): SfcCondition | undefined {
  if (typeof label !== "string" || !label) return undefined

  const literal = { isNegated: false, displayName: label, showBar: true }
  if (!label.trimStart().startsWith("{")) return literal

  let value: unknown
  try {
    value = JSON.parse(label)
  } catch {
    return literal
  }
  if (!isCondition(value)) return literal

  return {
    isNegated: value.isNegated ?? false,
    displayName: value.displayName ?? "",
    showBar: value.showBar ?? true,
  }
}
