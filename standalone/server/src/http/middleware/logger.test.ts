import { Hono } from "hono"
import { describe, expect, it, vi } from "vitest"
import { logger } from "../../logger.js"
import { requestId } from "./requestId.js"
import { httpLogger } from "./logger.js"
import type { AppEnv } from "../env.js"

describe("HTTP access logging", () => {
  it("keeps request correlation without retaining raw paths or headers", async () => {
    const record = vi.spyOn(logger, "info").mockImplementation(() => {})
    try {
      const app = new Hono<AppEnv>()
      app.use("*", requestId(), httpLogger())
      app.delete("/diagrams/:id", (c) => {
        c.header("Set-Cookie", "syntheticCookie=value")
        return c.body(null, 204)
      })
      const response = await app.request("/diagrams/syntheticDiagram", {
        method: "DELETE",
        headers: {
          "user-agent": "syntheticAgent",
          "x-forwarded-for": "192.0.2.1",
        },
      })

      expect(response.status).toBe(204)
      expect(record).toHaveBeenCalledWith(
        {
          req: { method: "DELETE", url: "/diagrams/:id" },
          res: { statusCode: 204 },
          responseTime: expect.any(Number),
          requestId: response.headers.get("x-request-id"),
        },
        "request completed"
      )
    } finally {
      record.mockRestore()
    }
  })
})
