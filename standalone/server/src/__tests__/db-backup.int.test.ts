// End-to-end test of the backup service in docker/compose.db.yml, run through
// Docker Compose exactly as deployed: back up, lose the database (container and
// volume), restore with the db-restore service, and open the diagram and its
// version history through the app again. ops/backups.md documents the
// procedure this test exercises.
import { execFile } from "node:child_process"
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { fileURLToPath } from "node:url"
import { promisify } from "node:util"
import request from "supertest"
import { afterAll, beforeAll, describe, expect, it } from "vitest"
import { loadConfig } from "../config.js"
import { buildApp } from "../http/app.js"
import { bootLoadFunction, createRedisClient, k, type Redis } from "../redis.js"
import { drainAutoVersionInflight } from "../services/autoVersion.js"
import { recordErasure } from "../services/erasureJournal.js"

const run = promisify(execFile)
const ROOT = fileURLToPath(new URL("../../../../", import.meta.url))
const COMPOSE_DB = join(ROOT, "docker/compose.db.yml")
const PROJECT = `apollon-backup-test-${process.pid}-${Date.now()}`
// Never the deployment's external apollon-network: a stack running on the same
// host must not see the test's `db`, nor the test reach its database.
const NETWORK = `${PROJECT}-net`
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
let erasureDir: string
let override: string

interface Result {
  code: number
  stdout: string
  stderr: string
}

async function sh(
  cmd: string,
  args: string[],
  env = {},
  input = ""
): Promise<Result> {
  try {
    const pending = run(cmd, args, {
      env: { ...process.env, ...env },
      maxBuffer: 16 * 1024 * 1024,
    })
    // Always close stdin: restores read the erased-diagram list from it.
    pending.child.stdin?.end(input)
    const { stdout, stderr } = await pending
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
function compose(
  args: string[],
  env: Record<string, string> = {},
  file = COMPOSE_DB,
  input = ""
) {
  return sh(
    "docker",
    ["compose", "-p", PROJECT, "-f", file, "-f", override, ...args],
    {
      APOLLON_DB_BACKUP_DIR: backupDir,
      APOLLON_ERASURE_DIR: erasureDir,
      ...env,
    },
    input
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
      ERASURE_JOURNAL_PATH: join(erasureDir, "journal"),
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
  erasureDir = join(workDir, "erasures")
  mkdirSync(erasureDir)
  writeFileSync(join(erasureDir, "journal"), "covered-since-v2 1000000000\n")
  override = join(workDir, "compose.test.yml")
  // The deployed file publishes no port; the test reaches the db from the
  // host. It also replaces the external apollon-network with a network of its
  // own, which Compose creates and `down` removes.
  writeFileSync(
    override,
    [
      "services:",
      "  db:",
      '    ports: ["127.0.0.1::6379"]',
      "networks:",
      "  apollon-network:",
      `    name: ${NETWORK}`,
      "    external: false",
      "",
    ].join("\n")
  )
  await mustCompose(["up", "-d", "--wait", "db"])
}, LONG)

afterAll(async () => {
  await sh("docker", ["rm", "-f", LOADING()])
  await compose(["--profile", "restore", "down", "-v", "--remove-orphans"])
  await sh("docker", ["volume", "rm", "-f", PRESERVED()])
  await sh("docker", ["network", "rm", NETWORK])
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

const VOLUME = () => `${PROJECT}_valkeydata`
const PRESERVED = () => `${PROJECT}_valkeydata_pre_restore`
const LOADING = () => `${PROJECT}-loading`

/** sha256 of every file in a volume, read through a read-only mount. */
async function volumeDigest(volume: string): Promise<string> {
  const r = await sh("docker", [
    "run",
    "--rm",
    "--network",
    "none",
    "-v",
    `${volume}:/data:ro`,
    "--entrypoint",
    "sh",
    productionValkeyImage(),
    "-c",
    "cd /data && find . -type f | sort | xargs -r sha256sum",
  ])
  if (r.code !== 0) throw new Error(r.stderr)
  return r.stdout
}

/** The documented full restore; `erased` is the erased-diagram list (stdin). */
function restoreRun(file: string, erased = "", extra: string[] = []) {
  return compose(
    [
      "--profile",
      "restore",
      "run",
      "--rm",
      "-T",
      ...extra,
      "db-restore",
      file,
      "--erased-ids",
      "-",
    ],
    {},
    COMPOSE_DB,
    erased
  )
}

/** The documented single-diagram restore, through the running db-backup. */
function restoreDiagram(file: string, id: string, erased = "") {
  return compose(
    [
      "exec",
      "-T",
      "db-backup",
      "sh",
      "/tmp/apollon-backup",
      "restore-diagram",
      file,
      id,
      "--erased-ids",
      "-",
    ],
    {},
    COMPOSE_DB,
    erased
  )
}

/** UTC backup timestamp (as in the file names) `days` days ago. */
function stamp(daysAgo: number): string {
  return new Date(Date.now() - daysAgo * 86_400_000)
    .toISOString()
    .replace(/[-:]/g, "")
    .replace(/\.\d{3}Z$/, "Z")
}

async function expectDiagram(
  id: string,
  versionId: string,
  title = "Backed up"
) {
  const versionName =
    title === "Backed up" ? "Before the backup" : `${title} version`
  const db = await connectDb()
  try {
    const app = request(appFor(db))
    const head = await app.get(`/api/diagrams/${id}`)
    expect(head.status).toBe(200)
    expect(head.body.title).toBe(title)
    const list = await app.get(`/api/diagrams/${id}/versions`)
    expect(list.status).toBe(200)
    const versions = list.body.versions as Array<{ id: string; name?: string }>
    expect(versions.find((v) => v.id === versionId)?.name).toBe(versionName)
    const body = await app.get(`/api/diagrams/${id}/versions/${versionId}`)
    expect(body.status).toBe(200)
    expect(JSON.stringify(body.body)).toContain(title)
    const persistence = String(await db.sendCommand(["INFO", "persistence"]))
    expect(persistence).toMatch(/aof_enabled:1/)
  } finally {
    await db.quit()
  }
}

describe("db-backup service", () => {
  it(
    "restores a lost database by the documented procedure, and the restored data survives a restart",
    async () => {
      // 1. A diagram with a named version, written through the app.
      const db = await connectDb()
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

      // 3. The full-restore procedure of ops/backups.md.
      await mustCompose(["stop", "db"])
      // Docker itself refuses to remove a volume a container still uses.
      const inUse = await sh("docker", ["volume", "rm", VOLUME()])
      expect(inUse.code).not.toBe(0)
      await mustCompose(["rm", "-f", "db"])
      await sh("docker", ["volume", "create", PRESERVED()])
      const kept = await sh("docker", [
        "run",
        "--rm",
        "-v",
        `${VOLUME()}:/from:ro`,
        "-v",
        `${PRESERVED()}:/to`,
        "--entrypoint",
        "sh",
        productionValkeyImage(),
        "-c",
        "cp -a /from/. /to/",
      ])
      expect(kept.code, kept.stderr).toBe(0)
      const removed = await sh("docker", ["volume", "rm", VOLUME()])
      expect(removed.code, removed.stderr).toBe(0)

      const restored = await restoreRun(file)
      expect(restored.code, restored.stdout + restored.stderr).toBe(0)
      expect(events(restored.stdout).map((e) => e.event)).toContain(
        "restore.completed"
      )
      await mustCompose(["up", "-d", "--wait", "db"])

      // 4. The app opens the diagram and its saved version history...
      await expectDiagram(id, versionId)
      // ...and the restored data is the database's own persistence: it
      // survives a restart with the normal service configuration.
      await mustCompose(["restart", "db"])
      await mustCompose(["up", "-d", "--wait", "db"])
      await expectDiagram(id, versionId)
      expect(await volumeDigest(PRESERVED())).toContain("appendonly.aof")
    },
    LONG
  )

  it(
    "refuses to restore over a live database, ready or still loading, without touching its data",
    async () => {
      const [file] = await listBackups()
      expect(file).toBeDefined()

      // Ready and serving.
      const before = await volumeDigest(VOLUME())
      const ready = await restoreRun(file!)
      expect(ready.code).not.toBe(0)
      expect(ready.stdout).toContain("is not empty")
      expect(await volumeDigest(VOLUME())).toBe(before)

      // Not ready: a Valkey still loading its data, reachable as `db`. Put
      // enough keys into the AOF base for a slow, observable load.
      const db = await connectDb()
      for (let i = 0; i < 200; i++) await db.set(`filler:${i}`, "x")
      await db.sendCommand(["BGREWRITEAOF"])
      for (let i = 0; i < 100; i++) {
        const p = String(await db.sendCommand(["INFO", "persistence"]))
        if (
          /aof_rewrite_in_progress:0/.test(p) &&
          /aof_rewrite_scheduled:0/.test(p)
        )
          break
        await new Promise((resolve) => setTimeout(resolve, 100))
      }
      const keys = Number(await db.sendCommand(["DBSIZE"]))
      await db.quit()
      await mustCompose(["stop", "db"])
      const stopped = await volumeDigest(VOLUME())
      const started = await sh("docker", [
        "run",
        "-d",
        "--name",
        LOADING(),
        "--network",
        NETWORK,
        "--network-alias",
        "db",
        "-v",
        `${VOLUME()}:/data`,
        productionValkeyImage(),
        "valkey-server",
        "--dir",
        "/data",
        "--appendonly",
        "yes",
        "--appendfsync",
        "everysec",
        // About 60 s for ~200 keys: long enough to observe "not ready".
        "--key-load-delay",
        "300000",
      ])
      expect(started.code, started.stderr).toBe(0)
      // valkey-cli itself blocks against a loading server, so read its log:
      // loading has started and it is not ready yet.
      const serverLog = () =>
        sh("docker", ["logs", LOADING()]).then((r) => r.stdout + r.stderr)
      const stillLoading = async () => {
        const log = await serverLog()
        return /Loading/.test(log) && !/Ready to accept connections/.test(log)
      }
      for (let i = 0; i < 50 && !(await stillLoading()); i++) {
        await new Promise((resolve) => setTimeout(resolve, 100))
      }
      expect(await stillLoading(), await serverLog()).toBe(true)

      const loading = await restoreRun(file!)
      expect(loading.code).not.toBe(0)
      expect(loading.stdout).toContain("is not empty")
      // Even into an empty directory: any answer, or none in time, refuses.
      const answered = await compose([
        "--profile",
        "restore",
        "run",
        "--rm",
        "-e",
        "DATA_DIR=/tmp/empty",
        "--entrypoint",
        "sh",
        "db-restore",
        "-c",
        'mkdir -p /tmp/empty && printf "%s" "$APOLLON_BACKUP_SCRIPT" > /tmp/s && ' +
          `sh /tmp/s restore ${file} --erased-ids - </dev/null`,
      ])
      expect(answered.code).not.toBe(0)
      expect(answered.stdout, answered.stdout + answered.stderr).toMatch(
        /answered \(LOADING|did not answer cleanly/
      )

      // Both refusals happened while the server was still not ready.
      expect(await stillLoading(), await serverLog()).toBe(true)

      // SIGKILL: no shutdown save that could itself change the files.
      await sh("docker", ["kill", "-s", "KILL", LOADING()])
      await sh("docker", ["rm", "-f", LOADING()])
      expect(await volumeDigest(VOLUME())).toBe(stopped)
      await mustCompose(["up", "-d", "--wait", "db"])
      const after = await connectDb()
      try {
        expect(Number(await after.sendCommand(["DBSIZE"]))).toBe(keys)
      } finally {
        await after.quit()
      }
    },
    LONG
  )

  it(
    "deletes backups older than the retention after a successful run, and nothing while backups fail",
    async () => {
      // A current backup of the ~200 keys the previous test left behind.
      const fresh = await backupNow()
      expect(fresh.code, fresh.stdout + fresh.stderr).toBe(0)
      const file = events(fresh.stdout).find(
        (e) => e.event === "backup.completed"
      )!.file as string
      // Backups from 20, 15 and 13 days ago, made from a real one.
      const old = [20, 15, 13].map((d) => `apollon-db-${stamp(d)}.rdb`)
      await mustCompose([
        "run",
        "--rm",
        "--no-deps",
        "--entrypoint",
        "sh",
        "db-backup",
        "-c",
        old
          .map(
            (o) =>
              `cp /backups/${file} /backups/${o} && ` +
              `sed 's/${file}/${o}/' /backups/${file}.sha256 > /backups/${o}.sha256`
          )
          .join(" && "),
      ])
      const before = await listBackups()
      expect(before).toEqual(expect.arrayContaining(old))

      // A failing run (the database was emptied) deletes nothing.
      const db = await connectDb()
      try {
        await db.flushAll()
        const emptied = await backupNow()
        expect(emptied.code).not.toBe(0)
        expect(emptied.stdout).toContain("set BACKUP_ALLOW_SHRINK=1 to accept")
        expect(await listBackups()).toEqual(before)
        const health = await compose(["run", "--rm", "db-backup", "check"])
        expect(health.code).not.toBe(0)
        expect(health.stdout).toContain("last backup run failed")

        // Accepted deliberately: the run succeeds and prunes by age.
        await db.set("after:flush", "x")
        const accepted = await backupNow({ BACKUP_ALLOW_SHRINK: "1" })
        expect(accepted.code, accepted.stdout + accepted.stderr).toBe(0)
        const pruned = events(accepted.stdout)
          .filter((e) => e.event === "backup.pruned")
          .map((e) => e.file)
        expect(pruned.sort()).toEqual([old[0], old[1]].sort())
        const after = await listBackups()
        expect(after).toContain(old[2])
        expect(after).not.toContain(old[0])
        expect(after).not.toContain(old[1])
        expect(
          (await compose(["run", "--rm", "db-backup", "check"])).code
        ).toBe(0)
      } finally {
        await db.quit()
      }
    },
    LONG
  )

  it(
    "keeps diagram, version and note erasures and write-link revocations across recovery",
    async () => {
      await mustCompose(["up", "-d", "--wait", "db", "db-backup"])
      // Two synthetic diagrams, each with a named version.
      let db = await connectDb()
      const owner = request.agent(appFor(db))
      const make = async (title: string) => {
        const created = await owner.post("/api/diagrams").send(diagram(title))
        expect(created.status).toBe(201)
        const id = created.body.id as string
        const v = await owner.post(`/api/diagrams/${id}/versions`).send({
          name: `${title} version`,
          description: "named version",
          body: { ...diagram(title), id },
        })
        expect(v.status).toBe(201)
        return {
          id,
          vid: v.body.id as string,
          writeToken: created.body.writeToken as string,
          cookie: (created.headers["set-cookie"] as string[])
            .map((value) => value.split(";")[0])
            .join("; "),
        }
      }
      const ordinary = await make("Ordinary")
      const erased = await make("Erased later")
      const path = `/api/diagrams/${ordinary.id}`
      const makeVersion = async (name: string, description: string) => {
        const response = await owner.post(`${path}/versions`).send({
          name,
          description,
          body: { ...diagram("Ordinary"), id: ordinary.id },
        })
        expect(response.status).toBe(201)
        return response.body.id as string
      }
      const deleted = await makeVersion("Erase this version", "Erased with it")
      const cleared = await makeVersion(
        "Retain this version",
        "Erase this note"
      )
      const replaced = await makeVersion("Edited note", "Superseded note")
      expect(
        (
          await owner.patch(`${path}/versions/${replaced}`).send({
            description: "Replacement note",
          })
        ).status
      ).toBe(200)
      const deletedBody = await db.get(k.versionBody(ordinary.id, deleted))
      const deletedMeta = await db.hGetAll(k.versionMeta(ordinary.id, deleted))
      const clearedMeta = await db.hGetAll(k.versionMeta(ordinary.id, cleared))
      await drainAutoVersionInflight()
      // A diagram id starting with "-" (base64url ids can): it must not be
      // mistaken for a command-line option anywhere in the erasure checks.
      const dashId = "-backupDashId1"
      const dashKeys = [
        `diagram:{${dashId}}`,
        `diagram:{${dashId}}:meta`,
        `diagram:{${dashId}}:versions`,
        `diagram:{${dashId}}:version:v1`,
      ]
      await db.sendCommand(["JSON.SET", dashKeys[0]!, "$", '{"title":"dash"}'])
      await db.sendCommand(["HSET", dashKeys[1]!, "title", "dash"])
      await db.sendCommand(["ZADD", dashKeys[2]!, "1", "v1"])
      await db.sendCommand(["SET", dashKeys[3]!, "body"])
      const backup = await backupNow({ BACKUP_ALLOW_SHRINK: "1" })
      expect(backup.code, backup.stdout + backup.stderr).toBe(0)
      const file = events(backup.stdout).find(
        (e) => e.event === "backup.completed"
      )!.file as string
      // Erased after the snapshot (an in-app delete; an erasure request is
      // handled the same way).
      expect((await owner.delete(`/api/diagrams/${erased.id}`)).status).toBe(
        204
      )
      expect((await owner.delete(`${path}/versions/${deleted}`)).status).toBe(
        204
      )
      expect(
        (
          await owner.patch(`${path}/versions/${cleared}`).send({
            description: "",
          })
        ).status
      ).toBe(200)
      const reset = await owner.post(`${path}/reset-links`).send({})
      expect(reset.status).toBe(200)
      for (const token of [ordinary.writeToken, reset.body.writeToken]) {
        expect(typeof token).toBe("string")
      }

      const assertRecoveredHistoryAndAccess = async () => {
        const conn = await connectDb()
        try {
          const api = request(appFor(conn))
          const list = await api.get(`${path}/versions`)
          expect(list.status).toBe(200)
          expect(list.body.versions).toEqual(
            expect.arrayContaining([
              expect.objectContaining({
                id: ordinary.vid,
                description: "named version",
              }),
              expect.objectContaining({ id: cleared, description: "" }),
              expect.objectContaining({
                id: replaced,
                description: "Replacement note",
              }),
            ])
          )
          expect(list.body.versions).not.toEqual(
            expect.arrayContaining([expect.objectContaining({ id: deleted })])
          )
          expect((await api.get(`${path}/versions/${deleted}`)).status).toBe(
            404
          )
          expect(await conn.exists(k.versionMeta(ordinary.id, deleted))).toBe(0)
          expect(
            await conn.zScore(k.versionsIndex(ordinary.id), deleted)
          ).toBeNull()
          for (const token of [
            ordinary.writeToken,
            reset.body.writeToken as string,
          ]) {
            const denied = await api
              .put(path)
              .set("Authorization", `Bearer ${token}`)
              .send(diagram("Denied synthetic edit"))
            expect(denied.status).toBe(401)
          }
          const reader = await api.get(path)
          expect(reader.status).toBe(200)
          expect(reader.body).toMatchObject({
            title: "Ordinary",
            canWrite: false,
          })
          const owned = await api.get(path).set("Cookie", ordinary.cookie)
          expect(owned.status).toBe(200)
          expect(owned.body.canWrite).toBe(true)
          expect(
            (
              await api
                .put(path)
                .set("Authorization", `Bearer ${owned.body.writeToken}`)
                .send(diagram("Ordinary"))
            ).status
          ).toBe(200)
          await drainAutoVersionInflight()
        } finally {
          await conn.quit()
        }
      }

      await recordErasure(join(erasureDir, "journal"), dashId)
      // Simulate a rollback volume with an interrupted erasure: the
      // journal has the intent but the diagram family is still present.
      expect(deletedBody).not.toBeNull()
      await db
        .multi()
        .set(k.versionBody(ordinary.id, deleted), deletedBody!)
        .hSet(k.versionMeta(ordinary.id, deleted), deletedMeta)
        .zAdd(k.versionsIndex(ordinary.id), { score: 1, value: deleted })
        .del(k.versionMeta(ordinary.id, cleared))
        .hSet(k.versionMeta(ordinary.id, cleared), clearedMeta)
        .exec()
      const prepareRollback = (timestamp: string) =>
        compose([
          "run",
          "--rm",
          "--no-deps",
          "-T",
          "db-backup",
          "prepare-rollback",
          timestamp,
          "--erased-ids",
          "-",
        ])
      const uncovered = await prepareRollback("20010101T000000Z")
      expect(uncovered.code).not.toBe(0)
      expect(uncovered.stdout).toContain("does not cover the snapshot")
      expect(await db.exists(dashKeys[0]!)).toBe(1)
      const timestamp = file.replace(/^apollon-db-/, "").replace(/\.rdb$/, "")
      const prepared = await prepareRollback(timestamp)
      expect(prepared.code, prepared.stdout + prepared.stderr).toBe(0)
      expect(events(prepared.stdout)).toContainEqual(
        expect.objectContaining({
          event: "rollback.prepared",
          reErased: 1,
          reErasedVersions: 1,
          reErasedNotes: 1,
        })
      )
      expect(prepared.stdout).not.toContain(dashId)
      expect(await db.exists(dashKeys[0]!)).toBe(0)
      expect(await db.exists(dashKeys[3]!)).toBe(0)
      await db.quit()
      await assertRecoveredHistoryAndAccess()
      await mustCompose(["restart", "db"])
      await mustCompose(["up", "-d", "--wait", "db"])
      const afterRestart = await prepareRollback(timestamp)
      expect(afterRestart.code, afterRestart.stdout + afterRestart.stderr).toBe(
        0
      )
      expect(events(afterRestart.stdout)).toContainEqual(
        expect.objectContaining({
          event: "rollback.prepared",
          reErased: 0,
          reErasedVersions: 0,
          reErasedNotes: 0,
        })
      )
      await assertRecoveredHistoryAndAccess()
      const keysOf = async (id: string) => {
        const conn = await connectDb()
        try {
          return (
            (await conn.sendCommand(["KEYS", `diagram:{${id}}*`])) as string[]
          ).length
        } finally {
          await conn.quit()
        }
      }
      /** Keys of a diagram in the restored volume's dump.rdb (read-only copy). */
      const keysInDump = async (id: string) => {
        const r = await sh("docker", [
          "run",
          "--rm",
          "--network",
          "none",
          "-v",
          `${VOLUME()}:/d:ro`,
          "--entrypoint",
          "sh",
          productionValkeyImage(),
          "-c",
          'cp /d/dump.rdb /tmp/x.rdb && set -- && for m in /usr/lib/valkey/*.so; do set -- "$@" --loadmodule "$m"; done && ' +
            'valkey-server --port 0 --unixsocket /tmp/s --dir /tmp --dbfilename x.rdb --appendonly no --save "" --daemonize yes "$@" >/dev/null && ' +
            "until valkey-cli -s /tmp/s PING 2>/dev/null | grep -q PONG; do sleep 0.1; done && " +
            `valkey-cli -s /tmp/s --scan --pattern 'diagram:{${id}}*' | wc -l`,
        ])
        expect(r.code, r.stderr).toBe(0)
        return Number(r.stdout.trim())
      }

      const state = async (id: string, vid: string) => {
        const conn = await connectDb()
        try {
          const app = request(appFor(conn))
          const list = await app.get(`/api/diagrams/${id}/versions`)
          return {
            head: (await app.get(`/api/diagrams/${id}`)).status,
            listedVersions:
              list.status === 200
                ? (list.body.versions as unknown[]).length
                : 0,
            version: (await app.get(`/api/diagrams/${id}/versions/${vid}`))
              .status,
            keys: (
              (await conn.sendCommand(["KEYS", `diagram:{${id}}*`])) as string[]
            ).length,
          }
        } finally {
          await conn.quit()
        }
      }
      const gone = { head: 404, listedVersions: 0, version: 404, keys: 0 }

      // Full restore by the documented procedure.
      await mustCompose(["stop", "db", "db-backup"])
      await mustCompose(["rm", "-f", "db", "db-backup"])
      expect((await sh("docker", ["volume", "rm", VOLUME()])).code).toBe(0)
      // Without the list, or with anything that is not an id: refused, and
      // the new volume stays empty.
      for (const [input, args] of [
        ["", ["--profile", "restore", "run", "--rm", "-T", "db-restore", file]],
        [`${erased.id}\n*\n`, null],
      ] as const) {
        const refused = args
          ? await compose([...args], {}, COMPOSE_DB, input)
          : await restoreRun(file, input)
        expect(refused.code).not.toBe(0)
        expect(refused.stdout).toMatch(/erased/)
      }
      expect(await volumeDigest(VOLUME())).toBe("")
      const journalPath = join(erasureDir, "journal")
      const evidence = readFileSync(journalPath)
      try {
        rmSync(journalPath)
        const missing = await restoreRun(file)
        expect(missing.code).not.toBe(0)
        expect(missing.stdout).toContain("journal missing")
        writeFileSync(journalPath, "covered-since-v2 9999999999\n")
        const noCoverage = await restoreRun(file)
        expect(noCoverage.code).not.toBe(0)
        expect(noCoverage.stdout).toContain("does not cover the snapshot")
        writeFileSync(journalPath, "covered-since 1000000000\n")
        const olderSchema = await restoreRun(file)
        expect(olderSchema.code).not.toBe(0)
        expect(olderSchema.stdout).toContain("does not cover the snapshot")
        writeFileSync(
          journalPath,
          Buffer.concat([
            evidence,
            Buffer.from("1000000010 diagram version invalid\n"),
          ])
        )
        const malformed = await restoreRun(file)
        expect(malformed.code).not.toBe(0)
        expect(malformed.stdout).toContain("journal malformed")
        writeFileSync(journalPath, evidence.subarray(0, -1))
        const truncated = await restoreRun(file)
        expect(truncated.code).not.toBe(0)
        expect(truncated.stdout).toContain("incomplete record")
        expect(await volumeDigest(VOLUME())).toBe("")
      } finally {
        writeFileSync(journalPath, evidence)
      }
      const restored = await restoreRun(file)
      expect(restored.code, restored.stdout + restored.stderr).toBe(0)
      const done = events(restored.stdout).find(
        (e) => e.event === "restore.completed"
      )!
      expect(done).toMatchObject({
        erasedListed: 2,
        reErased: 2,
        rotatedLinks: 1,
        reErasedVersions: 1,
        reErasedNotes: 1,
      })
      expect(restored.stdout).not.toContain(erased.id)
      expect(restored.stdout).not.toContain(dashId)
      // No unfiltered copy stays in the volume: dump.rdb was rewritten.
      expect(await keysInDump(erased.id)).toBe(0)
      expect(await keysInDump(dashId)).toBe(0)
      expect(await keysInDump(ordinary.id)).toBeGreaterThan(0)
      await mustCompose(["up", "-d", "--wait", "db", "db-backup"])
      await expectDiagram(ordinary.id, ordinary.vid, "Ordinary")
      await assertRecoveredHistoryAndAccess()
      expect(await state(erased.id, erased.vid)).toEqual(gone)
      expect(await keysOf(dashId)).toBe(0)
      await mustCompose(["restart", "db"])
      await mustCompose(["up", "-d", "--wait", "db"])
      expect(await state(erased.id, erased.vid)).toEqual(gone)
      await assertRecoveredHistoryAndAccess()

      // Single-diagram restore: the ordinary diagram comes back, the erased
      // one is refused, and nothing runs without the list.
      // The ordinary diagram is lost in the live database (deleted without
      // an erasure: no entry on the erased list).
      db = await connectDb()
      const lost = (await db.sendCommand([
        "KEYS",
        `diagram:{${ordinary.id}}*`,
      ])) as string[]
      expect(lost.length).toBeGreaterThan(0)
      await db.sendCommand(["DEL", ...lost])
      await db.quit()
      const none = await compose(
        [
          "exec",
          "-T",
          "db-backup",
          "sh",
          "/tmp/apollon-backup",
          "restore-diagram",
          file,
          ordinary.id,
        ],
        {},
        COMPOSE_DB,
        ""
      )
      expect(none.code).not.toBe(0)
      for (const id of [erased.id, dashId]) {
        const blocked = await restoreDiagram(file, id)
        expect(blocked.code).not.toBe(0)
        expect(blocked.stdout).toContain("must not be restored")
        expect(blocked.stdout).not.toContain(id)
        expect(await keysOf(id)).toBe(0)
      }
      const back = await restoreDiagram(file, ordinary.id)
      expect(back.code, back.stdout + back.stderr).toBe(0)
      expect(events(back.stdout)).toContainEqual(
        expect.objectContaining({
          event: "restore-diagram.completed",
          reErasedVersions: 1,
          reErasedNotes: 1,
        })
      )
      await expectDiagram(ordinary.id, ordinary.vid, "Ordinary")
      await assertRecoveredHistoryAndAccess()
      expect(await state(erased.id, erased.vid)).toEqual(gone)
    },
    LONG
  )

  it(
    "accepts keys that expire while the restore runs",
    async () => {
      await mustCompose(["up", "-d", "--wait", "db"])
      const db = await connectDb()
      let persistent: number
      try {
        await db.flushAll()
        for (let i = 0; i < 10; i++) await db.set(`keep:${i}`, "x")
        // Alive when the backup is taken and loaded, gone before the restore's
        // AOF rewrite (BACKUP_TEST_PAUSE_BEFORE_AOF below).
        for (let i = 0; i < 5; i++) {
          await db.set(`brief:${i}`, "x", { PX: 30_000 })
        }
        persistent = Number(await db.sendCommand(["DBSIZE"])) - 5
      } finally {
        await db.quit()
      }
      const backup = await backupNow({ BACKUP_ALLOW_SHRINK: "1" })
      expect(backup.code, backup.stdout + backup.stderr).toBe(0)
      const file = events(backup.stdout).find(
        (e) => e.event === "backup.completed"
      )!.file as string

      await mustCompose(["stop", "db"])
      await mustCompose(["rm", "-f", "db"])
      expect((await sh("docker", ["volume", "rm", VOLUME()])).code).toBe(0)
      const restored = await restoreRun(file, "", [
        "-e",
        "BACKUP_TEST_PAUSE_BEFORE_AOF=30",
      ])
      expect(restored.code, restored.stdout + restored.stderr).toBe(0)
      const done = events(restored.stdout).find(
        (e) => e.event === "restore.completed"
      )!
      expect(done.expiredDuringRestore).toBe(5)
      expect(done.keys).toBe(persistent)

      await mustCompose(["up", "-d", "--wait", "db"])
      const after = await connectDb()
      try {
        expect(Number(await after.sendCommand(["DBSIZE"]))).toBe(persistent)
        expect(await after.get("keep:0")).toBe("x")
      } finally {
        await after.quit()
      }
    },
    LONG
  )

  it(
    "redeploys db-backup when only its script changes, and never restarts db",
    async () => {
      await mustCompose(["up", "-d", "--wait", "db", "db-backup"])
      const id = async (service: string) =>
        (await mustCompose(["ps", "-q", service])).stdout.trim()
      const [db, backup] = [await id("db"), await id("db-backup")]
      expect(db).not.toBe("")
      expect(backup).not.toBe("")

      // The same file with one extra comment line in the script.
      const changed = join(workDir, "compose.changed.yml")
      const original = readFileSync(COMPOSE_DB, "utf8")
      const marker = "#!/bin/sh\n"
      expect(original).toContain(marker)
      writeFileSync(
        changed,
        original.replace(marker, marker + "        # changed\n")
      )
      const redeploy = await compose(
        ["up", "-d", "--wait", "db", "db-backup"],
        {},
        changed
      )
      expect(redeploy.code, redeploy.stderr).toBe(0)
      expect(await id("db")).toBe(db)
      expect(await id("db-backup")).not.toBe(backup)
      const inside = await compose(
        [
          "exec",
          "-T",
          "db-backup",
          "sh",
          "-c",
          "grep -c '^# changed$' /tmp/apollon-backup",
        ],
        {},
        changed
      )
      expect(inside.stdout.trim()).toBe("1")
    },
    LONG
  )
})
