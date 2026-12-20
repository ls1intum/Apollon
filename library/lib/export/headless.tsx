import { createContext, use, type ComponentType } from "react"

// Scoped to the off-screen export root. An editor on the same page still
// needs its handles, even in read-only mode, to measure edge endpoints.
export const HeadlessExportContext = createContext(false)

/** Skip the control's hooks and store subscriptions as well as its DOM. */
export function editorOnly<Props extends object>(
  Control: ComponentType<Props>
) {
  return function EditorControl(props: Props) {
    return use(HeadlessExportContext) ? null : <Control {...props} />
  }
}
