---
id: backups
title: Database backups
description: Daily verified backups of the Apollon Valkey database, the contract for the off-host copy, and how to restore.
---

# Database backups

The `db-backup` service in [`docker/compose.db.yml`](../docker/compose.db.yml)
writes one verified snapshot of the Valkey database per day to a directory on
the VM. The TUM admins copy that directory off-host. Staging and production run
the same file.

| What              | Value                                                                                                               |
| ----------------- | ------------------------------------------------------------------------------------------------------------------- |
| Directory on host | `/srv/backups/apollon` (`APOLLON_DB_BACKUP_DIR`)                                                                    |
| Schedule          | once per UTC day, first run at or after 02:00 UTC (`APOLLON_DB_BACKUP_HOUR_UTC`); also right after the first deploy |
| Kept on the host  | newest 14 backups (`APOLLON_DB_BACKUP_KEEP`)                                                                        |
| Image             | the database's own `valkey/valkey-bundle` image, pinned by digest                                                   |

Overrides go into `/opt/apollon/db/.env`. Everything else is in the compose
file, so a redeploy of the database (`deploy-db`) also updates the backup
service. Adding or changing `db-backup` does not restart the database.

## What a backup run does

1. **Snapshot.** `valkey-cli --rdb` asks the database for a replication
   snapshot: a point-in-time RDB file that is either complete or the command
   fails. The backup container never mounts the database volume.
2. **Verify.** `valkey-check-rdb` must accept the file, and the file must load
   into a private Valkey (unix socket, no network, all bundled modules) with
   every key accounted for (loaded plus already expired equals the key count
   in the file). A backup is only kept if Valkey can actually restore it.
3. **Shrink guard.** If the new snapshot has less than half the keys the
   previous backup still has alive today, the run fails and nothing is
   rotated out. Diagrams that expire together (a course cohort reaching its
   120-day TTL) do not trip it, because expired keys are not counted. After a
   deliberate mass deletion, run once with `BACKUP_ALLOW_SHRINK=1` (below).
4. **Publish atomically.** The file and its checksum are written under hidden
   `.partial` names and renamed into place: first
   `apollon-db-<UTC timestamp>.rdb.sha256`, then
   `apollon-db-<UTC timestamp>.rdb`.
5. **Prune** to the newest `APOLLON_DB_BACKUP_KEEP` backups, only after a
   successful run.
6. **Record** the result in `status.json` and as a JSON log line
   (`backup.completed` / `backup.failed`).

A failed run is retried every 30 minutes. Runs are serialized with a lock: a
manual run that meets a running one exits with `backup.skipped` and leaves the
status alone.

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
  (`0400`) and never rewritten. Diagram content
  is personal data in the GDPR sense: keep the off-host copies encrypted, in
  the EU, and delete them after the retention agreed with the data-protection
  officer. The privacy statement must name that retention before the off-host
  copy goes live.
- A backup restores with nothing but the file and the pinned image (see
  below). Restoring needs the `json` module, so use the
  `valkey/valkey-bundle` image from `docker/compose.db.yml`, not plain Valkey.

## Operating it

All commands run on the VM in `/opt/apollon/db`.

```bash
docker compose -f compose.db.yml ps db-backup         # health: (healthy) / (unhealthy)
docker compose -f compose.db.yml logs --tail 20 db-backup
sudo cat /srv/backups/apollon/status.json
sudo ls -l /srv/backups/apollon

# Back up now (for example before a risky change):
docker compose -f compose.db.yml exec db-backup sh /usr/local/bin/apollon-backup run

# Accept a deliberate mass deletion once:
docker compose -f compose.db.yml exec -e BACKUP_ALLOW_SHRINK=1 db-backup sh /usr/local/bin/apollon-backup run
```

The container is `unhealthy` when the newest backup is older than 26 hours or
the last run failed. If the host directory is created by hand, it must be owned
by `root`: the backup container runs without capabilities and cannot write to
a directory owned by another user.

## Restore one diagram

Use this when a single diagram was deleted or damaged. It copies that
diagram's keys (HEAD, metadata, version index and version bodies) from a
backup into the running database and leaves everything else alone.

```bash
cd /opt/apollon/db
IMAGE=$(docker compose -f compose.db.yml config --images | grep valkey-bundle | head -1)
ID='<diagram id>'
FILE='apollon-db-<timestamp>.rdb'

# A throwaway server on the backup, read-only, reachable only on apollon-network.
docker run -d --name apollon-backup-peek --network apollon-network \
  -v /srv/backups/apollon:/backups:ro "$IMAGE" \
  valkey-server --dir /backups --dbfilename "$FILE" --appendonly no --save ""

docker exec apollon-backup-peek sh -c '
  keys=$(valkey-cli --scan --pattern "diagram:{'"$ID"'}*" | tr "\n" " ")
  echo "copying: $keys"
  valkey-cli MIGRATE db 6379 "" 0 5000 COPY KEYS $keys'
docker rm -f apollon-backup-peek
```

`MIGRATE … COPY` keeps each key's remaining TTL and refuses to overwrite keys
that still exist; add `REPLACE` after `COPY` to overwrite a damaged diagram.
Connected editors pick up the restored state on reload.

## Restore the whole database

Use this when the database volume is lost or corrupt. Everything written after
the backup's timestamp is lost.

```bash
cd /opt/apollon/db
sudo ls /srv/backups/apollon                       # pick a backup
docker compose -f /opt/apollon/app/compose.app.yml stop server
docker compose -f compose.db.yml exec db-backup sh /usr/local/bin/apollon-backup run || true   # last snapshot, if the database still answers
docker compose -f compose.db.yml stop db db-backup
docker compose -f compose.db.yml --profile restore run --rm db-restore apollon-db-<timestamp>.rdb
docker compose -f compose.db.yml up -d
docker compose -f /opt/apollon/app/compose.app.yml start server
```

`db-restore` checks the `.sha256`, refuses while the database answers, moves
the current contents of the volume to `/data/pre-restore-<timestamp>/` (delete
that directory once the restore is confirmed:
`docker compose -f compose.db.yml exec db rm -rf /data/pre-restore-<timestamp>`),
loads the backup with AOF off and then switches AOF on so the database writes a
fresh AOF from the restored data. Then check:

```bash
docker compose -f compose.db.yml exec db valkey-cli DBSIZE      # roughly the backup's "keys"
curl -fsS https://<host>/health/ready
```

and open a diagram with saved versions in the app.

> Do **not** restore by copying a backup to `/data/dump.rdb` and starting the
> database normally. With `--appendonly yes` and no AOF files, Valkey ignores
> `dump.rdb`, starts empty, and overwrites `dump.rdb` at the next save.

The procedure (back up, lose the volume, restore, open a diagram and its
version history through the app) runs in CI:
[`standalone/server/src/__tests__/db-backup.int.test.ts`](../standalone/server/src/__tests__/db-backup.int.test.ts).

## Why this design

- **Replication snapshot, not file copies.** Copying `appendonlydir/` while
  Valkey writes it is only consistent with no AOF rewrite running or starting
  during the copy; a copied `dump.rdb` may be from the last save point, hours
  old. `valkey-cli --rdb` produces one consistent file on demand.
- **Daily, 14 kept.** Diagrams live 120 days after their last use and Apollon
  is a free editor without accounts; a day of lost edits is the accepted
  recovery point, and two weeks bound how long deleted diagrams survive in
  backups on the VM.
- **One file, deployed by the existing workflow.** The deploy workflow copies
  only the compose file to the VM, so the script is inlined there as a Compose
  `config`; no host cron, systemd unit or extra image to maintain.
