---
title: Deploy for yourself
description: Run a Cadenza server in Local mode with Docker, a release binary or a source build, set it up, and keep it updated.
---

Run your own Cadenza server for one person, on your computer or home network.

**For:** anyone who works alone and reaches the server from home or over Tailscale.

## Why

Local mode is the simplest way to run Cadenza. You get one password, with no accounts, email or domain. The server refuses requests from public addresses, but that check only sees what reaches it, so keep the port itself off the internet too: see [Keep it off the internet](#keep-it-off-the-internet).

## Before you start

- A computer that stays on while your agents work. One CPU is enough.
- Its address on your network. These steps use `192.168.1.20`, so put yours in its place. Phones and other machines can't use `localhost`.
- Docker, or Linux or macOS for the release binary. The Docker image is linux/amd64 only.

## Steps

1. Start the server, in one of three ways.

   **Docker:**

   ```sh
   docker run -d --name cadenza --restart unless-stopped -p 8080:8080 -v cadenza:/data \
     -e CADENZA_PUBLIC_URL=http://192.168.1.20:8080 ghcr.io/mutex-solutions/cadenza:v0.2.4
   ```

   Everything the server keeps is in the `cadenza` volume: the SQLite database and your files.

   **v0.2.4 isn't tagged yet.** These steps pin `v0.2.4`; the latest published release is still v0.1.7, which has no setup token, skills or device approval. Until the tag exists, build both in a clone of the repository: `docker build -t ghcr.io/mutex-solutions/cadenza:v0.2.4 .` for the image, and `make build` for `bin/cadenza`.

   **Release binary:** download `cadenza-server_linux_amd64.tar.gz` from the [v0.2.4 release](https://github.com/mutex-solutions/cadenza/releases/tag/v0.2.4). Builds also exist for `linux_arm64` and, for any Mac, `darwin_universal`. Unpack it and run:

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

With private addresses and no [`CADENZA_MODE`](../reference/configuration.md), a new server runs in Local mode. `CADENZA_MODE=local` locks it there, and refuses to start with a public URL or listen address. [Modes](../concepts/modes.md#how-a-server-settles-its-mode) has the full order and the switching rules.

## Keep it off the internet

- Don't forward the port on your router, and keep your firewall closing it to the outside.
- Listen on a private interface only: `CADENZA_ADDR=192.168.1.20:8080`, or your Tailscale address. With Docker, publish to that address: `-p 192.168.1.20:8080:8080`.
- A proxy in front can hide where requests come from. One that forwards without an `X-Forwarded-For` header, such as Docker Desktop's port forwarding, makes every client look private. Put a proxy that sets the header in front, and name it in [`CADENZA_TRUSTED_PROXIES`](../reference/configuration.md).

## HTTPS on your own network

Browsers allow notifications and passkeys only over HTTPS. Over Tailscale, `tailscale serve --bg 8080` gives the server an HTTPS name. Set `CADENZA_PUBLIC_URL` to that name, for example `https://studio.tail1234.ts.net`. The server stays in Local mode, because `*.ts.net` is private.

## Update

Back up first (see [Upgrading](upgrading.md)). Then swap the container. The volume keeps your data.

```sh
docker pull ghcr.io/mutex-solutions/cadenza:v0.2.5
docker stop cadenza && docker rm cadenza
```

Run the same `docker run` command as in step 1, with the new tag. To update the binary, stop it, replace the file and start it again.

## Next

- [Connect your phone](../devices/connect-your-phone.md)
- [Local mode and your network](local-network.md)
- [Backups and restore](backups-and-restore.md)
