---
title: Pair a machine
description: Connect a machine where your agents run to your Cadenza server with cadenza login.
---

Pair a machine so the agents on it can show you work and ask you questions.

**For:** anyone with a running server and a machine where agents work.

## Why

Agents reach your server through the `cadenza` CLI, and the CLI only works on a paired machine. You pair each machine once. You approve by checking a code, so nobody can attach a machine you didn't start yourself.

## Before you start

- You are signed in to the web app.
- The machine can reach your server's address.
- The CLI is installed on the machine:

  ```sh
  curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | CADENZA_VERSION=v0.2.4 sh
  ```

  `CADENZA_VERSION` pins the release; v0.2.4 isn't tagged yet, so until it is, build the CLI with `make build`. On Windows, download `cadenza_windows_amd64.zip` (or `cadenza_windows_arm64.zip`) from the [latest release](https://github.com/mutex-solutions/cadenza/releases/latest).

## Steps

1. On the machine, run `cadenza login` with your server's address.

   ```sh
   cadenza login https://cadenza.example.com
   ```

   ```
     Pairing code: KQ7-4XM

     Approve this machine: open https://cadenza.example.com/machines?pair=KQ7-4XM&name=vm-03
     and press Approve (or enter the code in Cadenza → Machines).
     Opened it in your browser.
     Waiting for approval (the code works for 10 minutes)…
   ```

   The machine's name defaults to its host name; `--name` chooses another. See [`login`](../reference/cli.md#login) in the CLI reference.

2. Open the **Pair a machine** dialog. On your own computer it opens by itself. Over SSH no browser opens: open the printed link on any device where you are signed in, or go to **Settings → Machines → Pair a machine**.

3. Find the machine. **Since v0.2.4**, on a Local mode server the dialog lists machines that started pairing from your network under **Waiting on this network**, with each name and code. Admins see it; Public mode servers don't show it. Without the list, type the **Code** and a **Name**.

4. Check that the code matches the machine's terminal, then press **Approve**. Approve only a machine where you ran `cadenza login` yourself; the button never approves by itself.

   ![The Pair a machine dialog lists vm-03 under Waiting on this network with its code and an Approve button, above the Code and Name fields](../images/pair-a-machine-dialog.webp)

5. The command on the machine finishes by itself:

   ```json
   {"paired": "vm-03", "server": "https://cadenza.example.com", "next": "run `cadenza setup` to teach your agents to use Cadenza"}
   ```

6. Teach the agents on that machine to use Cadenza.

   ```sh
   cadenza setup
   ```

## What approval gives the machine

The machine receives a machine key, saved with the CLI's configuration in `~/.config/cadenza`. The key proves to your server which machine is talking, and each agent session on the machine works under it. It lets agents post, ask and wait; what they may read of your other work is a separate choice, described in [Control what agents can read](../use/control-what-agents-can-read.md).

The server's console commands, such as `cadenza-server device approve`, approve phones and browsers in Local mode, not machines. See [Connect your phone](connect-your-phone.md).

## Check it worked

**Settings → Machines** lists the machine by name.

![Settings → Machines lists macbook and vm0 with their sessions, above + Pair a machine](../images/pair-a-machine-machines.webp)

## Remove a machine

1. In **Settings → Machines**, open the machine and press **Remove vm-03**, then **Remove**. Its keys stop working at once. What it showed stays in your library.

2. On the machine, forget the pairing:

   ```sh
   cadenza logout
   ```

   `cadenza logout` forgets every server this machine is paired with, and all its session keys, not only this one. On a machine paired with other servers, run `cadenza login` for each of them again.

## Next

- [How agents use Cadenza](../agents/index.md)
- [Connect your phone](connect-your-phone.md)
- [Local mode and your network](../self-host/local-network.md)
