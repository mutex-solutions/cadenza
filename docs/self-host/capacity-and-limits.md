---
title: Capacity and limits
description: How much one Cadenza server handles, when to move from SQLite to Postgres, and the quotas, rates and timeouts you can plan around.
---

Size your server, pick the database and set the limits that you control.

**For:** anyone planning a server for more than a few agents, or a Public mode server.

## Why

One Cadenza process serves one database, and its limits are measured on every change. The load comes from how many agents work at the same time, not from how many accounts or artifacts exist. The exact limits are in [Reference → Limits](../reference/limits.md); this page explains what they mean for you.

## What one server handles

Every benchmark run uses a library of 10,000 artifacts, 20 machines and 500 agent sessions. It measures this under background load of about 18 requests a second, which is what 20 working agents and an owner on two devices produce. On a GitHub-hosted runner:

| Engine | Highest rate within every latency budget | 10-minute soak |
|---|---|---|
| SQLite | 1,300 requests/s | flat at 600/s |
| Postgres | 900 requests/s | flat at 450/s |

No action makes more queries on 10,000 artifacts than on 1,000, so pages don't slow down as the library grows. One CPU serves a busy install.

## SQLite or Postgres

**Stay on SQLite** when one person or a small team uses the server, fewer than about 100 agents work at the same time, and the data is on a local disk. Local mode always fits here, and SQLite is a little faster per write.

**Move to Postgres** when any of these is true:

- It's a Public mode server with many accounts, or a [share host](share-host.md) serving people you don't control.
- `/metrics` shows more than about 100 requests a second sustained, or `/healthz` fails its SQLite checkpoint check.
- Accounts grow well past 10,000 artifacts each.
- You want managed backups, point-in-time recovery or replicas.
- The data folder would sit on NFS or SMB, where SQLite's locking isn't safe.

A backup restores only into the engine it came from. To move from SQLite to Postgres, use **Settings → Data → Export everything** and import into an empty account on the new server. See [Backups and restore](backups-and-restore.md).

An import skips files the source's storage couldn't supply, and still succeeds. Before you retire the source server, open `manifest.json` in the export and look for `missing_files`. Recover any it lists from the source's storage or a backup and export again, then open a few attachments on the new server.

## One server per database

You can't add a second process for more capacity: a second server on the same database refuses to start. Scale by giving the one server more CPU and a faster disk, or by moving to Postgres.

## Limits you set

| What | Setting |
|---|---|
| Artifacts per account | [`CADENZA_QUOTA_ARTIFACTS`](../reference/configuration.md) |
| Stored megabytes per account, counted once per file | `CADENZA_QUOTA_MB` |
| Account invites per admin per day (default 20) | `CADENZA_INVITES_PER_DAY` |
| Email domains for share invites | `CADENZA_INVITE_DOMAINS` |

`0` means no limit. Admins override a member's quota with `POST /v1/accounts/{id}/quota`; only the owner changes an admin's. Quotas apply to uploads, generated artifacts, imports and `.cadenza` files. Usage is shown under **Settings → Accounts**.

## Built-in rates

You can't change these. Each one counts per client address, so set `CADENZA_TRUSTED_PROXIES` behind a proxy. Otherwise every client looks like the proxy and they all share one count.

- Sign-in, setup and other calls without a session: 10 a minute.
- Trying pairing or device codes: 20 a minute.
- Reports and counter-notices: 5 a minute.
- Copies sent to people: 60 an hour per account. Share invites: 20 a day per account.

## Connections and timeouts

- Live streams send a heartbeat every 20 seconds. Agents waiting for an answer hold a request for up to 30 seconds. Your proxy must not buffer these requests or cut them off sooner. See [Deploy for a team](deploy-for-a-team.md).
- With S3, files go straight between the store and the apps or CLI through signed links, and the server never carries the bytes.
- In trial mode (no S3), uploads pass through the server, and each request must finish within one minute. For large videos or slow links, use S3.
- Download links last 5 minutes. Apps that were offline for more than 30 days reload everything.

## Next

- [Reference → Limits](../reference/limits.md)
- [Monitoring](monitoring.md)
- [Configuration](../reference/configuration.md)
