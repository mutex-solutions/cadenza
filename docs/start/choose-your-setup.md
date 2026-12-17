---
title: Choose your setup
description: Decide between Local mode, Public mode and the hosted service.
---

Pick the way of running Cadenza that matches who uses it and where from.

**For:** anyone about to install Cadenza, or wondering whether to change mode.

## The short answer

| If you… | Choose |
|---|---|
| work alone and reach the server from home or over Tailscale | **Local mode** |
| want teammates to have accounts, or to reach the server from anywhere | **Public mode** |
| don't want to run a server | **Hosted** (not open yet) |

## Side by side

| | Local mode | Public mode | Hosted |
|---|---|---|---|
| Who it is for | One person | A team, or you and the people you share with | People who don't run servers |
| Where it answers | Your computer and private network | The internet, over HTTPS | cadenza.mutex.solutions |
| How you sign in | One password; each new phone is approved from a device you trust | Accounts: passkeys, email links, company sign-in | An account |
| What you need | Docker or one binary | A domain with HTTPS, and Postgres | Nothing |
| Sharing outside | A copy on a share host | Public links from your own server | Public links |

## Local mode

A server on a private address starts in Local mode. It answers only your own computer, home network addresses and Tailscale, and refuses everything else with "This Cadenza server is in Local mode and answers only its own network."

There are no accounts. You set one password on first run, and each phone you add is approved once from a device you already use. To show an artifact to someone outside your network, you [publish a copy to a share host](../use/share-an-artifact.md).

Start here: [Quickstart](quickstart.md), then [Deploy for yourself](../self-host/deploy-for-yourself.md).

## Public mode

Public mode puts the server on the internet for more than one person. People have accounts with roles, sign in with a passkey, an email link or your company's sign-in, and join by invite. The server gives out public links itself.

It needs HTTPS and Postgres. A new server whose URL or listen address is public starts in Public mode; set [`CADENZA_MODE`](../reference/configuration.md)`=public` to lock it. Start here: [Deploy for a team](../self-host/deploy-for-a-team.md).

## Hosted

Hosted means cadenza.mutex.solutions, a Public mode server run by Mutex Solutions. It is not open yet at v0.2.4. The phone app already has a button for it under **Settings → Sources**.

## Changing your mind

You can switch under **Settings → Server mode** in the web app. The setting is locked when the server sets `CADENZA_MODE`. A server can't go back to Local mode while it has more than one account or a public address.

## Next

- [Quickstart](quickstart.md)
- [Modes](../concepts/modes.md)
- [Deploy for a team](../self-host/deploy-for-a-team.md)
