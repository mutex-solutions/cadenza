---
title: Modes
description: What Local mode, Public mode and hosted each allow and refuse, how a server settles its mode, and what switching changes.
---

Why a Cadenza server runs in one of two modes, and what each one lets in.

**For:** anyone choosing a setup, or wondering why a server refused a request. To pick one, use [Choose your setup](../start/choose-your-setup.md).

## Why modes exist

A private tool for one person and a service for many need opposite defaults. One should refuse the internet and skip accounts; the other needs accounts, HTTPS and consent between strangers. The mode picks the defaults; the code is the same.

## Local mode

Local mode is one person's server on a private network.

- **It answers only private addresses:** its own computer, home networks (10/8, 172.16/12, 192.168/16, IPv6 ULA) and Tailscale (100.64/10, `*.ts.net`). Anything else gets "This Cadenza server is in Local mode and answers only its own network." That includes a request that a proxy forwarded from a public address.
- **There are no accounts.** You are the owner. First-run setup asks for the setup token from the server's log, unless you open the app on the server's own computer.
- **The password works only on the server's own computer.** Every other browser and phone connects once, approved from a device you already use or from the server's console.
- **It has no invites and no other accounts, and it can't serve public links**, because nobody outside can reach it. To show work outside, it sends a copy to a [share host](sharing.md).

## Public mode

Public mode puts the server on the internet for more than one person.

- **Each account is its own workspace.** Nobody sees another account's artifacts, machines or settings. A machine belongs to the account that approved its pairing code.
- **Roles.** The **owner** is the first account. **Admins** manage accounts, invites, sign-in, quotas and reports. **Members** have their own workspace. Admins never open anyone's content, apart from the snapshot attached to a report they handle.
- **Sign-in** uses passkeys, one-time email links or [company sign-in](../self-host/company-sign-in.md). The password is off unless an admin turns it on, and then it also needs a passkey.
- **Public links and sending to people** follow the consent rules in [Sharing](sharing.md).
- **It needs HTTPS**, because secure cookies and passkeys depend on it. Postgres is recommended.

The people who operate the server can still read what is stored. Content isn't end-to-end encrypted, and admin roles in the app don't change that.

## Hosted

Hosted means cadenza.mutex.solutions, a Public mode server that Mutex Solutions runs from the same open-source code. It is not open yet at v0.2.4. Once it opens, you can also add it to your own server as a share host.

## How a server settles its mode

When the server starts, the first of these that applies wins:

1. **`CADENZA_MODE`**, set to `local` or `public`. It locks **Settings → Server mode**. With `local`, the server refuses to start if its URL or listen address is public.
2. **The stored setting** from **Settings → Server mode**.
3. **The addresses.** When `CADENZA_PUBLIC_URL` and `CADENZA_ADDR` are both private, the server runs in Local mode. When either is public, it runs in Public mode.

So a server on your home network starts in Local mode, and a server already on the internet keeps working after an upgrade. For a Public deployment, set `CADENZA_MODE=public` so nobody can switch it by mistake. The variables are in [Configuration](../reference/configuration.md). Setting up each mode is covered in [Deploy for yourself](../self-host/deploy-for-yourself.md) and [Deploy for a team](../self-host/deploy-for-a-team.md).

## Switching

You switch under **Settings → Server mode**, unless `CADENZA_MODE` locks it. Two switches are refused, because each would break what Local mode promises:

- **To Local with more than one account.** Local mode is one person's space, and the other accounts would lose their way in. Move them to another server first, with export and import.
- **To Local while a public address is configured.** The server would refuse every request that reaches it at that address.

Switching keeps your library, machines and settings. Going from Local to Public opens the server to sign-in from anywhere, so set up HTTPS and a passkey first.

## Next

- [Choose your setup](../start/choose-your-setup.md)
- [Security model](security-model.md)
- [Deploy for a team](../self-host/deploy-for-a-team.md)
