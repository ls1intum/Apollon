import { constants } from "node:fs"
import { open } from "node:fs/promises"

export async function recordErasure(path: string, diagramId: string) {
  if (!/^[A-Za-z0-9_-]{1,64}$/.test(diagramId)) {
    throw new Error("Invalid diagram ID for erasure")
  }
  // The operator owns the coverage marker. Never create an empty journal
  // automatically on a new mount or after data loss.
  const journal = await open(
    path,
    constants.O_RDWR | constants.O_APPEND | constants.O_NOFOLLOW
  )
  try {
    const header = Buffer.alloc(40)
    const { bytesRead } = await journal.read(header, 0, header.length, 0)
    if (
      !/^covered-since [1-9][0-9]{9}\n/.test(
        header.toString("utf8", 0, bytesRead)
      )
    ) {
      throw new Error("Missing diagram erasure journal coverage marker")
    }
    const seconds = Math.floor(Date.now() / 1000)
    const record = Buffer.from(`${seconds} ${diagramId}\n`)
    const { bytesWritten } = await journal.write(record)
    if (bytesWritten !== record.length)
      throw new Error("Incomplete erasure record")
    await journal.sync()
  } finally {
    await journal.close()
  }
}
