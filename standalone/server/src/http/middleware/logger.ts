import { createMiddleware } from "hono/factory"
import { routePath } from "hono/route"
import type { AppEnv } from "../env.js"
import { logger } from "../../logger.js"

interface HttpLoggerOptions {
  /** When false, per-request logging is suppressed (tests). Default: true. */
  autoLogging?: boolean
}

/**
 * Per-request access logging with route templates and the request ID.
 * The raw path contains diagram IDs, and request headers can contain IP
 * addresses and client identifiers. Keep those out of the access log.
 *
 * The record is emitted AFTER `next()` resolves. Hono's `onError` runs inside
 * the dispatch and resolves the chain normally (it does not re-throw), so even
 * error responses unwind back here with `c.res` set to the final status —
 * matching pino-http's "log on response finish, including errors" behaviour.
 */
export function httpLogger({ autoLogging = true }: HttpLoggerOptions = {}) {
  return createMiddleware<AppEnv>(async (c, next) => {
    if (!autoLogging) {
      await next()
      return
    }
    const start = Date.now()
    await next()
    const responseTime = Date.now() - start
    logger.info(
      {
        req: {
          method: c.req.method,
          url: routePath(c, -1),
        },
        res: {
          statusCode: c.res.status,
        },
        responseTime,
        requestId: c.get("requestId"),
      },
      "request completed"
    )
  })
}
