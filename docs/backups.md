# Backups

The full reference (what a backup holds, how restore checks it, `--force`) is
[self-hosting.md → Backups](self-hosting.md#backups). This page is the short checklist.

## What to back up

| Part | How |
|---|---|
| The database (SQLite or Postgres), and files on local disk in trial mode | `cadenza-server backup <file>`, safe while the server runs; it fails rather than omit a file the database snapshot references if that file went missing or corrupt during the backup |
| Files in S3 | Your store's versioning, replication, or dated copies (`rclone copy`, `aws s3 cp --recursive` into a new prefix per day). Files are named by their hash and never change, but they are **not immortal** — see below |
| Your environment (`CADENZA_*` settings, compose file, reverse proxy config) | Keep it in version control or with the backups. Leave secrets out of version control |

**Stored files are purged when content is deleted.** Deleting an artifact hides it at once and the hourly sweep
purges its rows 7 days later; archived artifacts are deleted after the owner's chosen 30 or 90 days. When no
account still holds a file, the sweep deletes its bytes from disk or S3. A file another account also holds stays.
Copies on share hosts are independent and are not touched.

A disk backup checks that every file its database snapshot references is included and that each stored file still
matches its SHA-256 name. If one is missing (for example deleted while the backup ran) or corrupt, the backup fails
loudly and names the missing hashes instead of leaving an incomplete backup behind.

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
open an image) — not just that the library lists artifacts. The scratch processes must not inherit your production
configuration:

- **Clear the whole environment.** `CADENZA_DATA_DIR` does not override an explicit `CADENZA_DATABASE`,
  `CADENZA_S3_*` or SMTP setting already in your shell; a scratch process could otherwise connect to production
  storage. Start both the restore and the scratch server with `env -i` (or unset every `CADENZA_*` variable), and
  pass only scratch values explicitly.
- **Use fresh scratch targets.** Create a new temp dir with `mktemp -d` (mode 700) and use an explicit scratch
  SQLite path, or for a Postgres/S3 backup create a **new empty Postgres database** and a separate scratch bucket
  restored from the matching snapshot. Never production.
- **Isolate outbound integrations.** Leave `CADENZA_SMTP_URL` and `CADENZA_SMTP_FROM` unset, set
  `CADENZA_PUSH_RELAY=off`, pass no Expo/FCM credentials and block outbound network (separate network namespace or
  firewall with no route to the internet or production storage) so the restored database's share hosts cannot be
  contacted and nothing can email or push.

For a SQLite trial-mode backup:

```sh
SCRATCH=$(mktemp -d "${TMPDIR:-/tmp}/cadenza-check.XXXXXX")
chmod 700 "$SCRATCH"
env -i PATH="$PATH" HOME="$HOME" \
  CADENZA_DATA_DIR="$SCRATCH" \
  CADENZA_DATABASE="sqlite:$SCRATCH/cadenza.db" \
  CADENZA_PUSH_RELAY=off \
  cadenza-server restore /backups/cadenza-2026-12-15.tar.gz
env -i PATH="$PATH" HOME="$HOME" \
  CADENZA_DATA_DIR="$SCRATCH" \
  CADENZA_DATABASE="sqlite:$SCRATCH/cadenza.db" \
  CADENZA_ADDR=127.0.0.1:18080 \
  CADENZA_PUBLIC_URL=http://127.0.0.1:18080 \
  CADENZA_PUSH_RELAY=off \
  cadenza-server
# open a few artifacts and files at http://127.0.0.1:18080; check an attachment opens, then:
rm -rf "$SCRATCH"
```

A disk backup contains every file the database snapshot references and checks each stored file against its
SHA-256 name; if a deletion removed one while the backup was running or the file is corrupt, the backup fails,
names the missing hashes, and leaves no backup file to restore rather than silently missing it.

For a Postgres/S3 backup, use the same clean `env -i` environment with only scratch values: the scratch Postgres
database as `CADENZA_DATABASE`, a fresh `CADENZA_DATA_DIR`, and for S3 a separate scratch bucket/endpoint and
credentials filled from the matching snapshot. Start the scratch server with those values plus
`CADENZA_ADDR=127.0.0.1:18080`, `CADENZA_PUBLIC_URL=http://127.0.0.1:18080` and `CADENZA_PUSH_RELAY=off`.
Never point it at the production bucket. Delete the scratch database, scratch bucket and folder afterwards (they
contain secrets). CI runs the restore drill on SQLite and Postgres for every change.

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

**Missing files are skipped on import.** If the source storage could not supply a file when exporting, the
export's `manifest.json` lists it under `missing_files`; import skips that file and strips its references instead of
refusing the whole export. Before retiring the source server, open `manifest.json` from the export `.zip` and check
`missing_files`; if it is non-empty, recover the files from source storage (or its versions) and export again. After
importing, open migrated attachments to confirm they arrived before shutting the source down.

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
