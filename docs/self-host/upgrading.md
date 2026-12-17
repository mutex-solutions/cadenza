---
title: Upgrading
description: Upgrade a Cadenza server safely, one server per database, with a backup to roll back to, including the move from v0.1.
---

Move your server to a new release without losing data or leaving two servers on one database.

**For:** anyone running a Cadenza server.

## Why

The new release migrates the database when it starts, and not every migration can be undone. Only one server may use a database at a time, so the old server stops before the new one starts. The backup you take first is your way back.

## Before you start

- Read the release notes for the version you are moving to.
- Know where your backups go. See [Backups and restore](backups-and-restore.md).

## Steps

1. Take a backup and note which bucket version matches it:

   ```sh
   cadenza-server backup /backups/cadenza-before-v0.2.5.tar.gz
   ```

2. **Stop the old server.** It finishes open requests and closes live streams within 10 seconds.

   ```sh
   docker stop cadenza && docker rm cadenza
   ```

3. Start the new release on the same volume and settings:

   ```sh
   docker run -d --name cadenza --restart unless-stopped -p 8080:8080 -v cadenza:/data \
     --env-file /etc/cadenza/env ghcr.io/mutex-solutions/cadenza:v0.2.5
   ```

   For the binary, replace the file and start it. With Compose, set the image tag and run `docker compose up -d`.

4. On each machine, update the CLI and refresh what your agents know:

   ```sh
   cadenza upgrade
   cadenza setup
   ```

## Check it worked

```sh
curl -fsS https://cadenza.example.com/healthz
```

```json
{"database":"ok","status":"ok","storage":"ok"}
```

The log line `cadenza server listening` shows the mode you expect. Apps reconnect and catch up by themselves.

## One server per database

A server holds a lock on its database for as long as it runs. On Postgres that is an advisory lock; on SQLite it is the file `cadenza.db.lock` next to the database. A second server stops with "another Cadenza server is using this database; only one may run at a time". It takes the lock before it migrates anything, so it can't change the schema under a running server. Blue-green, canary and overlapping rolling deploys therefore don't work: expect a few seconds of downtime.

If a running server loses its lock, it stops serving at once and exits rather than write next to another server.

## What migrates

The database schema migrates when the server starts, and stored files stay as they are. Phones and the CLI keep working across one release. A CLI that is too old for the server prints the command that updates it. See [`CADENZA_MIN_CLI_VERSION`](../reference/configuration.md).

## Roll back

Don't assume that an older release can run on a migrated database. Migration 0020, for example, moves account email addresses into a new column, so older releases can't find them. To go back:

1. Stop the new server.
2. Restore the backup from step 1 with the **previous release**. Restore migrates the database to the release that runs it, so restoring with the new one would migrate it forward again:

   ```sh
   docker run --rm --env-file /etc/cadenza/env -v cadenza:/data -v /backups:/backups \
     ghcr.io/mutex-solutions/cadenza:v0.2.4 restore /backups/cadenza-before-v0.2.5.tar.gz --force
   ```

   With the binary, run the previous release's `cadenza-server restore /backups/cadenza-before-v0.2.5.tar.gz --force`.
3. Put the files back as they were at the backup: files on disk come back with the archive; with S3, restore the bucket version you noted in step 1.
4. Start the previous release.

## From v0.1

v0.1.7 has no backup command, and its SQLite database is in WAL mode. A copy taken while it runs can lose writes. So:

1. Stop v0.1.7. Then copy the whole data folder, which holds `cadenza.db`, any `cadenza.db-wal` and `cadenza.db-shm` files, and `blobs/`. On Postgres, take a `pg_dump` and a bucket snapshot instead. Keep this copy untouched: it is your only way back.
2. Start v0.2.4. It migrates on start. Never run v0.1.7 on the migrated database again.
3. Take a fresh `cadenza-server backup` straight away.
4. A server with an owner comes back in Public mode. On a private address you can switch it to Local mode under **Settings → Server mode**. In Local mode, the password works only on the server's own computer. Every other browser and phone is approved once (see [Connect your phone](../devices/connect-your-phone.md)). If you've forgotten the password, stop the server and run `cadenza-server owner reset-password`.
5. Agent commands were renamed. The v0.1.7 CLI has no `cadenza upgrade`, so reinstall it on every machine, then teach the agents again:

   ```sh
   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | CADENZA_VERSION=v0.2.4 sh
   cadenza setup
   ```

   See the [CLI reference](../reference/cli.md).

## Next

- [Backups and restore](backups-and-restore.md)
- [Monitoring](monitoring.md)
- [Server commands](../reference/server-commands.md)
