# Limits

What one Cadenza server is built and measured for, the fixed limits in the code, and when to move from SQLite to
Postgres. The measurements come from the benchmark suite ([benchmarks](benchmarks.md)), which runs on every pull
request and every night.

## What is measured

Every benchmark run uses this library, built through the real services:

| | |
|---|---|
| Artifacts (threads) | 10,000, with about 25,700 versions |
| Machines | 20 |
| Agent sessions | 500 |
| Questions, notes and replies | about 2,400 questions and 3,000 notes with agent replies |
| Files referenced | about 3,300 |
| Background load during timing | 20 agents and an owner on two devices, about 18 requests a second |

On that library, every action's latency has a budget (for example the library page p50 15 ms / p95 25 ms / p99
40 ms, a post 2 / 5 / 25 ms, on SQLite; Postgres gets 2.5 times as much). **No action makes more queries on 10,000
artifacts than on 1,000**, so lists and pages don't slow down as the library grows; this is checked on every run.

Capacity, full tier on a GitHub-hosted runner (December 2026, #39):

| Engine | Highest rate with every action within its p99 budget | Twice that rate | 10-minute soak |
|---|---|---|---|
| SQLite | 1,300 requests/s | served in full, 0 dropped | flat at 600/s |
| Postgres | 900 requests/s | served in full, 0 dropped | flat at 450/s |

The suite fails if the highest rate drops below 200 requests/s. A busy install (20 agents working at once and an
owner on two devices) makes about 18.

## Fixed limits

| What | Limit |
|---|---|
| Image | longest side 2,560 px (larger are scaled down); preview 640 px |
| Video | 500 MB, up to 1080p (MP4, fast-start) |
| Web page (one self-contained HTML file) | 10 MB |
| PDF | 25 MB |
| Other files | 25 MB |
| Text sources (Markdown, Mermaid, Vega) | 1 MB |
| Library page | 50 rows by default, up to 200 |
| Search | up to 8 words; word prefixes in titles and block names, parts of machine, agent and repo names |
| Access requests | 5 open per session, 20 per machine; each expires after 24 hours or when its session ends |
| Download links | valid 5 minutes |
| Agent session keys | expire after 7 days unused |
| Change log for apps that were offline | 30 days (longer: the app reloads everything) |
| Thread takeover after `/clear` | the old session idle 10 minutes |
| Servers per database | one (a second refuses to start) |
| Push relay | native token at most 512 bytes at registration; sealed handle at most 1024 bytes; push body at most 2048 bytes |
| LAN discovery | UDP multicast TTL 1; datagrams at most 2,048 bytes; one probe reply per source per 500 ms; announced hosts are private (RFC 1918) IPv4; waiting list at most 50 pairings |

There is no fixed limit on the number of threads, versions, machines or sessions; the measured sizes above are
what is known to stay within budget.

## Accounts

**Local mode** is one person's space: one owner, no accounts.

**Public mode** runs many accounts, each its own workspace, with per-account quotas set by admins
([Public mode walkthrough](self-hosting.md#public-mode-walkthrough)). The benchmark library is one account; plan
with the request rates above, because the load is driven by how many agents work at the same time, not by how many
accounts exist. Account counts have not been benchmarked separately, so use the Postgres recommendation below for
a busy Public server.

## SQLite or Postgres

Both engines run the same code and pass the same tests. SQLite is the default and needs nothing else to run;
with it, writes queue for one writer while reads run in parallel.

**Stay on SQLite when:**

- one person or a small team uses the server (Local mode is always this);
- fewer than about 100 agents work at the same time. 20 working agents make about 18 requests/s; SQLite was
  measured at 1,300/s on a modest runner, so 100 agents leave it more than ten times headroom;
- the database is on a local disk of the server's machine.

**Move to Postgres when any of these hold:**

- **Public mode with many accounts**, or a share host serving public links to people you don't control: load you
  don't control is better met by the engine with more headroom under heavy writing, and by a database you can run
  and watch on its own;
- **more than about 100 agents work at the same time**, or `/metrics` shows the request rate staying above about
  100/s (a tenth of the measured SQLite ceiling), or the SQLite write-ahead log checkpoint failing in `/healthz`;
- **the library grows well past 10,000 artifacts per account**: beyond what is measured. It is expected to hold
  (no query grows with the library), but Postgres is the safer place to find out;
- you need **managed backups, point-in-time recovery or replicas** from your database provider;
- the data directory would be on a **network file system** (NFS, SMB): SQLite's locking is not safe there.

Postgres writes are slower per call (every commit syncs to disk: a post takes about 3–4 ms at p50 against under 1
ms on SQLite), so a small install is a little faster on SQLite.

**Moving:** a whole-server backup restores only into the engine it was taken from. Moving from SQLite to Postgres
goes through account export and import: **Settings → Data → Export everything**, then **Import an export** into an
empty account on the Postgres server. Machines and devices are not exported, and neither are contacts, blocks,
share hosts or copy references; pair machines, sign in on devices and recreate those after moving. Import replaces
the destination's access-level and retention settings.
See [backups](backups.md#moving-between-servers-or-modes).

Either way there is **one server process per database**: run more than one and the second refuses to start.
