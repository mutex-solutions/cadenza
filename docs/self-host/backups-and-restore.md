---
title: Backups and restore
description: Back up a Cadenza server while it runs, keep the file storage in step, and test a restore without touching production.
---

Keep a copy of your server that you have actually restored once.

**For:** anyone running a Cadenza server.

## Why

The backup command copies the whole database while the server keeps serving. Files kept in S3 aren't in that backup and are deleted when content is purged, so the bucket needs its own versioned copy. A backup you have never restored doesn't count yet.

## What a backup holds

- **The whole database**, captured at a single moment. In trial mode (no S3), it also includes the files on disk, and the backup fails rather than leave out a file the database names. It comes as one `.tar.gz` with a `manifest.json` that records the version, the engine, the schema and a SHA-256 for every entry.
- **Secrets.** The database holds password and key hashes, the link-signing secret and the Web Push keys. Store backups as privately as the server itself, and encrypt them when they leave the machine.
- **Not your S3 files.** Back the bucket up with versioning or dated copies. `rclone sync` is not enough: it copies deletions too. Deleted artifacts are purged after 7 days, archived ones after their owner's 30 or 90 days, and a file is deleted once no account holds it. Keep bucket versions at least as long as your database backups.

## Steps

1. Take a backup while the server runs:

   ```sh
   cadenza-server backup /backups/cadenza-2026-12-15.tar.gz
   ```

   With Docker, run the same image with the same volume and settings:

   ```sh
   docker run --rm --env-file /etc/cadenza/env -v cadenza:/data -v /backups:/backups \
     ghcr.io/mutex-solutions/cadenza backup /backups/cadenza-2026-12-15.tar.gz
   ```

2. Run it nightly from cron or a systemd timer, with the date in the name: the command refuses to overwrite a file that exists.

   ```sh
   cadenza-server backup "/backups/cadenza-$(date +%F).tar.gz"
   ```

   Have the timer tell you when it fails: a non-zero exit, through systemd's `OnFailure=` or cron's mail. A failed backup leaves no file, so a missing night is the other sign. Keep a few weeks and copy the archives off the machine.

3. Keep your `CADENZA_*` settings, compose file and proxy configuration with the backups, without the secrets.

## Restore

Stop the server first: restore refuses to run while a server is using the database.

```sh
cadenza-server restore /backups/cadenza-2026-12-15.tar.gz
```

Before writing anything, restore checks every entry against the manifest and each file against its SHA-256 name, and makes sure there is enough room. Then it migrates the schema to the running release. It restores only into the engine the backup came from.

It refuses a database that already holds data. `--force` replaces it and keeps the old one aside until the next forced restore: SQLite as `cadenza.db.before-restore`, and Postgres in the schema `cadenza_before_restore`. Files are merged, never replaced.

For S3, restore the bucket version that matches the backup's time.

## Test a restore

Restore into a scratch place now and then. The scratch server must not reach anything real.

- **Start from a clean environment** with `env -i`. `CADENZA_DATA_DIR` doesn't override a `CADENZA_DATABASE` or `CADENZA_S3_*` value already set in your shell.
- **Use fresh targets only:** a new folder, or a new, empty Postgres database and a scratch bucket. Never the production bucket: a running server sweeps and deletes files.
- **Send nothing out:** leave SMTP unset, set `CADENZA_PUSH_RELAY=off` and block outbound network, so the server can't contact share hosts.

```sh
SCRATCH=$(mktemp -d)
chmod 700 "$SCRATCH"
env -i PATH="$PATH" HOME="$HOME" CADENZA_DATA_DIR="$SCRATCH" \
  CADENZA_DATABASE="sqlite:$SCRATCH/cadenza.db" CADENZA_PUSH_RELAY=off \
  cadenza-server restore /backups/cadenza-2026-12-15.tar.gz
env -i PATH="$PATH" HOME="$HOME" CADENZA_DATA_DIR="$SCRATCH" \
  CADENZA_DATABASE="sqlite:$SCRATCH/cadenza.db" CADENZA_PUSH_RELAY=off \
  CADENZA_ADDR=127.0.0.1:18080 CADENZA_PUBLIC_URL=http://127.0.0.1:18080 \
  cadenza-server
```

## Check it worked

Open `http://127.0.0.1:18080` and check that a few restored artifacts' **attachments actually open**: download a file and view an image. A library that only lists artifacts doesn't prove the files came back. Then delete the scratch folder, database and bucket, because they contain secrets.

## Next

- [Upgrading](upgrading.md)
- [Server commands](../reference/server-commands.md)
- [Capacity and limits](capacity-and-limits.md)
