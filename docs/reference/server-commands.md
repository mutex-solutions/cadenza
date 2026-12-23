---
title: Server commands
description: Every cadenza-server command, what it does, and how to update the server.
sidebar:
  order: 2
---

The commands of the `cadenza-server` program. Except for `version` and `upgrade`, each one reads the same
[configuration](configuration.md) as the server, so run it with the server's environment, as the account that runs
the server. `cadenza-server <command> --help` explains each one.

| Command | What it does |
|---|---|
| `cadenza-server` or `cadenza-server serve` | Runs the server (the default). |
| `cadenza-server address [--wait N]` | Prints the running server's addresses, the setup token while it has no owner, and the QR code for your phone. |
| `cadenza-server backup <file>` | Writes a backup of the database (and files on disk); safe while the server runs. |
| `cadenza-server restore <file> [--force]` | Restores a backup into this configuration; stop the server first. |
| `cadenza-server owner reset-password` | Sets the owner password, read from stdin. |
| `cadenza-server device list \| approve <code> \| deny <code>` | Local mode: lists, approves or denies phones and browsers asking to connect. |
| `cadenza-server export <artifact-id> <file.cadenza> [--name <sender>]` | Saves an artifact as a signed `.cadenza` file. If it fails, a file already at that path stays as it was. |
| `cadenza-server open <file.cadenza> [--accept] [--again]` | Opens a `.cadenza` file read-only. One you already have is named instead of added; `--again` adds another copy. |
| `cadenza-server health` | Exits 0 when this machine's running server answers `/healthz`. |
| `cadenza-server upgrade [--check] [--version V]` | Updates the server; see below. |
| `cadenza-server version` | Prints the version, such as `cadenza-server 0.3.0`. |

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

It downloads the release for this OS and architecture from GitHub Releases, checks it against the release's
`checksums.txt`, makes sure the new binary runs, and swaps it in. If anything fails, the old binary stays. Then it
restarts the systemd user service or launchd agent that `install-server.sh` set up, or tells you to restart the
server yourself:

```text
v0.3.0 updates the database when it starts. Back it up first if you have not: cadenza-server backup <file> (…)
Updated cadenza-server v0.2.11 → v0.3.0
Restarted the cadenza-server service: v0.3.0 is running.
```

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
