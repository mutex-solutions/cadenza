# Backups

The full reference (what a backup holds, how restore checks it, `--force`) is
[self-hosting.md → Backups](self-hosting.md#backups). This page is the short checklist.

## What to back up

| Part | How |
|---|---|
| The database (SQLite or Postgres), and files on local disk in trial mode | `cadenza-server backup <file>`, safe while the server runs |
| Files in S3 | Your store's versioning, replication, or dated copies (`rclone copy`, `aws s3 cp --recursive` into a new prefix per day). Files are named by their hash and never change, but they are **not immortal** — see below |
| Your environment (`CADENZA_*` settings, compose file, reverse proxy config) | Keep it in version control or with the backups. Leave secrets out of version control |

**Stored files are purged when content is deleted.** Deleting an artifact hides it at once and the hourly sweep
purges its rows 7 days later; archived artifacts are deleted after the owner's chosen 30 or 90 days. When no
account still holds a file, the sweep deletes its bytes from disk or S3. A file another account also holds stays.
Copies on share hosts are independent and are not touched.

So a plain `rclone sync` is **not** enough: it mirrors deletions. Back the bucket up with versions (S3 versioning
or dated folders) and keep those versions **at least as long as your database backups**. To restore a database
backup taken at time T, restore bucket files to the state they were in at T (files added after T are harmless; files
deleted after T must come from the version history). Restoring only the current bucket can lose attachments whose
files were purged after the backup was taken.

## A nightly backup

With Docker, run the command in the server's image with the same volume and environment:

```sh
docker run --rm --env-file /etc/cadenza/env -v cadenza:/data -v /backups:/backups \
  ghcr.io/mutex-solutions/cadenza backup "/backups/cadenza-$(date +%F).tar.gz"
```

Run it from cron or a systemd timer, keep a few weeks, and copy the files off the machine. Keep the matching S3
bucket versions for at least the same period.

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

To restore a sandbox copy without touching production, point it at an **isolated, empty database** — a new SQLite
file in a new data folder, or a new Postgres database on its own (never production or a second schema in it) — and
start a separate server on another port against it. Restore is refused when a server or existing data is on the
target; don't work around that by pointing a scratch server at the live database. Keep the environment consistent:
in S3 mode the scratch server sees the live bucket, so restore the bucket version that matches the backup when
testing old backups.

## Test it

Restore into a scratch place now and then, and **verify a restored attachment actually opens** (download a file,
open an image) — not just that the library lists artifacts. For SQLite:

```sh
CADENZA_DATA_DIR=/tmp/cadenza-check cadenza-server restore /backups/cadenza-2026-12-15.tar.gz
# start a server on :18080 against that data, then open artifacts and files
CADENZA_ADDR=127.0.0.1:18080 CADENZA_PUBLIC_URL=http://127.0.0.1:18080 \
  CADENZA_DATA_DIR=/tmp/cadenza-check cadenza-server
```

For Postgres, create a new empty database for the drill, restore the backup file into it with the same image or
binary and the scratch `CADENZA_DATABASE`, start a server on a different port, and check a few attachments. Delete
the scratch database and folder afterwards (they contain secrets). CI runs the restore drill on SQLite and Postgres
for every change.

## Before upgrading

Back up before every upgrade. The server migrates the database when a new version starts, and an older version is
not made to run on a database a newer one migrated: to go back, restore the backup.

## Moving between servers or modes

Use **Settings → Data → Export everything** (or `GET /v1/account/export`) to download one account as a `.zip`:
artifacts, files, versions, drafts, permissions, contacts, blocks, copy references and settings. **Import an
export** on another Cadenza server adds it to the signed-in account there; it works across SQLite and Postgres.
Machines and devices are not exported: pair machines and sign in on devices again after moving. Export/import
also needs the server to have access to stored blobs so it can include the files.

To move a whole server on the same database engine, stop it and move or restore a whole-server backup instead.
To hand over one artifact as a file, see
[`cadenza-server export` / `open`](self-hosting.md#sending-one-artifact-as-a-file).
