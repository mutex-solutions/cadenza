---
title: Server commands
description: Every cadenza-server command, what it does, and how to update the server.
sidebar:
  order: 2
---

The commands of the `cadenza-server` program. Except for `version`, `update-check` and `upgrade`, each one reads the same
[configuration](configuration.md) as the server, so run it with the server's environment, as the account that runs
the server. `cadenza-server <command> --help` explains each one.

| Command | What it does |
|---|---|
| `cadenza-server` or `cadenza-server serve` | Runs the server (the default). |
| `cadenza-server address [--wait N]` | Prints the running server's addresses, the setup token while it has no owner, and the QR code for your phone. |
| `cadenza-server keys rewrap FILE` | [Change the key](#keep-the-server-key) that protects stored secrets. Stop the server first. |
| `cadenza-server keys renew NAME` | Replace one server key. See `keys --help` for what ends. |
| `cadenza-server backup <file>` | Writes a backup of the database (and files on disk) and reads it back to check it; safe while the server runs. |
| `cadenza-server restore <file> [--force]` | Restores a backup into this configuration; stop the server first. With `--force` it goes over existing data, and a damaged stored file is replaced with the backup's, or moved to `blobs/damaged-before-restore` when the backup does not have it. If a restore was cut off, the server says that it is not finished and doesn't start: [run it again](#a-restore-was-cut-off). |
| `cadenza-server open-links save \| check \| close <file>` | Closes restored access to shared artifacts, copies, public pages and accounts; see [Go back to an earlier version](#go-back-to-an-earlier-version). |
| `cadenza-server host-copies <backup or time>` | Before a restore: lists what was shared, changed or removed on other servers since that backup, as JSON; see [Other servers and a restore](#other-servers-and-a-restore). It only reads; safe while the server runs. |
| `cadenza-server owner reset-password` | Stop the server first. Reads the new owner password from stdin, signs out all the owner's devices and agents, unpairs computers, cancels recovery codes and keeps passkeys. |
| `cadenza-server owner remove-passkeys` | Removes the owner's passkeys when they are lost, and says how the owner signs in now; stop the server first. |
| `cadenza-server device list \| approve <code> \| deny <code>` | Local mode: lists, approves or denies phones and browsers asking to connect. |
| `cadenza-server export <artifact-id> <file.cadenza> [--name <sender>]` | Saves an artifact as a signed `.cadenza` file. If it fails, a file already at that path stays as it was. Stop the server first: the command refuses while it runs. |
| `cadenza-server open <file.cadenza> [--accept] [--again]` | Opens a `.cadenza` file read-only. One you already have is named instead of added; `--again` adds another copy. Stop the server first: the command refuses while it runs. |
| `cadenza-server unused-files` | Lists the stored files nothing uses, and why, as JSON. It only reads and deletes nothing; safe while the server runs. |
| `cadenza-server health` | Exits 0 when this machine's running server answers `/healthz` with `200`, also while it says `"slow":"database"`: the database check had to wait. This does not confirm that saves are going through. |
| `cadenza-server upgrade [--check] [--version V]` | Updates the server; see below. |
| `cadenza-server update-check` | Prints what the [daily update check](../update-check.md) sends, and sends nothing. |
| `cadenza-server version` | Prints the version, such as `cadenza-server 0.3.0`. With `--schema`, the database schemas this version has: the same ones in two versions mean that going from one to the other changes nothing in the database. |

## Keep the server key

With SQLite, a **new** server in Docker or from `install-server.sh` creates `secret.key` in the data
folder (`/data/secret.key` in Docker), beside the database, and says so in its log. Keep that folder
on a persistent volume. A server that already has data gets no key by itself, since its backups would
then need a file you don't know of. With Postgres the server never makes a key either, since the data
folder may not outlive the container. In both cases supply one as below. A `secret.key` that is
already in the folder is used.
`install-server.sh` and `backup` print where the key is.
Copy the key to a private place **separate from your backups**. Cadenza's backup command never
includes this file. A backup of the whole volume does. The key protects stored secrets, not your
artifacts or the backup as a whole. Keep backups private too.

For a manual installation, set `CADENZA_SECRET_KEY_FILE` to a file readable only by the server.
Use an absolute path outside the blobs folder. For example, in an empty private directory:

```sh
(umask 077; set -C; openssl rand -hex 32 > secret.key)
export CADENZA_SECRET_KEY_FILE="$PWD/secret.key"
```

Alternatively set `CADENZA_SECRET_KEY` directly. Use 32 random bytes or 64 hexadecimal digits.
Set only one. Use the same setting for the service and its commands. The next start wraps existing
secrets. Without either setting or automatic setup, a server with unwrapped data still works;
Admin and the log remind you to set a key. Only use versions that understand wrapping with wrapped data.

`backup` shows `secrets_wrapped` and `key_fingerprint`. Label the saved key with that fingerprint.
Restore needs the matching key, even with `--force`. If the key is lost, the server cannot start
from that backup. For Docker, put the saved file back in the volume before restoring, readable by the
image's user, which runs as 65532, still mode 0600. Copy it in again (for example
`docker compose cp ./secret.key cadenza:/data/secret.key`), then on the host
`sudo chown 65532:65532 "$(docker volume inspect <volume> --format '{{.Mountpoint}}')/secret.key"` and
`sudo chmod 600` it. `<volume>` is `cadenza` for `docker run`, or `<project>_cadenza-data` for a Compose
stack, where `<project>` is its `COMPOSE_PROJECT_NAME` (`docker compose ps -a -q cadenza | xargs docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}'`).

To change the wrapping key, stop the server. Keep the current setting and make another key file
with a new name. Run `cadenza-server keys rewrap /absolute/path/new.key`. After success point the
service and commands to the new file. If interrupted, the database uses either the old or the new
key, never half of each. Check the fingerprint with a fresh backup. Keep old keys for older backups.

To change one of the server's own keys, stop the server and run `cadenza-server keys renew NAME`.
Choose carefully:

| NAME | What changes |
|---|---|
| `address_key` | Saved links can no longer be shown. Existing links still open. |
| `blob_signing_secret` | Current disk file and upload links end. |
| `file_signing_seed` | Earlier exports no longer verify as this server's files. |
| `relay_key` | The push relay sees a new server. |
| `vapid_private` | Browsers must subscribe to notifications again. |
| `handle_hash_key` | Renewal is refused while any former handle is on record, including names held permanently. You can still use `keys rewrap`. |

## When someone can't sign in

On a Public server, someone who lost their passkey can use any of these:

- **A recovery code.** They got ten with their first passkey, and each works once: **Use a recovery code** on the
  sign-in page.
- **An email code**, sent to the address of their account. If the server can't send email yet, set
  `CADENZA_SMTP_URL` and `CADENZA_SMTP_FROM`, restart it and turn on **Email code** in **Settings → Server admin →
  Sign-up and sign-in**. It then works for everyone who has confirmed an address.
- **Company sign-in**, if they used it with this account before. With Google as the provider and domains set under
  **Who can join**, only Google accounts that belong to a company with one of those domains get in; the domain of the
  email address doesn't count. This is checked at each sign-in. The server's owner always gets in with a Google account
  they connected, whatever its domain.
  - **A company with several domains:** list the one Google names for its accounts. When somebody is refused, the
    sign-in page and the server's log name it.
  - **After the update to v0.3.27:** look through the members in **Settings → Server admin → Users**. Existing sign-ins
    and passkeys still work, even for people Google sign-in would now refuse.
  - **Google behind your company's own SSO server:** that server has to check who belongs to the company. Cadenza goes
    by the domain of the email address there.
- **A code from a signed-in device**, if a phone or browser of theirs is still signed in: **Use a code from a signed-in
  device** on the sign-in page, approved on that device in **Settings → Devices**. This sign-in ends no later than the
  one that approved it, and it can't add a passkey.

If the server allows **company sign-in only**, recovery codes, email codes and passkeys work for nobody but the
server's owner. Everyone else uses company sign-in, or a code from a signed-in device.

After signing in with a recovery code, an email code or company sign-in, they remove the lost passkey in **Settings →
Account**, within 10 minutes of signing in. If the server lets them sign in with a passkey, they also add a new one and
make new recovery codes there.

An admin can't reset someone's sign-in, and inviting the same address again is refused. Without any of the ways above,
the account can't be opened again. What is left is a new, empty account: delete the old one, with everything in it, and
let the person join again. Before you delete it:

- If they are still signed in anywhere, they
  [export the account](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/) there. Nobody else can.
- Make sure they can come back. An invite needs a server that sends email, with **Email code** on. With company sign-in,
  they need no invite if your rules for who may join allow them.
- An admin can delete a member's account. Only the server's owner can delete an admin's.

**The server's owner** can use the same ways, and has one more. Stop the server and run
`cadenza-server owner remove-passkeys` on its computer. It removes the owner's passkeys, signs the owner out on
every browser and phone, and says how the owner signs in now. Agents keep working, and so do phones and browsers
approved on a Local server.

- **An owner who set the server up with a password** signs in with that password alone, until they add a passkey again.
  If the password is lost too, `cadenza-server owner reset-password` sets a new one. By itself it doesn't replace a lost
  passkey.
- **An owner who set the server up by email** signs in with a code sent to their address. If **Email code** is off, the
  command turns it on for the whole server. If the server can't send email, it removes nothing: set `CADENZA_SMTP_URL`
  and `CADENZA_SMTP_FROM` first.

After a password reset, check **Settings → Account**. If you don't recognize the email address, change it and verify
an address you control before removing passkeys. Remove any unfamiliar passkeys and make new recovery codes. Pair each
computer again with `cadenza login <server address>`.

With company sign-in only, press **Owner sign-in** on the sign-in page first.

On a Local server, `cadenza-server device approve <code>` also lets a browser or phone in again. With Docker
Compose, run `docker compose exec cadenza /cadenza-server device approve <code>` in the folder with the stack.

## Update the server

A new version may update the database when it starts, and an older version will not start on it afterwards. Back up
first: `cadenza-server backup <file>` ([backups and restore](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/)).

`cadenza-server upgrade --check` names the backup command for a server that `install-server.sh` set up.

Then update. How depends on how you installed it; `v0.3.0` stands for the version you want:

| Installed with | Update with |
|---|---|
| `install-server.sh` | `cadenza-server upgrade`, or run `install-server.sh` again |
| Homebrew | `brew upgrade cadenza-server && brew services restart cadenza-server` |
| `install-docker.sh` | run `install-docker.sh` again: it keeps `.env` and the data and moves the image to the new release |
| Docker Compose (`deploy/compose`) | set `CADENZA_VERSION=v0.3.0` in `.env` if it pins one, then `docker compose pull && docker compose up -d` |
| `docker run` | `docker pull ghcr.io/mutex-solutions/cadenza:v0.3.0`, then remove the container and start it again from that image with the same options and volume |

### cadenza-server upgrade

```sh
cadenza-server upgrade --check            # is there a newer one? names the backup command, changes nothing
cadenza-server upgrade                    # update to the latest release, once you have a backup
cadenza-server upgrade --version 0.3.0    # update to the version you name
```

It downloads the release for this OS and architecture from GitHub Releases, checks that the release workflow signed
the release's `checksums.txt` and that the download matches it, makes sure the new binary runs, and swaps it in.
Releases before v0.3.5 have no signature; `--version` installs one on its checksum alone. If anything fails, the old binary stays. Then it
restarts what `install-server.sh` started: the systemd user service, the launchd agent or, without either, the server in
the background. A server you started by hand is not stopped: the command says that it still runs and prints the line that
starts the new version.

```text
v0.3.0 updates the database when it starts. Back it up first if you have not: cadenza-server backup <file> (…)
Updated cadenza-server v0.2.11 → v0.3.0
Restarted the cadenza-server service: v0.3.0 is running.
```

The first line says "makes no database changes" when that is so, and "may update" for a version that does not tell.
For an older version it says that this one won't start on a database the newer one updated.
When `install-server.sh` set the server up, the backup command it names is longer: it backs up that server's data, whatever
settings your shell has for another server.

It says that the new version is running only once that version answers. If it does not answer within 30 seconds, the
command exits 1 and names the log and the way back to the version before.

It never installs an older version unless `--version` names it. A binary installed by Homebrew, or a server in a
container that `install-server.sh` did not set up, is not replaced: the command prints the commands from the table above instead and exits 1. If it cannot
write the binary's folder, run it as a user who can (for example with `sudo`).

### install-server.sh again

Running `install-server.sh` on a computer that already has the server updates it in place: it replaces the binary
(and the `cadenza` CLI next to it), keeps your settings and the CLI's pairing, restarts the service, and says what
changed:

```text
  Updated cadenza-server v0.2.11 → v0.3.0
  Updated cadenza v0.2.11 → v0.3.0
```

Without a systemd user session, as in a container, it runs the server in the background instead. After a restart of the
computer or container, or a change of the settings, start it again with
`sh ~/.config/cadenza-server/background/server.sh restart`; `stop` ends it, and its log is in the same folder. If
something else answers at the server's address already, such as a server you started by hand, it starts nothing and
says so.

`CADENZA_VERSION=v0.3.0` picks a version. `install.sh` does the same for the CLI on its own; the CLI also updates
itself with [`cadenza upgrade`](cli.md#upgrade).

## Remove Cadenza

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-server.sh | sh -s -- --uninstall   # the server
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh -s -- --uninstall          # the CLI
```

Without more, the server's settings and data and the CLI's pairings stay. Add `--purge` to delete them too:

- **The server:** the settings, the library, its files, the databases earlier restores kept, and `secret.key`. It lists
  them first and asks when it runs in a terminal; `--yes` skips the question. Without the key no backup can be restored,
  so copy it first if you keep one. Backups elsewhere, a Postgres database and an S3 bucket stay, and so does every other
  file in the data folder, which it names. A link there to another folder stays too, with everything behind it. If the
  data folder is your home folder, or `/`, the data in it stays. If it can't tell which folder it is, it deletes nothing
  and says so.
- **The CLI:** the pairings in `~/.config/cadenza`, never your home folder. It always takes the guide out of your agents (`cadenza setup --remove`). What stays is the
  guide in projects you added it to, and the `.cadenza` folders beside your agents' work. A server lists this
  computer until you remove it in **Settings → Devices**.

With Homebrew: `cadenza setup --remove && brew uninstall cadenza`, and `brew uninstall cadenza-server`. With Docker Compose:
`docker compose down`, with `-v` to delete the data.

## Go back to an earlier version

**First compare the two versions:** `cadenza-server version --schema` in each (v0.3.16 or later). If they print the same
schemas, install the earlier version (`cadenza-server upgrade --version <version>` after `install-server.sh`, else its
image or package) and stop here: the database fits, and restoring a backup
would only undo newer work. The rest of this section is for versions with different schemas.

An earlier version doesn't start on a database that a later one updated, so going back means restoring the backup you
made before the update. Everything since then is undone, **also what people closed**: links they removed,
switched off, let expire or reset, pages an admin took down and accounts that were disabled or deleted are open again. Close them before the server is back. The
command for that, `open-links`, came with v0.3.8; the older version's program doesn't need to know it.

**Sign-ins and machines.** Use the same program or Docker image (v0.3.26 or later) for all three
`open-links` commands: `save`, `check` and `close`. An earlier list cannot check sign-ins or machines.
If you get that warning, keep the server stopped and save a new list from the later database (see below).

**Invitations and libraries.** Since v0.3.26, the list also has the addresses that stopped all invitations, the
invitations that still work and the copies and pages people turned down or took out of their library. An
earlier list gives a warning about them.

**Shared artifacts.** Since v0.3.10, `open-links` checks share links and people separately. Closing a link
alone does not remove people who joined.
Going back to v0.3.9 requires a backup from before Share (schema 0070). It has no share links or people on
originals. Later edits, answers, approvals and trace entries disappear too. A restore cannot undo work an agent
already did. Check with the people involved before asking again.

If the backup already had Share, someone who left may be back with **Can edit**. Keep a current backup for
comparison. Keep the server isolated from agents, outgoing mail and share hosts until you can verify access.

Keep the server stopped, or unreachable, from step 1 to step 7. The names below are examples.

1. **Stop the server** and keep the later version's program under another name:
   `cp "$(command -v cadenza-server)" ./cadenza-server-new`. With Docker, note the later version's image tag instead.
   What stops a service that `install-server.sh` set up:
   - Linux: `systemctl --user stop cadenza-server`
   - Mac: `launchctl bootout gui/$(id -u)/solutions.mutex.cadenza-server`
2. **Save which links are open now**, with the later version: `./cadenza-server-new open-links save open-links.json`.
   Keep the file private like a backup. It identifies people with access, people who left and those the owner removed.
   It has the email addresses that want no invitations.
   It stores a mark of each share link, not the full link or token. If people here publish or send through
   other servers, also follow [Other servers and a restore](#other-servers-and-a-restore) now.
3. **Install the earlier version.** After `install-server.sh` that is `cadenza-server upgrade --version 0.3.7`. It
   also starts the service, which can't run yet and says so. Stop the service again. On a Mac, versions before
   v0.3.22 can't start a service that was stopped: they install the version and exit 1, and there is nothing to stop.
4. **Restore the backup** with the earlier version: `cadenza-server restore before-update.tar.gz --force`. The later
   version's database is kept aside: SQLite as `cadenza.db.before-restore` beside the database, Postgres in the schema
   `cadenza_before_restore`. A number follows the name when an earlier restore left one there. With files in S3, also bring back the files that were deleted since the backup, from the bucket's
   versions.
5. **See what is open again**, with the later version: `./cadenza-server-new open-links check open-links.json`. It lists
   `links`, `accounts`, and as `older` the links that show another text than they did, or whose end was set since: an
   earlier version than v0.3.9 knows no end, so they stay open for good.
   `access` counts sign-ins, machines, agent sessions and host keys to end, removed passkeys, used recovery
   codes, invitations that were taken back or used, and any owner password that changed since the backup.
   `invite_stops` counts the addresses that stopped invitations since, or allowed them again. `library` lists copies
   and pages that people had turned down or taken out of their library, or that were taken back from them.
   `shares` lists people, invitations and share links to close or limit. `missing_shares` lists access the backup
   lacks, including reset links. Nothing grants it again. If an invitation is pending again, the person must
   accept again. There is no need to send a new invitation. If an older list gives a warning, keep the server
   isolated and compare **Who can see it** and **Links** with owners by hand. Check blocks and **Keep up to date** too.
6. **Close them**, with the later version: `./cadenza-server-new open-links close open-links.json`. It removes the
   `links`, disables the `accounts` and ends the access listed under `access`. Some devices may need to sign in
   again. It stops and allows invitations as they were, and takes what `library` lists out again. Somebody whose
   invitation was used since needs a new one. If `owner_password` appears, set a fresh password with `cadenza-server owner reset-password` after closing.
   It also removes people who no longer had access, deletes closed or renewed
   share links and keeps the lower role and earlier end. An owner's removal or explicit **Can view** limit still
   applies to later links. Someone who left can accept an open link again. `people_removed` counts memberships
   and invitations closed, not restrictions added for people already out.
   Pass the notices to owners. They can invite people again by name. Links under `older` stay open. Use `--older`
   to remove them too, for example when somebody took something private out of a page. Run `check` again:
   `links`, `accounts`, `shares`, `library`, `invite_stops` and `access` must be empty, with no warning about an earlier list.
   Do not reuse the list after people change sharing again.
7. **Start the earlier version** only after the access checks above. Open a link you know. What starts the service:
   - Linux: `systemctl --user start cadenza-server`
   - Mac: `launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/solutions.mutex.cadenza-server.plist`

Run every command with the server's settings, as the account that runs it. With Docker, stop the container and use
`docker run --rm` with the server's own options and volume, the image of the version named in each step, and the files
in a folder you mount. The image runs as user 65532, so give that folder to it, with the backup in it:

```sh
mkdir going-back && cp before-update.tar.gz going-back/ && sudo chown -R 65532 going-back
docker run --rm --env-file /etc/cadenza/env -v cadenza:/data -v "$PWD/going-back:/work" \
  ghcr.io/mutex-solutions/cadenza:v0.3.26 open-links save /work/open-links.json
```

**You restored before saving?** Save from the database that was kept aside, then go on with step 5. `restore` prints its
name as `replaced_database_kept_as`; releases before v0.3.8 don't. Without it, take the newest one: the first restore's has no number, the
next ones end in 1, 2 and so on (`ls -lt "<data folder>"/cadenza.db.before-restore*`; for Postgres `\dn` in `psql` lists
the schemas). For SQLite set `CADENZA_DATABASE="sqlite:<data folder>/cadenza.db.before-restore"` for this one command, for
Postgres add `search_path=cadenza_before_restore` to the address in `CADENZA_DATABASE`, each with the number. If people
already used the restored server, what they made there before you saved is in the list too: read it before you close.

What to do by hand afterwards:

- **Links removed by `open-links close` can't be opened again.** That also holds for a page that was taken down; its owner can't answer with a
  counter-notice then. A page of which only a file was taken down is removed as a whole. Owners share anew.
- **Deleted accounts are disabled**, with everything in them back. Delete them again under **Admin → Users**.
- **Check agent permissions and blocks by hand.** Ask everyone to review **Settings → Devices** and sign out
  anything they don't recognize.
- **Account roles and email addresses** are the earlier ones: somebody who is no longer an admin is one again, and who changed
  their email signs in with the old address again. Look through **Admin → Users**.
- **Partly used invite links** have as many places left as they had at backup time. Under **Admin → Invites**, end
  any that now have too many places and make new links for the remaining places.
- **Server settings** are the earlier ones: ways to sign in that you turned off, limits and how long archived artifacts stay.
- **Who may share with somebody** is as it was: ask people to look at **Who can share** and the people they always accept or allowed.
- **Pages and artifacts that were taken down**: reports that came in since are gone. Take a reported artifact down again.
- **Deleted artifacts are back**, with their versions and drafts. Their owners delete them again.
- **Keep up to date** runs again where somebody turned it off.
- **Notifications** reach devices again where somebody turned them off.
- **Disconnected share hosts** are connected again.
- **Copies and pages on other servers** stay as they are there; see the next section.

## A restore was cut off

A power cut, a full disk or a stopped command can end a restore halfway. The server then doesn't start and `backup`
makes no backup; both say `a restore into this server is not finished`. The backup file is unharmed. With the server
still stopped, run the same restore again with `--force`:

```sh
cadenza-server restore before-update.tar.gz --force
```

The database from before the first try is still kept aside. The second try keeps the unfinished one too, under the next
number. Versions up to v0.3.24 don't notice an unfinished restore, so don't start one of them before the restore is done.
If one of them did the whole second restore, with SQLite, delete `cadenza.db.restore-not-finished` beside the database
afterwards: a later version doesn't start while it is there.

## Other servers and a restore

A restore changes this server only. Copies and public pages on other servers stay as they are there, and afterwards
nothing here knows about the newer ones. So, before the restore:

1. Run `cadenza-server host-copies <the backup's file>` with the version that runs now. Without the file, give the time
   of the backup, such as `2026-12-26T08:00:00Z`. Keep the list. It names people's accounts, email addresses and links, so
   store it like a backup.
2. Go through the lines with `"change": "made"`: those pages stay open on the other server, and after the restore their
   owner can't unpublish them from here. Have the owner unpublish what must not stay open **now**, while the server still
   knows it.

After the restore:

3. Go through the lines with `"change": "removed"`: this server lists them again although they are gone. Their owners
   unpublish them once more. For `"change": "changed"` the other server keeps the newer text, address, end and switch,
   while an older version of Cadenza shows neither the end nor the switch.
