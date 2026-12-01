---
id: backups
title: Database backups
description: Daily verified backups of the Apollon Valkey database, the contract for the off-host copy, and how to restore.
---

# Database backups

The `db-backup` service in [`docker/compose.db.yml`](../docker/compose.db.yml)
writes one verified snapshot of the Valkey database per day to a directory on
the VM. Staging and production run the same file. **These are on-host backups
only:** an off-host copy is the TUM admins' part and is not set up yet; the
contract for it is below.

| What              | Value                                                                                                                                                               |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Directory on host | `/srv/backups/apollon` (`APOLLON_DB_BACKUP_DIR`)                                                                                                                    |
| Schedule          | once per UTC day, first run at or after 02:00 UTC (`APOLLON_DB_BACKUP_HOUR_UTC`); at start-up as well when there is no backup yet or none for today after that hour |
| Retention         | backups older than 14 days are deleted after each successful backup (`APOLLON_DB_BACKUP_RETENTION_DAYS`)                                                            |
| Image             | the database's own `valkey/valkey-bundle` image, pinned by digest                                                                                                   |

Overrides go into `/opt/apollon/db/.env`. Everything else is in the compose
file, so a redeploy of the database (`deploy-db`) also updates the backup
service. Adding or changing `db-backup` does not restart the database.

The approach follows Valkey's
[persistence guidance](https://valkey.io/topics/persistence/): RDB snapshots
are the unit of backup. The guidance also asks for a daily copy off the
machine, checked after transfer and watched by an independent alert; that is
the off-host contract below, which still has to be set up.

## What a backup run does

1. **Snapshot.** `valkey-cli --rdb` asks the database for a replication
   snapshot: a point-in-time RDB file that is either complete or the command
   fails. The backup container never mounts the database volume.
2. **Verify.** `valkey-check-rdb` must accept the file, and the file must load
   into a private Valkey (unix socket, no network, all bundled modules) with
   every key accounted for (loaded plus already expired equals the key count
   in the file). A backup is only kept if Valkey can actually restore it.
3. **Shrink guard.** If the new snapshot has less than half the keys the
   previous backup still has alive today, the run fails. Diagrams that expire
   together (a course cohort reaching its 120-day TTL) do not trip it, because
   expired keys are not counted. After a deliberate mass deletion, run once
   with `BACKUP_ALLOW_SHRINK=1` (below).
4. **Publish atomically and sealed.** The file and its checksum are written
   under hidden `.partial` names, made read-only, and renamed into place: first
   `apollon-db-<UTC timestamp>.rdb.sha256`, then
   `apollon-db-<UTC timestamp>.rdb`.
5. **Delete old backups**, only after a successful run: every backup whose
   timestamp is more than `APOLLON_DB_BACKUP_RETENTION_DAYS` days old, never
   the newest one.
6. **Record** the result in `status.json` and as a JSON log line
   (`backup.completed` / `backup.failed`).

A failed run is retried every 30 minutes. Runs are serialized with a lock: a
manual run that meets a running one exits with `backup.skipped` and leaves the
status alone.

**When backups fail, nothing is deleted.** The last good backup and all older
ones stay until a backup succeeds again, so during an outage of the backup
backups can be older than the retention period. The container is `unhealthy`
and `status.json` says `failed` for as long as that lasts; fixing the cause
(see the runbook) resumes normal retention with the next successful run.

## Rollout

The TUM privacy statement (served by the webapp) describes these backups; the
backups themselves start with the database deploy. So that the public text
never describes backups that do not run yet, on each environment:

1. Deploy the database first (`deploy-db` on, `deploy-app` off). This starts
   `db-backup`; the database container is not restarted.
2. Verify the first backup: `db-backup` is `(healthy)`, `status.json` says
   `ok`, and `sha256sum -c` passes for the newest file (see Operating it).
3. Only then deploy the app release that contains the privacy text.

Changing `APOLLON_DB_BACKUP_RETENTION_DAYS` changes what the privacy statement
and the DSMS record say: update them first. Before the admins start the
off-host copy, both must name its location and retention.

## Contract for the off-host copy (TUM admins)

- Copy `/srv/backups/apollon/apollon-db-*.rdb` and the matching `*.rdb.sha256`
  once per day **after 03:00 UTC**. Ignore dotfiles (`.lock`, `.*.partial`).
- A file that exists under its final name is complete and never changes.
  Names sort chronologically.
- Verify before or after copying: `cd /srv/backups/apollon && sha256sum -c
apollon-db-<timestamp>.rdb.sha256`.
- `status.json` holds the last run:
  `{"status":"ok","time":…,"file":…,"keys":…,"bytes":…,"sha256":…}` or
  `{"status":"failed","time":…,"error":…}`. Alert when `status` is not `ok` or
  when the newest `.rdb` is older than 26 hours.
- The directory is `root`-only (`0700`); published files are read-only
  (`0400`) and never rewritten.
- Diagram content is personal data in the GDPR sense: keep the off-host copies
  encrypted, in the EU, and delete them after the retention agreed with the
  data-protection officer. The privacy statement must name that retention
  before the off-host copy goes live.
- A backup restores with nothing but the file, its `.sha256` and the pinned
  image (see below). Restoring needs the `json` module, so use the
  `valkey/valkey-bundle` image from `docker/compose.db.yml`, not plain Valkey.

## Operating it

All commands run on the VM in `/opt/apollon/db`.

```bash
docker compose -f compose.db.yml ps db-backup         # health: (healthy) / (unhealthy)
docker compose -f compose.db.yml logs --tail 20 db-backup
sudo cat /srv/backups/apollon/status.json
sudo ls -l /srv/backups/apollon

# Back up now (for example before a risky change):
docker compose -f compose.db.yml exec db-backup sh /tmp/apollon-backup run

# Accept a deliberate mass deletion once:
docker compose -f compose.db.yml exec -e BACKUP_ALLOW_SHRINK=1 db-backup sh /tmp/apollon-backup run
```

If the host directory is created by hand, it must be owned by `root`: the
backup container runs without capabilities and cannot write to a directory
owned by another user.

## Erasures since the backup

A backup still contains diagrams that were erased after it was made: deleted in
the app, or erased on request. A restore must not bring them back. Both
restore commands therefore refuse to run without the list of diagram ids
erased since the backup's time (`--erased-ids -`, one id per line on stdin,
empty input when there were none). The full restore erases the listed diagrams
again inside its private server, before anything is written to the volume;
the single-diagram restore refuses a listed id. Their output contains counts
(`erasedListed`, `reErased`), never ids.

**Stop the app server before building the list, and keep it stopped until the
restore has finished; do not handle erasure requests in that interval either.**
Otherwise a diagram deleted after the list was built is missing from it and
comes back. This applies to both restore paths. The stopped server's log stays
readable.

Build the list from the two existing sources, for the time from the backup's
timestamp (in its name, `apollon-db-<UTC timestamp>.rdb`) until now:

```bash
BACKUP_TIME='2026-01-31T02:00:05Z'   # the chosen backup's timestamp
ERASED=$(sudo mktemp)                # root-only, delete it afterwards
APP="docker compose -f /opt/apollon/app/compose.app.yml"
$APP stop server                     # no more deletions until the restore is done

# 1. Deletions in the app: the server logs each one as "diagram.deleted".
#    The log must reach back to BACKUP_TIME: its first line must be older.
$APP logs --no-log-prefix --no-color server | head -n 1 | grep -o '"time":"[^"]*"'
$APP logs --no-log-prefix --no-color --since "$BACKUP_TIME" server \
  | grep '"event":"diagram.deleted"' \
  | sed -E 's/.*"diagramId":"([A-Za-z0-9_-]+)".*/\1/' | sudo tee "$ERASED" >/dev/null

# 2. Erasure requests answered since BACKUP_TIME (privacy contact, runbook
#    "Clearing all version data"): append their ids, one per line.
sudo sh -c "cat >> '$ERASED'"        # paste the ids, then Ctrl-D
```

**If either source is incomplete, do not restore and do not reopen the
service.** That is the case when the server log does not reach back to the
backup's time (it is lost when the server container is recreated, for example
by an app deploy) or when it is unclear which erasure requests were answered.
Decide with the service owner first.

Every restore is to be recorded (date, backup file, reason, `reErased`, who;
no diagram ids). Where that record is kept has not been decided yet; until it
is, a restore needs the service owner's go-ahead.

## Restore one diagram

Use this when a single diagram was lost or damaged. It copies that diagram's
keys (HEAD, metadata, version index and version bodies) from a backup into the
running database and leaves everything else alone. It refuses a diagram on the
erased list (above), one that is not in the backup, and one that still has keys
in the database: to replace a damaged diagram, delete it first (runbook,
"Clearing all version data").

```bash
# The app server was stopped before the list was built (above).
cd /opt/apollon/db
sudo cat "$ERASED" | docker compose -f compose.db.yml exec -T db-backup \
  sh /tmp/apollon-backup restore-diagram apollon-db-<timestamp>.rdb '<diagram id>' --erased-ids -
sudo rm -f "$ERASED"
$APP start server
```

It runs in the `db-backup` container, loads the backup into a private server
there and copies the keys with `MIGRATE … COPY`, which keeps each key's
remaining TTL. Connected editors pick up the restored state on reload.

## Restore the whole database

Use this when the database volume is lost or corrupt. Everything written after
the backup's timestamp is lost. **The database must be stopped and its
container removed for the whole procedure.**

`db-restore` only ever writes into an **empty** volume. It refuses, without
touching anything, when the volume holds any file (a running, loading or busy
Valkey always does), and when the database address resolves and anything
answers there, or does not answer in time. The procedure therefore keeps a copy of the current volume
and removes it first; Docker itself refuses to remove a volume that any
container still uses.

```bash
cd /opt/apollon/db
P=$(basename "$PWD")                   # Compose project name, "db" on the VMs
VOL="${P}_valkeydata"                  # check with: docker volume ls
IMAGE=$(docker compose -f compose.db.yml config --images | grep valkey-bundle | head -1)
TS=$(date -u +%Y%m%dT%H%M%SZ)

# The app server was stopped before the erased list was built
# ("Erasures since the backup") and stays stopped until the end.
docker compose -f compose.db.yml exec db-backup sh /tmp/apollon-backup run || true   # last snapshot, if possible
docker compose -f compose.db.yml stop db db-backup
docker compose -f compose.db.yml rm -f db db-backup

# Keep the current data for rollback.
docker volume create "${VOL}_pre_restore_$TS"
docker run --rm -v "$VOL":/from:ro -v "${VOL}_pre_restore_$TS":/to --entrypoint sh "$IMAGE" -c 'cp -a /from/. /to/'
docker volume rm "$VOL"                # fails while any container still uses it: stop there

sudo ls /srv/backups/apollon           # pick a backup
sudo cat "$ERASED" | docker compose -f compose.db.yml --profile restore run --rm -T \
  db-restore apollon-db-<timestamp>.rdb --erased-ids -   # the list from "Erasures since the backup"
sudo rm -f "$ERASED"
docker compose -f compose.db.yml up -d
docker compose -f /opt/apollon/app/compose.app.yml start server
```

`db-restore` checks the `.sha256` and reads the erased list (it refuses
without one), then erases the listed diagrams in its private server and follows Valkey's procedure for turning
RDB data into AOF persistence: it loads the backup with AOF off, runs
`CONFIG SET appendonly yes` on that private server and waits for the rewrite
(`aof_enabled:1`, no rewrite in progress or scheduled,
`aof_last_bgrewrite_status:ok`). It then **restarts it with the db service's
persistence flags** (`--appendonly yes --appendfsync everysec`) and checks
that every key whose TTL has not run out is there (judged by each key's
absolute expiry time, so keys expiring during the restore are fine) and that
the function libraries match, before it reports `restore.completed`. Every
Valkey command fails on an error reply. If any step fails it reports
`restore.failed`, exits non-zero and empties the volume again, so a
half-restored volume is never left behind; do not start the database then.

Then check:

```bash
docker compose -f compose.db.yml exec db valkey-cli DBSIZE      # the backup's "keys"
docker compose -f compose.db.yml exec db valkey-cli INFO persistence | grep aof_enabled   # 1
curl -fsS https://<host>/health/ready
```

and open a diagram with saved versions in the app. Once that is confirmed,
remove the rollback copy: `docker volume rm "${VOL}_pre_restore_$TS"`.

**Rollback** (the restore failed or restored the wrong state), only while the
app server has not been started on the restored data; once it has, users may
have deleted diagrams again, so restore from a backup instead (with the erased
list):

```bash
docker compose -f compose.db.yml stop db && docker compose -f compose.db.yml rm -f db
docker volume rm "$VOL"
docker compose -f compose.db.yml create db       # recreates the empty volume
docker run --rm -v "${VOL}_pre_restore_$TS":/from:ro -v "$VOL":/to --entrypoint sh "$IMAGE" -c 'cp -a /from/. /to/'
docker compose -f compose.db.yml up -d
```

> Do **not** restore by copying a backup to `/data/dump.rdb` and starting the
> database normally. With `--appendonly yes` and no AOF files, Valkey ignores
> `dump.rdb`, starts empty, and overwrites `dump.rdb` at the next save.

CI runs this procedure through Docker Compose in
[`standalone/server/src/__tests__/db-backup.int.test.ts`](../standalone/server/src/__tests__/db-backup.int.test.ts).
The steps are: back up, keep the old volume, remove it, restore, open a diagram
and its version history through the app, restart the database and open them
again. The same test checks that a restore is refused against a ready database
and against one that is still loading, without changing its files, and that a
diagram erased after the backup stays gone in a full and in a single-diagram
restore while the others come back.

## Why this design

- **Replication snapshot, not file copies.** Copying `appendonlydir/` while
  Valkey writes it is only consistent with no AOF rewrite running or starting
  during the copy; a copied `dump.rdb` may be from the last save point, hours
  old. `valkey-cli --rdb` produces one consistent file on demand.
- **Daily, deleted after 14 days.** Diagrams live 120 days after their last
  use and Apollon is a free editor without accounts; a day of lost edits is the
  accepted recovery point. Deleting by age keeps how long deleted diagrams
  survive in backups on the VM predictable; never deleting while backups fail
  keeps the last good backup.
- **One file, deployed by the existing workflow.** The deploy workflow copies
  only the compose file to the VM, so the script is part of it, in the
  `APOLLON_BACKUP_SCRIPT` environment variable of `db-backup` and
  `db-restore`. Compose recreates a container when its environment changes, so
  a script change reaches the VM with the next `deploy-db`; the database
  container is not touched. No host cron, systemd unit or extra image to
  maintain.
