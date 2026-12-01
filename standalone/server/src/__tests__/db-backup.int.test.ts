// End-to-end test of the backup service in docker/compose.db.yml, run through
// Docker Compose exactly as deployed: back up, lose the database (container and
// volume), restore with the db-restore service, and open the diagram and its
// version history through the app again. ops/backups.md documents the
// procedure this test exercises.
import { execFile } from "node:child_process"
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { fileURLToPath } from "node:url"
import { promisify } from "node:util"
import request from "supertest"
import { afterAll, beforeAll, describe, expect, it } from "vitest"
import { loadConfig } from "../config.js"
import { buildApp } from "../http/app.js"
import { bootLoadFunction, createRedisClient, type Redis } from "../redis.js"
import { drainAutoVersionInflight } from "../services/autoVersion.js"

const run = promisify(execFile)
const ROOT = fileURLToPath(new URL("../../../../", import.meta.url))
const COMPOSE_DB = join(ROOT, "docker/compose.db.yml")
const PROJECT = `apollon-backup-test-${process.pid}`
const LONG = 180_000

/** The database image production runs; db-backup and db-restore must match. */
function productionValkeyImage(): string {
  const image = readFileSync(COMPOSE_DB, "utf8").match(
    /^\s+image:\s*(valkey\/valkey-bundle:\S+)$/m
  )?.[1]
  if (!image) throw new Error("No valkey-bundle image in docker/compose.db.yml")
  return image
}

let workDir: string
let backupDir: string
let override: string

interface Result {
  code: number
  stdout: string
  stderr: string
}

async function sh(cmd: string, args: string[], env = {}): Promise<Result> {
  try {
    const { stdout, stderr } = await run(cmd, args, {
      env: { ...process.env, ...env },
      maxBuffer: 16 * 1024 * 1024,
    })
    return { code: 0, stdout, stderr }
  } catch (err) {
    const e = err as { code?: number; stdout?: string; stderr?: string }
    return {
      code: typeof e.code === "number" ? e.code : 1,
      stdout: e.stdout ?? "",
      stderr: e.stderr ?? String(err),
    }
  }
}

/** `docker compose` for this test's project, with the backup dir bound. */
function compose(args: string[], env: Record<string, string> = {}) {
  return sh(
    "docker",
    ["compose", "-p", PROJECT, "-f", COMPOSE_DB, "-f", override, ...args],
    { APOLLON_DB_BACKUP_DIR: backupDir, ...env }
  )
}

async function mustCompose(args: string[], env: Record<string, string> = {}) {
  const r = await compose(args, env)
  if (r.code !== 0) {
    throw new Error(`docker compose ${args.join(" ")} failed:\n${r.stderr}`)
  }
  return r
}

/** Parses the JSON log lines the backup script prints. */
function events(stdout: string): Array<Record<string, unknown>> {
  return stdout
    .split("\n")
    .filter((l) => l.startsWith("{"))
    .map((l) => JSON.parse(l) as Record<string, unknown>)
}

async function backupNow(env: Record<string, string> = {}) {
  const extra = Object.entries(env).flatMap(([k, v]) => ["-e", `${k}=${v}`])
  return compose(["run", "--rm", ...extra, "db-backup", "run"])
}

async function listBackups(): Promise<string[]> {
  const r = await mustCompose([
    "run",
    "--rm",
    "--no-deps",
    "--entrypoint",
    "sh",
    "db-backup",
    "-c",
    "cd /backups && ls -1 apollon-db-*.rdb 2>/dev/null; true",
  ])
  return r.stdout.split("\n").filter((l) => l.endsWith(".rdb"))
}

async function connectDb(): Promise<Redis> {
  const { stdout } = await mustCompose(["port", "db", "6379"])
  const port = stdout.trim().split(":").pop()
  const client = createRedisClient(`redis://127.0.0.1:${port}`)
  await client.connect()
  // What the server does at boot: refuse without valkey-json, (re)load the
  // apollon function library.
  await bootLoadFunction(client)
  return client
}

function appFor(redis: Redis) {
  return buildApp({
    config: loadConfig({
      ...process.env,
      OWNER_SECRET: "x".repeat(40),
    } as NodeJS.ProcessEnv),
    redis,
    autoLogging: false,
  })
}

const diagram = (title: string) => ({
  version: "4.0.0",
  title,
  type: "ClassDiagram",
  nodes: [],
  edges: [],
  assessments: {},
})

beforeAll(async () => {
  workDir = mkdtempSync(join(tmpdir(), "apollon-backup-test-"))
  // Not created here: Docker creates the bind source as root, the owner the
  // capability-less backup container needs (as on the VMs).
  backupDir = join(workDir, "backups")
  override = join(workDir, "compose.test.yml")
  // The deployed file publishes no port; the test reaches the db from the host.
  writeFileSync(override, 'services:\n  db:\n    ports: ["127.0.0.1::6379"]\n')
  const net = await sh("docker", ["network", "inspect", "apollon-network"])
  if (net.code !== 0) {
    await sh("docker", ["network", "create", "apollon-network"])
  }
  await mustCompose(["up", "-d", "--wait", "db"])
}, LONG)

afterAll(async () => {
  await compose(["--profile", "restore", "down", "-v", "--remove-orphans"])
  // Backup files are root-owned on Linux; remove them from a container.
  await sh("docker", [
    "run",
    "--rm",
    "-v",
    `${workDir}:/work`,
    "--entrypoint",
    "rm",
    productionValkeyImage(),
    "-rf",
    "/work/backups",
  ])
  rmSync(workDir, { recursive: true, force: true })
}, LONG)

describe("docker/compose.db.yml", () => {
  it("runs the backup and restore services on the database's pinned image", () => {
    const images = [
      ...readFileSync(COMPOSE_DB, "utf8").matchAll(/^\s+image:\s*(\S+)$/gm),
    ].map((m) => m[1])
    // db, db-backup and db-restore.
    expect(images).toHaveLength(3)
    expect(new Set(images)).toEqual(new Set([productionValkeyImage()]))
    expect(productionValkeyImage()).toMatch(/@sha256:[0-9a-f]{64}$/)
  })
})

describe("db-backup service", () => {
  it(
    "restores a lost database: the diagram and its version history open again",
    async () => {
      // 1. A diagram with a named version, written through the app.
      let db = await connectDb()
      const agent = request.agent(appFor(db))
      const created = await agent
        .post("/api/diagrams")
        .send(diagram("Backed up"))
      expect(created.status).toBe(201)
      const id = created.body.id as string
      const version = await agent.post(`/api/diagrams/${id}/versions`).send({
        name: "Before the backup",
        description: "named version",
        body: { ...diagram("Backed up"), id },
      })
      expect(version.status).toBe(201)
      const versionId = version.body.id as string
      await drainAutoVersionInflight()
      await db.quit()

      // 2. Back up.
      const backup = await backupNow()
      expect(backup.code, backup.stderr).toBe(0)
      const done = events(backup.stdout).find(
        (e) => e.event === "backup.completed"
      )
      expect(done).toBeDefined()
      const file = done!.file as string
      expect(file).toMatch(/^apollon-db-\d{8}T\d{6}Z\.rdb$/)
      expect(done!.keys).toBeGreaterThan(0)
      expect((await compose(["run", "--rm", "db-backup", "check"])).code).toBe(
        0
      )
      // Integrity, sealing and permissions as the off-host copy sees them.
      const inspect = await mustCompose([
        "run",
        "--rm",
        "--no-deps",
        "--entrypoint",
        "sh",
        "db-backup",
        "-c",
        "cd /backups && sha256sum -c apollon-db-*.rdb.sha256 && " +
          "stat -c '%a %n' . apollon-db-* && ls -A && cat status.json",
      ])
      expect(inspect.stdout).toContain(`${file}: OK`)
      expect(inspect.stdout).toMatch(/^700 \.$/m)
      expect(inspect.stdout).toContain(`400 ${file}\n`)
      expect(inspect.stdout).toContain(`400 ${file}.sha256`)
      expect(inspect.stdout).not.toContain(".partial")
      expect(inspect.stdout).toContain('"status":"ok"')

      // 3. Lose the database: container and volume.
      await mustCompose(["down", "-v"])

      // 4. Restore into a fresh volume, then start the database as deployed.
      const restored = await compose([
        "--profile",
        "restore",
        "run",
        "--rm",
        "db-restore",
        file,
      ])
      expect(restored.code, restored.stderr).toBe(0)
      expect(events(restored.stdout).map((e) => e.event)).toContain(
        "restore.completed"
      )
      await mustCompose(["up", "-d", "--wait", "db"])

      // 5. The app opens the diagram and its saved version history.
      db = await connectDb()
      try {
        const app = request(appFor(db))
        const head = await app.get(`/api/diagrams/${id}`)
        expect(head.status).toBe(200)
        expect(head.body.title).toBe("Backed up")

        const list = await app.get(`/api/diagrams/${id}/versions`)
        expect(list.status).toBe(200)
        const versions = list.body.versions as Array<{
          id: string
          name?: string
        }>
        expect(versions.find((v) => v.id === versionId)?.name).toBe(
          "Before the backup"
        )

        const body = await app.get(`/api/diagrams/${id}/versions/${versionId}`)
        expect(body.status).toBe(200)
        expect(JSON.stringify(body.body)).toContain("Backed up")
      } finally {
        await db.quit()
      }
    },
    LONG
  )

  it(
    "refuses to restore over a running database",
    async () => {
      const [file] = await listBackups()
      expect(file).toBeDefined()
      const r = await compose([
        "--profile",
        "restore",
        "run",
        "--rm",
        "db-restore",
        file!,
      ])
      expect(r.code).not.toBe(0)
      expect(r.stdout).toContain("stop the database first")
    },
    LONG
  )

  it(
    "keeps the newest BACKUP_KEEP backups and refuses to rotate out good ones for an emptied database",
    async () => {
      const db = await connectDb()
      try {
        for (let i = 0; i < 30; i++) await db.set(`filler:${i}`, "x")

        for (let i = 0; i < 2; i++) {
          const r = await backupNow({ BACKUP_KEEP: "2" })
          expect(r.code, r.stdout + r.stderr).toBe(0)
          await new Promise((resolve) => setTimeout(resolve, 1100))
        }
        const kept = await listBackups()
        expect(kept).toHaveLength(2)

        await db.flushAll()
        const emptied = await backupNow({ BACKUP_KEEP: "2" })
        expect(emptied.code).not.toBe(0)
        expect(emptied.stdout).toContain("set BACKUP_ALLOW_SHRINK=1 to accept")
        expect(await listBackups()).toEqual(kept)

        const health = await compose(["run", "--rm", "db-backup", "check"])
        expect(health.code).not.toBe(0)
        expect(health.stdout).toContain("last backup run failed")
      } finally {
        await db.quit()
      }
    },
    LONG
  )
})
