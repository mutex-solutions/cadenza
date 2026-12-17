---
title: Deploy for yourself
description: Run a Cadenza server in Local mode with Docker, a release binary or a source build, set it up, and keep it updated.
---

Run your own Cadenza server for one person, on your computer or home network.

**For:** anyone who works alone and reaches the server from home or over Tailscale.

## Why

Local mode is the simplest way to run Cadenza. You get one password, with no accounts, email or domain. The server answers only private addresses, so it can't end up on the internet by mistake.

## Before you start

- A computer that stays on while your agents work. One CPU is enough.
- Its address on your network. These steps use `192.168.1.20`, so put yours in its place. Phones and other machines can't use `localhost`.
- Docker, or Linux or macOS for the release binary. The Docker image is linux/amd64 only.

## Steps

1. Start the server, in one of three ways.

   **Docker:**

   ```sh
   docker run -d --name cadenza --restart unless-stopped -p 8080:8080 -v cadenza:/data \
     -e CADENZA_PUBLIC_URL=http://192.168.1.20:8080 ghcr.io/mutex-solutions/cadenza
   ```

   Everything the server keeps is in the `cadenza` volume: the SQLite database and your files. Docker's default network hides the server from the phone app's **Found on this network**; type its address, or see [Local mode and your network](local-network.md).

   **Release binary:** download `cadenza-server_linux_amd64.tar.gz` from the [latest release](https://github.com/mutex-solutions/cadenza/releases/latest). Builds also exist for `linux_arm64` and, for any Mac, `darwin_universal`. Unpack it and run:

   ```sh
   CADENZA_PUBLIC_URL=http://192.168.1.20:8080 ./cadenza-server
   ```

   Data goes to `./data`; [`CADENZA_DATA_DIR`](../reference/configuration.md) moves it.

   **From source** (needs Go 1.26, Node 24 and pnpm 10):

   ```sh
   git clone https://github.com/mutex-solutions/cadenza
   cd cadenza
   make web build
   CADENZA_PUBLIC_URL=http://192.168.1.20:8080 ./bin/cadenza-server
   ```

   `make build` on its own leaves out the web app.

   [`CADENZA_PUBLIC_URL`](../reference/configuration.md) is the address that phones and agents use. Links and sign-in depend on it.

2. Read the one-time setup token. The server prints it to its log for as long as it has no owner.

   ```sh
   docker logs cadenza 2>&1 | grep -o 'cz_setup_[A-Za-z0-9_-]*'
   ```

   With the binary, the token is in the terminal where the server runs. If you lose it, restart the server before you finish setup and it prints a new one.

3. Open `http://192.168.1.20:8080`. Under **Set your password**, choose a password, paste the **Setup token** and press **Save password**.

   ![The first-run page, Set your password, asks for the password twice and the setup token](../images/deploy-for-yourself-setup.webp)

   A browser on the server's own computer, such as `http://localhost:8080` with the binary, isn't asked for the token. A browser that reaches a Docker container never counts as the server's own computer, so with Docker you always paste the token.

4. [Pair a machine](../devices/pair-a-machine.md), then [connect your phone](../devices/connect-your-phone.md).

## Check it worked

The web app shows an empty library, and **Settings → Server mode** shows Local. The server's log has a line `cadenza server listening` with `mode=local`.

## Local mode rules

- **Private addresses only.** The server answers its own computer, home networks (10/8, 172.16/12, 192.168/16, IPv6 ULA) and Tailscale (100.64/10, `*.ts.net`). Any other request gets "This Cadenza server is in Local mode and answers only its own network." That includes a request that a proxy forwarded from a public address.
- **The password works only on the server's own computer.** Every other browser and phone connects once, by approval from a device you already use or from the server's console. See [Connect your phone](../devices/connect-your-phone.md). With Docker, approval is the only way in after setup:

  ```sh
  docker exec cadenza /cadenza-server device list
  ```

- **One person.** There are no accounts, invites or email. To show work to someone else, publish a copy to a [share host](share-host.md).

## Which mode the server runs in

The server settles its mode when it starts, in this order:

1. [`CADENZA_MODE`](../reference/configuration.md), if it is set to `local` or `public`. It locks **Settings → Server mode**. With `local`, the server refuses to start if its URL or listen address is public.
2. Otherwise, the mode saved under **Settings → Server mode**. A server upgraded from v0.1 with an owner has Public saved.
3. Otherwise, the addresses. When `CADENZA_PUBLIC_URL` and `CADENZA_ADDR` are both private, the server runs in Local mode. When either is public, it runs in Public mode.

The server refuses to switch to Local mode while a public address is configured or while it has more than one account. [Modes](../concepts/modes.md) explains why.

## HTTPS on your own network

Browsers allow notifications and passkeys only over HTTPS. Over Tailscale, `tailscale serve --bg 8080` gives the server an HTTPS name. Set `CADENZA_PUBLIC_URL` to that name, for example `https://studio.tail1234.ts.net`. The server stays in Local mode, because `*.ts.net` is private.

## Update

Back up first (see [Upgrading](upgrading.md)). Then swap the container. The volume keeps your data.

```sh
docker pull ghcr.io/mutex-solutions/cadenza
docker stop cadenza && docker rm cadenza
```

Run the same `docker run` command as in step 1. To update the binary, stop it, replace the file and start it again.

## Next

- [Connect your phone](../devices/connect-your-phone.md)
- [Local mode and your network](local-network.md)
- [Backups and restore](backups-and-restore.md)
