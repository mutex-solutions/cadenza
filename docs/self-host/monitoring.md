---
title: Monitoring
description: Watch a Cadenza server with /healthz, /metrics, request logs and ready-made alert rules.
---

Know when your server is down, slow or failing before the people who use it notice.

**For:** anyone running a Cadenza server that others rely on.

## Why

One server process serves everything, so watching it is short work. Watch one health URL, one metrics endpoint and a request log. Ready-made Prometheus rules ship with the code.

## Before you start

- Any uptime checker for `/healthz`.
- For metrics, Prometheus or a compatible scraper such as Grafana Cloud.

## Steps

1. **Probe health.** Point your uptime checker or blackbox exporter at `/healthz`:

   ```sh
   curl -fsS https://cadenza.example.com/healthz
   ```

   ```json
   {"database":"ok","status":"ok","storage":"ok"}
   ```

   The server checks that the database reads and writes and that file storage works. A failing part answers `503` and is marked `failing`. The cause goes to the log, never into the answer. A result is reused for 2 seconds, so frequent probes are cheap.

2. **Turn on metrics.** `/metrics` stays off until you set [`CADENZA_METRICS_TOKEN`](../reference/configuration.md) to at least 16 characters:

   ```sh
   openssl rand -hex 32
   ```

   Scrapers send the token as a Bearer token:

   ```yaml
   - job_name: cadenza
     scheme: https
     authorization: {credentials_file: /etc/prometheus/cadenza-token}
     static_configs: [{targets: ["cadenza.example.com"]}]
   ```

3. **Load the alert rules.** [`deploy/hosted/monitoring`](https://github.com/mutex-solutions/cadenza/tree/main/deploy/hosted/monitoring) has `prometheus.yml`, `alerts.yml`, blackbox probes and an Alertmanager example. Change the hostnames to yours. Each alert links to a section of the [hosted runbook](https://github.com/mutex-solutions/cadenza/blob/main/docs/hosted/runbook.md).

4. **Ship logs.** Set `CADENZA_LOG_FORMAT=json` for one JSON object per line. `CADENZA_LOG_LEVEL` takes `debug`, `info`, `warn` or `error`.

## Check it worked

`/metrics` answers with the token and `401` without it, and Prometheus shows the target as up. A test alert reaches you.

## What the metrics cover

- **Requests:** `cadenza_http_requests_total` and `cadenza_http_request_duration_seconds`, broken down by route pattern and status. `cadenza_http_panics_total` counts handler panics.
- **Database pools:** open, in use and waiting connections (`cadenza_db_*`). SQLite also reports its write-ahead log checkpoints (`cadenza_sqlite_*`).
- **Live updates:** subscribers, held events and lag (`cadenza_bus_*`), plus open streams (`cadenza_sse_streams`).
- **Moderation:** `cadenza_reports_open` and `cadenza_takedowns_restore_due`.
- **Build:** `cadenza_build_info`.

The shipped alerts page someone when the API or `/healthz` is down for 2 minutes, when more than 5% of requests fail, or when live updates lag by more than 1,000 events. They open a ticket for slow requests (p95 over 1 second), panics and waiting connections.

## Request logs

Every request logs one line with `request_id`, `method`, `route` (the pattern, never the real path), `status`, `duration_ms` and `bytes`. Query strings, headers, cookies, keys and content are never logged. Health checks and scrapes log only at `debug`.

The server keeps a well-formed `X-Request-Id` from your proxy and makes one up otherwise. Every response and error body carries it, so you can find someone's error in the log.

## Shutdown and lost locks

On a stop signal, the server finishes open requests and closes live streams within 10 seconds. Give your container at least 20 seconds before a kill. If the server loses its database lock while running, it logs `lost the database writer lock; stopping` and exits at once. Your restart policy then brings it back. See [Upgrading](upgrading.md#one-server-per-database).

## Next

- [Capacity and limits](capacity-and-limits.md)
- [Upgrading](upgrading.md)
- [Configuration](../reference/configuration.md)
