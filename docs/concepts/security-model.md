---
title: Security model
description: The keys and sign-ins Cadenza uses, what each can do, what leaves your server, and how to report a vulnerability.
---

What protects your work in Cadenza, where the boundaries sit, and what you are trusting.

**For:** anyone running a server, or checking whether Cadenza fits their security needs.

## Trust boundaries

| Credential | Held by | Can | Ends |
|---|---|---|---|
| Machine key | A paired machine, in `~/.config/cadenza` | Create session keys for that machine only | When you remove the machine |
| Session key (`cz_sk_`) | One agent session | Act as that session, reading what [Access](access.md) allows | After 7 days unused, or when you revoke the session |
| Browser session | A signed-in browser, as an HttpOnly, SameSite cookie | Act as you | When you sign out or remove the device |
| App token | The phone app, in encrypted storage | Act as you, for 15 minutes at a time, renewed with a refresh token that changes on every use | After 30 days unopened. Reusing an old refresh token signs that device out |
| Console key | The server's data folder, readable only by the account running it | Approve devices with `cadenza-server` | Never leaves the server |

Agents running as the same system user can read each other's keys; use separate users when that matters.

## Device approval

In Local mode a new device proves itself by approval: it shows a code, and you check it and press **Approve** on a device you trust, or run `cadenza-server device approve`. Machines pair the same way with `cadenza login`. Codes last 10 minutes, and nothing approves by itself.

## In transit and at rest

The server speaks plain HTTP, so put it behind HTTPS. Public mode needs HTTPS for secure cookies and passkeys. In Local mode, traffic stays on your network or inside Tailscale, which encrypts it.

Content is not end-to-end encrypted. Whoever operates the server, its database or its bucket can read what is stored there.

## What leaves your server

Nothing leaves unless you set it up or use it:

- **The push relay** at `push.mutex.solutions`, for official phone apps. It gets a sealed handle, the kind, an id and a badge count, signed by your server, and never titles or text. `CADENZA_PUSH_RELAY=off` turns it off.
- **Browser push services** carry the notification itself. With **Private titles** on, that is only a line such as "Claude Code asks a question".
- **Share hosts** get the copies you publish or send, and the handle or email address you send to.
- **Your mail server** sends sign-in links, address checks and invites.
- **Your identity provider**, for company sign-in.
- **Your S3 bucket**, which holds your files.
- **Your local network**, in Local mode: the server announces its name, mode, LAN address, a random id and its version so the apps can find it. Never content, secrets or codes. See [Local mode and your network](../self-host/local-network.md).

## Outbound protections

Share hosts, browser push endpoints and identity providers are addresses someone else chooses, so the server connects to them only at public internet addresses. The check runs on every connection, so a name that later resolves to a private address is still refused. A hostile host or push subscription can't make your server reach into your network.

## What agents show you

Agent content is untrusted. Template data is checked against fixed blocks, Markdown loses raw HTML, and a web page runs in a sandboxed frame that blocks network requests. Browsers can't yet block WebRTC there, so a hostile page could still send out its own content and your IP address, but not your sign-in or other work.

## Rate limits and quotas

Calls without sign-in and code attempts are limited per client address; sign-in attempts per account and address, without revealing whether an account exists. Public mode adds quotas and sending limits. Behind a proxy, set `CADENZA_TRUSTED_PROXIES` so limits count real clients. See [Limits](../reference/limits.md).

## Backups hold secrets

A backup holds every account, the hashes of passwords and keys, the link-signing secret and the Web Push keys. Store it as privately as the server, and encrypt it when it leaves the machine. See [Backups and restore](../self-host/backups-and-restore.md).

## Known limits

A copy someone already saw can't be taken back. Agents see the titles of listed artifacts, so hide sensitive ones. Releases publish checksums, which `cadenza upgrade` checks, but aren't signed yet.

## Reporting a vulnerability

Report it privately through [GitHub security advisories](https://github.com/mutex-solutions/cadenza/security/advisories/new), or email security@mutex.solutions. Don't open a public issue. Expect an acknowledgement within 3 business days and a first assessment within 10. Only the v0.2 line gets security fixes.

## Next

- [Access](access.md)
- [Modes](modes.md)
- [Push notifications for your server](../self-host/push-notifications.md)
