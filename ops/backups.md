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

The database deployment's `APOLLON_DB_BACKUP_RETENTION_DAYS` setting and its
Compose default are the source of the effective backup retention. The
`backup.scheduler.started` event reports the applied value. The proposed TUM
privacy notice and DSMS record describe the 14-day default. Record approval and
align both documents before applying a different value. Put deployment
overrides in `/opt/apollon/db/.env`. A database deployment (`deploy-db`) also
updates the backup service. Adding or changing `db-backup` does not restart the
database.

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
backups themselves start with the database deploy. Before enabling this on
any environment with user data, the service owner records who can authorize
and run restores. The service owner and privacy contact approve journal access,
the journal review and removal procedure, the restore record location and retention,
and the matching privacy statement and DSMS entries. Obtain this approval
before merging a change that can put the public text live through an automatic
app deployment.

1. Stop the app server and pause operator erasures. Prepare the host journal
   and set its coverage start during this pause. Keep the pause in place
   until the app that writes the journal is running.
2. Deploy the database services first (`deploy-db` on, `deploy-app` off). This starts
   `db-backup`; the database container is not restarted.
3. Verify that `db-backup` is `(healthy)`, `status.json` says `ok`, and
   `sha256sum -c` passes for the newest file (see Operating it). If this copy
   predates journal coverage, wait for or take a verified snapshot strictly
   after coverage starts before making a copy eligible for recovery.
4. Set `ERASURE_JOURNAL_PATH=/erasures/journal` as a variable in the deployment's
   GitHub Environment. The shared deploy workflow regenerates the app's `.env`
   from its variables and secrets on each deployment. Deploy the app with the
   matching privacy text. The app refuses to start if a configured journal
   is missing, unwritable, unmarked or incomplete. Verify that app and database
   compose deployments resolve `APOLLON_ERASURE_DIR` to the same host directory
   and that restore services mount it read-only before resuming erasures.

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
- A restore requires the file, its `.sha256`, the pinned image and continuous
  erasure evidence from the snapshot through the restore. Restoring needs the `json` module, so use the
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

An earlier backup can contain data erased since it was made. Before deleting
a diagram or saved version, or replacing or clearing a version note, the app
syncs an entry to the host journal. It records the time and diagram ID, with a
version ID or opaque note revision where applicable. Journal entries carry no
diagram or note content. Recovery mounts the journal read-only and refuses
missing, incomplete, malformed or insufficient coverage. Full restore and
rollback remove journaled diagrams. Single-diagram restore refuses those
diagrams. All three remove erased versions and scrub only the recorded note
revisions before the app reopens. Recovery logs report counts.

Restore and rollback require an application image that enforces per-diagram
write generations. Recovery assigns fresh generations to the affected
diagrams before reopening. Existing owners can obtain new write links and
public read links continue working.

The service owner must establish coverage before using either restore command.
The host directory is `APOLLON_ERASURE_DIR` (default
`/opt/apollon/erasures`). Keep it separate from the database volume and backups.
Use the stable default on the TUM deployment. If a standalone deployment uses
a custom directory, confirm both services still mount it before each app
replacement or environment change. The startup guard can only see the
directory mounted in the container.
The directory stays under root control. The journal must be readable by the
restore container and writable by the app's `node` user (GID 1000). Use a
root-owned directory and journal, group 1000, with directory mode 0750 and
journal mode 0660. Create an empty, root-owned `.enabled` marker beside the
journal when provisioning it and keep the marker even if the journal needs
repair. If the deployment drops the path variable while that mount contains
the marker or the journal, startup fails instead of serving erasures. Initialize
the journal's first line to
`covered-since-v2 <UTC Unix seconds>` when continuous recording for diagrams,
saved versions and version notes begins. The earlier `covered-since` marker
only covered diagrams. If upgrading a provisioned journal, pause erasures,
preserve the existing records under the approved retention policy and set the
new marker to the actual cutover. Withdraw every snapshot or rollback copy
taken at or before that marker. Use a snapshot from strictly after the
recorded coverage start.

An application image from before journal recording, or an app started with
`ERASURE_JOURNAL_PATH` unset, cannot record erasures. After rollout, keep the
API, relay and operator erasures stopped throughout any period with such an image. If service
ran without recording or you cannot verify complete coverage, stop erasures,
record the gap with the service owner, and withdraw every recovery copy taken
at or before the gap ended, including rollback copies. Preserve the journal and
advance its coverage start to the resumption of verified recording while the
app and operator erasures are paused. A fresh verified snapshot taken strictly
after that time is required before restoration can resume. Never backdate the
start marker or substitute an unverified journal.

If only the final record was torn, keep the app and operator erasures paused.
The service owner may authorize replacing the file with a copy of the complete
records after confirming the torn append did not lead to deletion. The API
only deletes after a successful complete write and sync. Preserve the original
in restricted storage under the approved retention policy and replace the
journal atomically with its owner and mode preserved. If the journal is lost
or the gap cannot be established, withdraw all earlier recovery copies and
start a new journal at the resumption of verified recording as above.

**Stop the app server before restoring, and keep erasure requests paused until
the restore finishes.** An operator erasure must be recorded before deleting
any keys, just as an in-app erasure is. Keep one journal writer per host mount.
The app serializes its appends. For an operator erasure, stop the app and run
one operator append at a time as described in the [runbook](runbook.md).
Verified additional IDs can be provided with `--erased-ids -`, one per line.
Use `/dev/null` when there are none. Run recovery from an authorized shell
that can read the restricted file. Redirect it into the command so an
unreadable file prevents recovery from starting.

```bash
APP="docker compose -f /opt/apollon/app/compose.app.yml"
$APP stop server
ERASED=/dev/null                     # or a root-only file of extra verified IDs
```

Keep an erasure record until all eligible recovery copies that could contain
the erased data have been retired, including older copies kept after failed
backups and temporary rollback volumes. The authorized operator removes the
record at the next approved retention review after verifying that condition.
Before rollout, document the review interval and a removal procedure that
preserves continuous coverage for every eligible copy. Backup file age alone
cannot prove that a copy lacks erased data. Keep the journal under
restricted access and outside routine operational logs.
If coverage or the operator records cannot be verified, keep the service
closed and consult the service owner before restoring or reopening.

The named service owner or designated delegate authorizes each restore before
an authorized TUM operator runs it. Record the UTC time, snapshot, reason,
authorizer, operator, result and erasure counts in the approved restricted
restore record. Leave out diagram IDs and share links. The service owner or
delegate confirms coverage and the restore result before reopening the app.

## Restore one diagram

Use this when a single diagram was lost or damaged. It copies that diagram's
keys (HEAD, metadata, version index and version bodies) from a backup into the
running database and leaves everything else alone. It refuses a diagram on the
erased list (above), one that is not in the backup, and one that still has keys
in the database. Erasure is permanent. For damaged data, use the service
owner's recovery procedure before replacing existing keys.

```bash
# The app server was stopped before the list was built (above).
cd /opt/apollon/db
docker compose -f compose.db.yml exec -T db-backup \
  sh /tmp/apollon-backup restore-diagram apollon-db-<timestamp>.rdb '<diagram id>' --erased-ids - < "$ERASED"
```

Require a successful exit and the `restore-diagram.completed` event. If the
copy fails, keep the app stopped and have the authorized operator verify the
destination's diagram family with the service owner before retrying. Once the
owner verifies recovery and approves reopening, run `$APP start server`.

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
docker compose -f compose.db.yml --profile restore run --rm -T \
  db-restore apollon-db-<timestamp>.rdb --erased-ids - < "$ERASED"
docker compose -f compose.db.yml up -d --wait db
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
```

Keep the backup daemon stopped while the service owner reviews the restore.
Once the owner approves reopening, verify the app and open a diagram with
saved versions.

```bash
docker compose -f /opt/apollon/app/compose.app.yml start server
docker compose -f /opt/apollon/app/compose.app.yml exec -T server node --input-type=module -e \
  'const response = await fetch("http://127.0.0.1:8000/health/ready"); if (!response.ok || (await response.json()).status !== "ok") process.exit(1)'
```

After the app verification succeeds, remove the rollback copy and resume
scheduled backups.

```bash
docker volume rm "${VOL}_pre_restore_$TS"
docker compose -f compose.db.yml up -d db-backup
```

**Rollback** (the restore failed or restored the wrong state), only while the
app server has not been started on the restored data; once it has, users may
have deleted diagrams again, so restore from a backup instead (with the erased
list):

```bash
docker compose -f compose.db.yml stop db db-backup
docker compose -f compose.db.yml rm -f db db-backup
docker volume rm "$VOL"
docker compose -f compose.db.yml create db       # recreates the empty volume
docker run --rm -v "${VOL}_pre_restore_$TS":/from:ro -v "$VOL":/to --entrypoint sh "$IMAGE" -c 'cp -a /from/. /to/'
docker compose -f compose.db.yml up -d --wait db
docker compose -f compose.db.yml run --rm --no-deps -T \
  db-backup prepare-rollback "$TS" --erased-ids - < "$ERASED"
docker compose -f compose.db.yml restart db
docker compose -f compose.db.yml up -d --wait db
docker compose -f compose.db.yml run --rm --no-deps -T \
  db-backup prepare-rollback "$TS" --erased-ids - < "$ERASED"
```

The second `rollback.prepared` event must report zero for `reErased`,
`reErasedVersions` and `reErasedNotes`. Keep the app stopped if either
invocation fails or the second has to reapply any erasure.
The rollback step requires evidence covering the temporary volume's timestamp,
reapplies erasures and refreshes write-link generations on each successful run.
After the owner verifies the result and approves reopening, remove
`${VOL}_pre_restore_$TS`, then run
`docker compose -f compose.db.yml up -d db-backup` before reopening the app.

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
