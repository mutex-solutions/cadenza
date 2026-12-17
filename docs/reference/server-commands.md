---
title: Server commands
description: Every cadenza-server command, what it does, and what it prints.
---

The commands of the `cadenza-server` program. Each one reads the same [configuration](configuration.md) as the server, so run it with the server's environment, as the account that runs the server.

With Docker, run a command inside the running container, or in a new container with the same volume and settings:

```sh
docker exec cadenza /cadenza-server device list
docker run --rm --env-file /etc/cadenza/env -v cadenza:/data ghcr.io/mutex-solutions/cadenza version
```

Commands that finish print one line of JSON on stdout. Errors go to stderr, and the exit code is 1.

## serve

```sh
cadenza-server
cadenza-server serve
```

Runs the server. This is the default when you give no command. It stops on `SIGTERM` or Ctrl-C, finishing open requests first. Only one server may use a database at a time; see [Upgrading](../self-host/upgrading.md#one-server-per-database).

## backup

```sh
cadenza-server backup /backups/cadenza-2026-12-15.tar.gz
```

Writes a backup of the database, and of the files when they are on disk, to one file. It is safe while the server runs. With S3, the bucket needs its own backup. See [Backups and restore](../self-host/backups-and-restore.md).

```json
{"backup": "/backups/cadenza-2026-12-15.tar.gz", "engine": "sqlite", "schema_version": 23, "files": 412, "storage": "disk"}
```

## restore

```sh
cadenza-server restore /backups/cadenza-2026-12-15.tar.gz
cadenza-server restore /backups/cadenza-2026-12-15.tar.gz --force
```

Restores a backup into this configuration. Stop the server first. It refuses a database that already holds data unless you pass `--force`, which keeps the old database aside. See [Backups and restore](../self-host/backups-and-restore.md#restore).

## owner reset-password

```sh
cadenza-server owner reset-password
```

Sets the owner's password. It reads the new password from stdin, so you can type it or pipe it in. Use it when you forgot the password, with the server stopped.

## device

```sh
cadenza-server device list
cadenza-server device approve KQ7-4XM
cadenza-server device deny KQ7-4XM
```

Lists, approves or denies phones and browsers asking to connect to a Local mode server. Run it on the server's computer while the server runs: it signs in with the console key in the data folder. See [Connect your phone](../devices/connect-your-phone.md).

```json
{"approved": "Pixel 8", "device_id": "dv_123"}
```

Machines pair with `cadenza login` instead; see [Pair a machine](../devices/pair-a-machine.md).

## export

```sh
cadenza-server export t_123 checkout-redesign.cadenza --name "Mai Tran"
```

Saves the latest version of an artifact as a signed `.cadenza` file. Whoever receives the file can open it on their own server and pass it on. `--name` is the sender name the file carries.

```json
{"file": "checkout-redesign.cadenza", "size": 48213, "sender": "Mai Tran"}
```

## open

```sh
cadenza-server open checkout-redesign.cadenza
cadenza-server open checkout-redesign.cadenza --accept
```

Opens a `.cadenza` file read-only in this server's library. A file from a sender you haven't accepted before only shows who sent it; check them, then run it again with `--accept`.

## version

```sh
cadenza-server version
```

Prints the version, such as `cadenza-server v0.2.4`.
