import { createMiddleware } from "hono/factory"
import type { Context } from "hono"
import { sign, verify } from "hono/jwt"
import type { Config } from "../../config.js"
import type { AppEnv } from "../env.js"
import { Errors } from "../errors.js"
import { k, type Redis } from "../../redis.js"
import { parseAllowedOrigins } from "./cors.js"
import { readDiagramIdFromPath } from "./owner.js"
import {
  LEGACY_WRITE_GENERATION,
  readWriteGeneration,
} from "../../services/writeGeneration.js"

const WRITE_AUDIENCE = "apollon-write-v1"

export const createWriteToken = (
  diagramId: string,
  secret: string,
  generation = LEGACY_WRITE_GENERATION
) =>
  sign(
    { aud: WRITE_AUDIENCE, sub: diagramId, gen: generation },
    secret,
    "HS256"
  )

export async function verifyWriteTokenGeneration(
  token: string,
  diagramId: string,
  secret: string
): Promise<string | null> {
  try {
    const payload = await verify(token, secret, {
      alg: "HS256",
      aud: WRITE_AUDIENCE,
    })
    if (payload.sub !== diagramId) return null
    if (payload.gen === undefined) return LEGACY_WRITE_GENERATION
    return typeof payload.gen === "string" ? payload.gen : null
  } catch {
    return null
  }
}

// Browsers always send Origin on cross-origin writes and WebSocket upgrades.
// A missing Origin comes from a non-browser client, which cannot ride on a
// victim's cookies.
export function isTrustedOrigin(
  origin: string | undefined,
  host: string | undefined,
  allowedOrigins: readonly string[]
): boolean {
  if (!origin || allowedOrigins.includes(origin)) return true
  try {
    const url = new URL(origin)
    return (
      ["http:", "https:"].includes(url.protocol) &&
      url.origin === origin &&
      url.host === host
    )
  } catch {
    // Opaque or malformed origins are never trusted.
    return false
  }
}

function requireCookieWrite(c: Context<AppEnv>, allowedOrigins: string[]) {
  if (
    !isTrustedOrigin(
      c.req.header("origin"),
      new URL(c.req.url).host,
      allowedOrigins
    )
  ) {
    throw Errors.forbidden("Untrusted request origin")
  }
  if (
    ["POST", "PUT", "PATCH"].includes(c.req.method) &&
    c.req.header("content-type")?.split(";")[0]?.trim().toLowerCase() !==
      "application/json"
  ) {
    throw Errors.forbidden("Cookie-authorized writes require JSON")
  }
}

/** Owner-only routes always rely on the cookie, even with a valid bearer. */
export function ownerDiagramWrite(config: Config) {
  const allowedOrigins = parseAllowedOrigins(config)
  return createMiddleware<AppEnv>(async (c, next) => {
    if (!c.get("isOwner")) throw Errors.forbidden()
    requireCookieWrite(c, allowedOrigins)
    await next()
  })
}

export function diagramAccess(config: Config, redis: Redis) {
  const allowedOrigins = parseAllowedOrigins(config)
  return createMiddleware<AppEnv>(async (c, next) => {
    const diagramId = readDiagramIdFromPath(c.req.path)
    if (!diagramId) return next()

    // Auth schemes are case-insensitive (RFC 9110 §11.1). Other schemes, such
    // as Basic credentials for a proxy in front of the API, grant nothing here
    // and must not block public reads.
    const bearer = /^bearer(?:\s+(.*))?$/is.exec(
      c.req.header("authorization") ?? ""
    )
    if (bearer) {
      const token = (bearer[1] ?? "").trim()
      const generation = await verifyWriteTokenGeneration(
        token,
        diagramId,
        config.OWNER_SECRET
      )
      const current =
        generation === null ? null : await readWriteGeneration(redis, diagramId)
      if (generation === null || (current !== null && generation !== current)) {
        // RFC 6750 §3.1 distinguishes revoked tokens (401) from missing
        // permission (403).
        c.header("www-authenticate", 'Bearer error="invalid_token"')
        throw Errors.invalidCapability()
      }
      if (current === null) throw Errors.notFound("diagram not found")
      c.set("writeToken", token)
    }
    if (!bearer && !["GET", "HEAD", "OPTIONS"].includes(c.req.method)) {
      if (!c.get("isOwner")) throw Errors.forbidden()
      requireCookieWrite(c, allowedOrigins)
      if (!(await redis.exists(k.diagram(diagramId)))) {
        throw Errors.notFound("diagram not found")
      }
    }
    await next()
  })
}
