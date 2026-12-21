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

function readCondition(label: string): Partial<SfcCondition> | undefined {
  if (!label.trimStart().startsWith("{")) return undefined
  try {
    const value: unknown = JSON.parse(label)
    return isCondition(value) ? value : undefined
  } catch {
    return undefined
  }
}

// Legacy conditions can themselves be JSON, e.g. true or "Ready". Only the
// editor's condition object has special meaning. An absent label draws no bar.
export function parseSfcCondition(label: unknown): SfcCondition | undefined {
  if (typeof label !== "string" || !label) return undefined
  const value = readCondition(label)
  if (!value) return { isNegated: false, displayName: label, showBar: true }
  return {
    isNegated: value.isNegated ?? false,
    displayName: value.displayName ?? "",
    showBar: value.showBar ?? true,
  }
}

// v3.4.6 SfcTransitionComponent drew a bar only for nonempty display names.
// Encode this once when migrating, without changing the v4 default.
export function importTransitionLabel(label: string): string {
  const value = readCondition(label)
  return value?.displayName === "" && value.showBar === undefined
    ? JSON.stringify({ ...value, showBar: false })
    : label
}
