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
target; don't work around that by pointing a scratch server at the live database.

**Never let a scratch server use the live S3 bucket.** The restored database names files, and a running server runs
the hourly sweep and other jobs that write and delete objects; pointing a scratch server at production storage can
delete production files. Use a separate scratch bucket (or a separate prefix on an isolated endpoint/account with
its own credentials) filled from the bucket snapshot that matches the backup time — a copy of the versioned or
dated backup — and delete it after the drill. Treat it as disposable; a server restores and changes data in it.

**Isolate outbound connections.** The restored database can contain share hosts, push registrations, SMTP settings
and notification history. Run the scratch server with `CADENZA_SMTP_URL` and `CADENZA_SMTP_FROM` unset,
`CADENZA_PUSH_RELAY=off`, no Expo/FCM credentials, and outbound network blocked (a separate network namespace or
firewall with no route to the internet and no access to production storage), so a test restore cannot email
people, send pushes, or contact share hosts and sync to them.

## Test it

Restore into a scratch place now and then, and **verify a restored attachment actually opens** (download a file,
open an image) — not just that the library lists artifacts. For SQLite:

```sh
CADENZA_DATA_DIR=/tmp/cadenza-check cadenza-server restore /backups/cadenza-2026-12-15.tar.gz
# start a scratch server on loopback against that data, with outbound integrations off
CADENZA_ADDR=127.0.0.1:18080 CADENZA_PUBLIC_URL=http://127.0.0.1:18080 \
  CADENZA_DATA_DIR=/tmp/cadenza-check CADENZA_PUSH_RELAY=off \
  cadenza-server
# open a few artifacts and files at http://127.0.0.1:18080, then delete /tmp/cadenza-check
```

For Postgres, create a new empty database for the drill, restore the backup file into it with the same image or
binary and the scratch `CADENZA_DATABASE`, start a server on a different port, and check a few attachments. In S3
mode point the scratch server only at the **scratch bucket** restored from the matching snapshot, with the outbound
isolation above; never at the production bucket. Delete the scratch database, scratch bucket and folder afterwards
(they contain secrets). CI runs the restore drill on SQLite and Postgres for every change.

## Before upgrading

Back up before every upgrade. The server migrates the database when a new version starts, and an older version is
not made to run on a database a newer one migrated: migrations are not all additive (for example 0020 moves account
email addresses out of `email` into `pending_email`), so to go back, restore the backup.

## Moving between servers or modes

Use **Settings → Data → Export everything** (or `GET /v1/account/export`) to download one account as a `.zip`, and
**Import an export** on another Cadenza server to add it to the signed-in account there. It works across SQLite
and Postgres. Export/import needs the server to read stored blobs so it can include the files.

**Import into an empty destination account.** The import **replaces** the destination account's access-level and
retention settings with the export's values (and replaces rows in other replace-on-import tables); it does not
merge them. Importing into an account that is already in use therefore loses that account's current access level
and retention choice. Register the new account and import before using it. Rows whose ids already exist on the
server (for example the same export imported twice, or imported back into its source) refuse the whole import;
nothing is partially written.

**What the export carries:** artifacts, posts and versions, questions and replies, files, artifacts' file links,
templates, the access level and retention settings, per-artifact "Who can read this" rules, grants and reply
grants, stars and drafts. Machines and agent sessions are included only as names for history, marked removed or
revoked with no working key.

**What it does not carry (known limit, issue #81):** contacts (always-accept list), blocks, people profile/handle,
share hosts, host keys, sent or held copies and copy references/recipients, share invites, notification settings,
mutes, the security log and sign-in credentials. Copies sent to people or hosts stay where they went. After
importing, recreate what you need on the new server:

- people: handle, who can send to you, always-accept contacts and blocks under **Settings → People**;
- share hosts: add each host again with a host key made on the host (**Settings → Sources**); copies already on
  hosts are not listed in the new account;
- machines: pair them again with `cadenza login`; devices: sign in again; passkeys, recovery codes and company SSO
  links are set up again on the new server's domain; invites are sent again.

To move a whole server on the same database engine, stop it and move or restore a whole-server backup instead.
To hand over one artifact as a file, see
[`cadenza-server export` / `open`](self-hosting.md#sending-one-artifact-as-a-file).
