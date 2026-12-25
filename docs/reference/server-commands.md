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
| `cadenza-server backup <file>` | Writes a backup of the database (and files on disk); safe while the server runs. |
| `cadenza-server restore <file> [--force]` | Restores a backup into this configuration; stop the server first. |
| `cadenza-server host-copies <backup or time>` | Before a restore: lists what was shared, changed or removed on other servers since that backup, as JSON; see [Before you restore a backup](#before-you-restore-a-backup). It only reads; safe while the server runs. |
| `cadenza-server owner reset-password` | Sets the owner password, read from stdin; stop the server first. |
| `cadenza-server owner remove-passkeys` | Removes the owner's passkeys when they are lost, and says how the owner signs in now; stop the server first. |
| `cadenza-server device list \| approve <code> \| deny <code>` | Local mode: lists, approves or denies phones and browsers asking to connect. |
| `cadenza-server export <artifact-id> <file.cadenza> [--name <sender>]` | Saves an artifact as a signed `.cadenza` file. If it fails, a file already at that path stays as it was. |
| `cadenza-server open <file.cadenza> [--accept] [--again]` | Opens a `.cadenza` file read-only. One you already have is named instead of added; `--again` adds another copy. |
| `cadenza-server unused-files` | Lists the stored files nothing uses, and why, as JSON. It only reads and deletes nothing; safe while the server runs. |
| `cadenza-server health` | Exits 0 when this machine's running server answers `/healthz`. |
| `cadenza-server upgrade [--check] [--version V]` | Updates the server; see below. |
| `cadenza-server update-check` | Prints what the [daily update check](../update-check.md) sends, and sends nothing. |
| `cadenza-server version` | Prints the version, such as `cadenza-server 0.3.0`. |

## When someone can't sign in

On a Public server, someone who lost their passkey can use any of these:

- **A recovery code.** They got ten with their first passkey, and each works once: **Use a recovery code** on the
  sign-in page.
- **An email code**, sent to the address of their account. If the server can't send email yet, set
  `CADENZA_SMTP_URL` and `CADENZA_SMTP_FROM`, restart it and turn on **Email code** in **Settings → Server admin →
  Sign-up and sign-in**. It then works for everyone who has confirmed an address.
- **Company sign-in**, if they used it with this account before.
- **A code from a signed-in device**, if a phone or browser of theirs is still signed in: **Use a code from a signed-in
  device** on the sign-in page, approved on that device in **Settings → Clients**. This sign-in ends no later than the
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

With company sign-in only, press **Owner sign-in** on the sign-in page first.

On a Local server, `cadenza-server device approve <code>` also lets a browser or phone in again.

## Update the server

A new version updates the database when it starts, and an older version will not start on it afterwards. Back up
first: `cadenza-server backup <file>` ([backups and restore](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/)).

How you update depends on how you installed it:

| Installed with | Update with |
|---|---|
| `install-server.sh` | `cadenza-server upgrade`, or run `install-server.sh` again |
| Homebrew | `brew upgrade cadenza-server && brew services restart cadenza-server` |
| `install-docker.sh` | run `install-docker.sh` again: it keeps `.env` and the data and moves the image to the new release |
| Docker Compose (`deploy/compose`) | set `CADENZA_VERSION=v0.3.0` in `.env` if it pins one, then `docker compose pull && docker compose up -d` |
| `docker run` | `docker pull ghcr.io/mutex-solutions/cadenza:v0.3.0`, then remove the container and start it again from that image with the same options and volume |

### cadenza-server upgrade

```sh
cadenza-server upgrade             # update to the latest release
cadenza-server upgrade --check     # only say whether there is a newer one
cadenza-server upgrade --version 0.3.0
```

It downloads the release for this OS and architecture from GitHub Releases, checks that the release workflow signed
the release's `checksums.txt` and that the download matches it, makes sure the new binary runs, and swaps it in.
Releases before v0.3.5 have no signature; `--version` installs one on its checksum alone. If anything fails, the old binary stays. Then it
restarts the systemd user service or launchd agent that `install-server.sh` set up, or tells you to restart the
server yourself:

```text
v0.3.0 updates the database when it starts. Back it up first if you have not: cadenza-server backup <file> (…)
Updated cadenza-server v0.2.11 → v0.3.0
Restarted the cadenza-server service: v0.3.0 is running.
```

When `install-server.sh` set the server up, the backup command it names is longer: it backs up that server's data, whatever
settings your shell has for another server.

It says that the new version is running only once that version answers. If it does not answer within 30 seconds, the
command exits 1 and names the log and the way back to the version before.

It never installs an older version unless `--version` names it. A binary installed by Homebrew, or a server in a
container, is not replaced: the command prints the commands from the table above instead and exits 1. If it cannot
write the binary's folder, run it as a user who can (for example with `sudo`).

### install-server.sh again

Running `install-server.sh` on a computer that already has the server updates it in place: it replaces the binary
(and the `cadenza` CLI next to it), keeps your settings and the CLI's pairing, restarts the service, and says what
changed:

```text
  Updated cadenza-server v0.2.11 → v0.3.0
  Updated cadenza v0.2.11 → v0.3.0
```

`CADENZA_VERSION=v0.3.0` picks a version. `install.sh` does the same for the CLI on its own; the CLI also updates
itself with [`cadenza upgrade`](cli.md#upgrade).

## Before you restore a backup

A restore brings back everything as it was, **also what people closed since then**: a page that was unpublished,
switched off or had ended is open again, and a copy that was taken back is with its reader again. It also changes this
server only. Copies and public pages on other servers stay as they are there, and afterwards nothing here knows about
the newer ones.

So, before the restore:

1. Keep the server closed to the outside until the last step, for example by stopping the proxy in front of it.
2. Run `cadenza-server host-copies <the backup's file>` with the version that runs now. Without the file, give the time
   of the backup, such as `2026-12-26T08:00:00Z`. Keep the list. It names people's accounts, email addresses and links, so
   store it like a backup.
3. Go through the lines with `"change": "made"`: those pages stay open on the other server, and after the restore their
   owner can't unpublish them from here. Have the owner unpublish what must not stay open **now**, while the server still knows it.
4. Restore the backup.
5. Go through the lines with `"change": "removed"`: this server lists them again although they are gone. Their owners
   unpublish them once more. For `"change": "changed"` the other server keeps the newer text, address, end and switch,
   while an older version of Cadenza shows neither the end nor the switch.
6. On this server itself, unpublish again what was unpublished, switched off or ended since the backup, before you let
   people in.

Unpublish, rather than switch off, is no protection: a restore undoes both.
