import type { SfcActionRow } from "@/types"

/** A row as it reads in the table: its qualifier followed by the action. */
export const actionRowName = ({ identifier, name }: SfcActionRow): string =>
  [identifier, name].filter(Boolean).join(" ")
