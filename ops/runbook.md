---
id: runbook
title: Runbook
description: On-call reference for the most likely production issues.
---

# Apollon Standalone runbook

On-call reference for the most likely production issues. Pair with the
[Version history](https://ls1intum.github.io/Apollon/contributor/development/diagram-version-history) contributor doc
for architecture context.

## Health & quick triage

```bash
# Liveness — Express up + Redis ping reachable.
curl -fsS https://<host>/health
# Returns 200 {"status":"ok"} or 503 on Redis trouble.
```

The server logs are JSON via Pino; correlate by `requestId`:

```bash
# Find every event for a given request:
journalctl -u apollon-standalone -o cat | grep '"requestId":"<id>"'
```

## Stuck or missing snapshot

Symptom: user clicked "Save version," POST returned 5xx, the version
doesn't appear after refresh.

```bash
# Inspect the diagram family.
redis-cli SCAN 0 MATCH 'diagram:{<id>}*' COUNT 200
redis-cli ZRANGE 'diagram:{<id>}:versions' 0 -1 WITHSCORES
redis-cli HGETALL 'diagram:{<id>}:meta'
```

If a version body exists at `diagram:{<id>}:version:<vid>` but is not in
the ZSET index, **delete the orphan**:

```bash
redis-cli DEL 'diagram:{<id>}:version:<vid>' 'diagram:{<id>}:version:<vid>:meta'
```

If a ZSET entry has no body, drop it from the index:

```bash
redis-cli ZREM 'diagram:{<id>}:versions' '<vid>'
```

## Corrupt RedisJSON HEAD

Symptom: GET `/api/diagrams/:id` returns 500 INTERNAL with a JSON parse error
in the logs.

```bash
redis-cli JSON.GET 'diagram:{<id>}' '$'
```

If the JSON is truly corrupt and there is no recoverable HEAD:

1. List versions: `redis-cli ZRANGE 'diagram:{<id>}:versions' 0 -1`
2. Pick the most recent version with `ZREVRANGE`.
3. Restore it via the API: `POST /api/diagrams/:id/versions/<vid>/restore`

## 503 spike

Symptom: `/health` flips to 503; client requests fail with
`REDIS_UNAVAILABLE`.

1. `systemctl status apollon-standalone` — is Express up?
2. `systemctl status redis-stack-server` — is Redis up?
3. `redis-cli INFO replication` — is the primary writable?
4. `redis-cli INFO persistence` — AOF rewrite stuck?
5. `redis-cli FUNCTION LIST` — is the `apollon` library loaded? If not,
   restart the server (boot re-loads idempotently).

## OWNER_SECRET rotation

Rotating `OWNER_SECRET` invalidates **all** soft-ownership claims for
existing diagrams. Users will see the confirm-twice friction prompt on
destructive operations until they re-create the diagram.

Steps:

1. Generate a new secret: `openssl rand -hex 32`
2. Update the deployment env (`OWNER_SECRET=<new>`) and restart the server.
3. Communicate the rotation to active users — destructive ops will now
   show "Heads up — this diagram was originally created in a different
   browser. Continue?"

## Backup posture

Shared diagrams expire 120 days after their last use. The database writes an
AOF with `appendfsync everysec` (up to ~1s of writes lost on a hard crash), and
the `db-backup` service removes verified backups older than 14 days from
`/srv/backups/apollon` after a successful run. Failed runs leave the existing
copies in place. Off-host backup remains a separate rollout. Snapshot and restore
endpoints do not call `WAIT` — see `operations.md → Durability` for the
rationale.

If `db-backup` shows `(unhealthy)`, read its log and `status.json`; restoring
one diagram or the whole database is described in [`backups.md`](./backups.md).

## Function reload

The server boot-loads the apollon Lua library via `FUNCTION LOAD REPLACE`.
Verify with:

```bash
redis-cli FUNCTION LIST
# Expected library name: apollon
# Expected functions:    commit_snapshot, restore_version, list_versions_before
```

If the library is missing, restart the server (boot-load is idempotent).

## Clearing all version data

For GDPR right-to-erasure on a single diagram:

Record the erasure in the host journal before issuing a direct database
deletion. Use the same ID in both commands. Stop if journal recording fails.
Keep the app server stopped for the operator append and deletion so the
journal has one writer. Run operator erasures serially.

```bash
ID='<id>'
APP="docker compose -f /opt/apollon/app/compose.app.yml"
$APP stop server
$APP run --rm --no-deps -T --entrypoint node server --input-type=module -e '
  import { recordErasure } from "./dist/src/services/erasureJournal.js"
  await recordErasure(process.env.ERASURE_JOURNAL_PATH, process.argv[1])
' "$ID" || exit 1

# Delete the entire family (HEAD + meta + versions + bodies).
redis-cli --scan --pattern "diagram:{$ID}*" | xargs -r redis-cli DEL
```

Verify that the entire family is absent before restarting the app. The
owner-authorized `DELETE /api/diagrams/:id` records and deletes the diagram in
the same order.
