# Backups

The full reference (what a backup holds, how restore checks it, `--force`) is
[self-hosting.md → Backups](self-hosting.md#backups). This page is the short checklist.

## What to back up

| Part | How |
|---|---|
| The database (SQLite or Postgres), and files on local disk in trial mode | `cadenza-server backup <file>`, safe while the server runs |
| Files in S3 | Your store's replication, or `rclone sync` / `aws s3 sync` of the bucket. Files are named by their hash and never change, so a plain sync is enough |
| Your environment (`CADENZA_*` settings, compose file, reverse proxy config) | Keep it in version control or with the backups. Leave secrets out of version control |

Restoring the database and the bucket from about the same time is enough: a file the database names is never
deleted from the bucket.

## A nightly backup

With Docker, run the command in the server's image with the same volume and environment:

```sh
docker run --rm --env-file /etc/cadenza/env -v cadenza:/data -v /backups:/backups \
  ghcr.io/mutex-solutions/cadenza backup "/backups/cadenza-$(date +%F).tar.gz"
```

Run it from cron or a systemd timer, keep a few weeks, and copy the files off the machine.

**A backup holds secrets** (password and key hashes, the link-signing secret, the Web Push keys, and in trial mode
your files). Keep backups as private as the server: readable only by you, and encrypted when they leave the
machine, for example `age -r <your key> cadenza.tar.gz > cadenza.tar.gz.age`.

## Restore

```sh
# stop the server first
cadenza-server restore /backups/cadenza-2026-12-15.tar.gz
```

Restore refuses a database that already holds data (use `--force` to replace it; the old one is kept aside),
refuses while a server runs on that database, checks every entry, and migrates the schema to the running release.

## Test it

Restore into a scratch folder now and then:

```sh
CADENZA_DATA_DIR=/tmp/cadenza-check cadenza-server restore /backups/cadenza-2026-12-15.tar.gz
```

CI runs the same restore drill on SQLite and Postgres for every change.

## Before upgrading

Back up before every upgrade. The server migrates the database when a new version starts, and an older version is
not made to run on a database a newer one migrated: to go back, restore the backup.

## Moving between servers or modes

> **Lands with v0.2.x** (planned for v0.2.2): `export` and `import` of one account (artifacts, files, versions,
> drafts, grants, access level, hidden flags, contacts, blocks, copy references and settings). Machines and devices
> are not exported: pair them again after moving. Until then, a whole-server backup and restore moves everything,
> on the same database engine.
