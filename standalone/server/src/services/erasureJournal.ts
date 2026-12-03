import { constants } from "node:fs"
import { lstat, open } from "node:fs/promises"

const MANAGED_JOURNAL_PATH = "/erasures/journal"

async function openErasureJournal(path: string) {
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
      !/^covered-since-v2 [1-9][0-9]{9}\n/.test(
        header.toString("utf8", 0, bytesRead)
      )
    ) {
      throw new Error("Missing diagram erasure journal coverage marker")
    }
    const { size } = await journal.stat()
    const end = Buffer.alloc(1)
    if (
      (await journal.read(end, 0, 1, size - 1)).bytesRead !== 1 ||
      end[0] !== 10
    ) {
      throw new Error("Incomplete diagram erasure journal")
    }
    return journal
  } catch (error) {
    await journal.close()
    throw error
  }
}

export async function checkErasureJournal(path?: string) {
  if (path !== MANAGED_JOURNAL_PATH) {
    // The managed bind mount outlives the container and the deployment's
    // generated .env. Keep recording mandatory once the service is opted in.
    for (const provisionedFile of [
      "/erasures/.enabled",
      MANAGED_JOURNAL_PATH,
    ]) {
      try {
        await lstat(provisionedFile)
      } catch (error) {
        if ((error as NodeJS.ErrnoException).code === "ENOENT") continue
        throw error
      }
      throw new Error(
        `ERASURE_JOURNAL_PATH must be ${MANAGED_JOURNAL_PATH} for the provisioned journal`
      )
    }
  }
  if (!path) return
  const journal = await openErasureJournal(path)
  await journal.close()
}

export const LEGACY_NOTE_REVISION = "legacy"
let appendInFlight = Promise.resolve()

export async function recordErasure(
  path: string,
  ...target:
    | [diagramId: string]
    | [diagramId: string, versionId: string]
    | [diagramId: string, versionId: string, noteRevision: string]
) {
  const [diagramId, versionId, noteRevision] = target
  const validId = /^[A-Za-z0-9_-]{1,64}$/
  if (
    !validId.test(diagramId) ||
    (versionId !== undefined && !validId.test(versionId)) ||
    (noteRevision !== undefined &&
      noteRevision !== LEGACY_NOTE_REVISION &&
      !/^[0-9a-f]{32}$/.test(noteRevision))
  ) {
    throw new Error("Invalid erasure target")
  }
  // The host runs a single app writer. Check the tail within the same queue
  // as the append so a concurrent write cannot conceal a torn record.
  const append = appendInFlight.then(async () => {
    const journal = await openErasureJournal(path)
    try {
      const seconds = Math.floor(Date.now() / 1000)
      const record = Buffer.from(`${seconds} ${target.join(" ")}\n`)
      const { bytesWritten } = await journal.write(record)
      if (bytesWritten !== record.length)
        throw new Error("Incomplete erasure record")
      await journal.sync()
    } finally {
      await journal.close()
    }
  })
  appendInFlight = append.catch(() => {})
  await append
}
