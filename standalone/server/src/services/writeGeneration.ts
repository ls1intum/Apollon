import { randomBytes } from "node:crypto"
import { k, type Redis } from "../redis.js"

export const LEGACY_WRITE_GENERATION = "0"
const FIELD = "writeGeneration"

/** Returns null for a missing diagram, and generation 0 for legacy data. */
export async function readWriteGeneration(
  redis: Redis,
  diagramId: string
): Promise<string | null> {
  const [exists, generation] = await redis
    .multi()
    .exists(k.diagram(diagramId))
    .hGet(k.diagramMeta(diagramId), FIELD)
    .execTyped()
  return exists ? (generation ?? LEGACY_WRITE_GENERATION) : null
}

/** Rotates the generation without rewriting HEAD or extending its lifetime. */
export async function resetWriteGeneration(
  redis: Redis,
  diagramId: string
): Promise<string | null> {
  const generation = randomBytes(16).toString("hex")
  const changed = await redis.eval(
    `local expires = redis.call('PEXPIRETIME', KEYS[1])
     if expires == -2 then return 0 end
     redis.call('HSET', KEYS[2], ARGV[1], ARGV[2])
     if expires >= 0 then
       redis.call('PEXPIREAT', KEYS[2], expires)
     else
       redis.call('PERSIST', KEYS[2])
     end
     return 1`,
    {
      keys: [k.diagram(diagramId), k.diagramMeta(diagramId)],
      arguments: [FIELD, generation],
    }
  )
  return changed === 1 ? generation : null
}
