---
title: Run a share host
description: Turn a Public mode server into a share host for public links, connect private servers to it, and handle reports and takedowns.
---

Give private Cadenza servers a public place to publish copies, and look after what gets published.

**For:** whoever runs a Public mode server that other servers publish to.

## Why

A Local mode server never answers the internet, so it can't hand out public links itself. Instead it sends a **frozen copy** of one artifact to a share host. A share host is any Public mode server. It serves the copy and never reads the sending server.

## Before you start

- A server in Public mode on HTTPS, preferably on Postgres. See [Deploy for a team](deploy-for-a-team.md) and [Capacity and limits](capacity-and-limits.md).
- An account on that server for each person who publishes.
- The private server can reach the host's address. The server reaches share hosts only on public addresses.

## Steps

1. **On the share host**, sign in and open **Settings → Sources → Host keys**. Press **+ Make a host key** and copy the key, which starts `cz_hk_`. It is shown only once.

   ![Settings → Host keys lists one key, studio, with a Stop button, above + Make a host key](../images/share-host-host-keys.webp)

   A host key only lets another server publish copies into your account on this host. **Stop** turns the key off; copies it already made stay.

2. **On the private server**, open **Settings → Sources → Add a share host**. Paste the host's address (`https://cadenza.example.com`) and the key, add a name if you like, and press **Add a share host**.

3. Decide what the host takes. **This server publishes copies here** turns the host on or off. **Agents may publish here** covers only public copies of an agent's own work; everything else waits for your OK.

## Check it worked

Publish one artifact under **⋯ → Share → Public link → Publish a copy**. Its link has the form `https://cadenza.example.com/p/<slug>` and opens in a signed-out browser.

## What the host serves

- **`/p/<slug>`** is a public page that anyone with the link can open. It has a strict content policy, asks search engines not to index it, and carries **Report this page**.
- **`/s/<slug>`** is a copy sent to a person. It opens only for that person, signed in on the host.
- Copies don't expire, and the host's sweep doesn't remove them. Deleting the original on the private server leaves the copy in place. The sender removes it with **Remove copy from cadenza.example.com**.
- Handles have 2 to 32 characters: lowercase letters, digits, `.`, `-` and `_`, starting with a letter or digit. Names that look alike are flagged.

## Reports

Visitors use **Report this page**, and people who block a sender can report them. Both reach **Settings → Reports** for admins. Open a report to see its snapshot, which is all you see of that person's content, then choose:

- **Dismiss:** nothing changes.
- **Remove the page:** the copy is taken down.
- **Suspend** the account: its owner can no longer sign in or publish.

## Takedown notices

Copyright notices and abuse reports come in through the form at `https://cadenza.example.com/report`, and nothing changes until you decide. In v0.2.4 there is no screen for them: an admin lists them with `GET /v1/reports` and decides with `POST /v1/reports/{id}/decide`. **disable** makes the page answer `451` with a link to the counter-notice form at `/report/counter`. After a counter-notice, **restore** is allowed once 10 business days have passed, unless the reporter went to court (**uphold**). For alerts, `/metrics` exposes `cadenza_reports_open` and `cadenza_takedowns_restore_due`. See [HTTP API](../reference/api.md) and [Monitoring](monitoring.md).

## Testing on one computer

When the private server and the host run on the same computer, set [`CADENZA_SHARE_HOSTS_LOOPBACK`](../reference/configuration.md)`=1` on the private server. Never set it in production.

## Next

- [Share an artifact](../use/share-an-artifact.md)
- [Sharing](../concepts/sharing.md)
- [Security model](../concepts/security-model.md)
