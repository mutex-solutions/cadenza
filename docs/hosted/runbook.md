# Hosted service runbook

For whoever is on call for cadenza.mutex.solutions. The setup is in
[deploy/hosted](../../deploy/hosted/README.md). Commands below run in `deploy/hosted` on the API VM.

Useful at any time:

```sh
docker compose ps
docker compose logs --since 30m cadenza | grep -v '"level":"DEBUG"'
curl -fsS https://cadenza-api.mutex.solutions/healthz
curl -fsS -H "Authorization: Bearer $(cat /etc/prometheus/cadenza-metrics-token)" https://cadenza-api.mutex.solutions/metrics
```

Every error answer carries a `request_id`; search the log for it.

## Alerts

### CadenzaDown

Prometheus can't scrape the API or `/healthz` doesn't answer.

1. `curl -v https://cadenza-api.mutex.solutions/healthz` from outside. DNS, TLS or the VM itself?
2. On the VM: `docker compose ps`. If `cadenza` is restarting, read `docker compose logs --tail 100 cadenza`.
3. "another Cadenza server is using this database": a second server holds the lock (an overlapping deploy, a
   stray `docker run`, a Fly machine you didn't expect). Stop the extra one; the right one then starts.
4. Caddy down or certificate errors: `docker compose logs caddy`.
5. Post on the status page if it lasts more than 5 minutes.

### WebAppDown

The web app on Cloudflare Pages doesn't answer. Check the Cloudflare status page and the Pages project's
deployments; roll back to the previous deployment in the Pages dashboard if the last one is broken.

### HealthzFailing

`/healthz` answers `503`: the database or file storage is failing. The answer names which; the log has the cause
(`health check failed`, with the request id).

- **database:** is managed Postgres up, reachable, not out of disk or connections? The server reconnects on its
  own once it is.
- **storage:** is R2 reachable, and are the keys still valid (rotated, expired)?

### HighErrorRate

More than 5% of requests fail with a `5xx`. Group by route:
`sum by (route) (rate(cadenza_http_requests_total{status=~"5.."}[10m]))`. Find request ids for that route in the
log. Usually the database or storage (see HealthzFailing); if it started with a deploy, roll back.

### SlowRequests

p95 over 1 s for 10 minutes (live streams and waits excluded). Check the per-route histogram, database connection
waits (DBPoolSaturated) and the VM's CPU and memory. A sudden jump after a deploy: roll back and file an issue with
the benchmark comparison.

### Panics

A request handler panicked. The log has the stack with the request id (`level=ERROR`, `panic`). The server keeps
running. File an issue with the stack (never with user content); page only if it repeats on every request.

### DBPoolSaturated

Queries wait for a free connection. Look at `cadenza_db_in_use_connections` against
`cadenza_db_max_open_connections`, slow queries on the Postgres side, and whether the Postgres plan's connection
limit was lowered.

### BusLag

Committed changes aren't reaching apps and agents (`cadenza_bus_lag_events` over 1000 for 5 minutes). Check
`cadenza_bus_held_events` and `cadenza_bus_open_batches`: a write that never ends holds everything after it. If it
doesn't recover, restart the server with `./deploy.sh <current tag>`; apps catch up from the change log.

### ReportWaiting

A takedown or abuse report has waited a day for a decision. Handle it as in
[Takedown notices](#takedown-notices).

### RestoreDue

A takedown was answered with a counter-notice and the waiting period (10–14 business days) is over. Unless the
person who sent the notice told us they filed a court action, restore the content (`restore`); if they did, keep
it down and `close` the report with a note.

## Takedown notices

Notices come in through the form at `https://cadenza.mutex.solutions/report` (or by email to the designated agent;
enter those through the same form). The policy is [legal/takedown.md](legal/takedown.md).

```sh
API=https://cadenza-api.mutex.solutions
# Signed in as the owner (the web app's cookie), or with the owner's token:
curl -fsS -H "Authorization: Bearer $OWNER_TOKEN" $API/v1/reports
curl -fsS -H "Authorization: Bearer $OWNER_TOKEN" -H 'Content-Type: application/json' \
  -d '{"action":"disable","note":"valid copyright notice"}' $API/v1/reports/<id>/decide
```

Actions: `disable` (the reported page answers `451` from now on and the uploader can send a counter-notice at
`/report/counter`), `reject` (incomplete or not credible; reply to the sender why), `restore` (bring it back after
a counter-notice and the waiting period), `close` (done, nothing more to do).

1. Is the notice complete (work, URL on our service, contact, good-faith and accuracy statements, signature)? If
   not, `reject` and ask for what's missing.
2. Copyright, malware, phishing or clearly illegal content: `disable` the same day.
3. Tell the uploader what was disabled and how to send a counter-notice.
4. Counter-notice received: forward it to the sender; RestoreDue fires when the waiting period ends.
5. Repeat infringers: suspend the account as the terms say.

## Deploy

Normally the [Deploy to hosted](../maintainers/deploying-hosted.md) workflow runs after a successful release (or by hand with
a tag): preflight, API first, then the web app. On the VM directly:

```sh
./deploy.sh v0.2.5
```

It stops the running server, starts the new one and waits for `/healthz`. Never start a new server next to the old
one: only one server may use the database (advisory lock), so the new one would refuse to start. `deploy.sh`
updates only the `cadenza` service (`--no-deps`): on a fresh VM bring the stack up once with `docker compose up -d`
so Caddy is running, before using `deploy.sh` for version deploys. The web app deploys after the API
(`pages/build.sh`, then `wrangler pages deploy`); the API goes first because the web app gets its API address from
`/config.js`, and web and API are kept compatible across one release.

## Rollback

Run **Deploy to hosted** by hand with the previously deployed release tag (or on the VM, `./deploy.sh <previous-tag>`
and then rebuild and deploy the web app at that tag). The workflow deploys the API first and then the web app at
the same tag.

**Do not assume migrations only add.** Migration 0020 moves account email addresses out of `email` into
`pending_email`, so a previous release that reads `email` would see accounts without addresses. Before rolling
back, confirm the previous release can run on the migrated schema (its release notes and migrations) or restore
the database backup taken before the deploy; when in doubt, restore the pre-deployment backup.

## Restore drill (monthly)

1. Take a backup inside the running container and copy the archive out of the compose project's volume (Compose
   prefixes the volume name, e.g. `hosted_cadenza-data`, so `-v cadenza-data` does not name it):
   ```sh
   docker compose exec cadenza /cadenza-server backup /data/drill.tar.gz
   docker compose cp cadenza:/data/drill.tar.gz ./drill.tar.gz
   ```
2. Create a **new, empty scratch database** (never production or a second schema in it) and restore from the copied
   file with the same image and only scratch settings (clear `CADENZA_*` from the environment; pass an explicit
   scratch `CADENZA_DATABASE` and data dir):
   ```sh
   docker run --rm -v "$PWD/drill.tar.gz:/drill.tar.gz:ro" \
     -e CADENZA_DATABASE='<scratch url>' -e CADENZA_DATA_DIR=/tmp/cadenza-drill \
     ghcr.io/mutex-solutions/cadenza:<tag> restore /drill.tar.gz
   ```
3. Restore the R2 snapshot matching that backup into a **separate scratch bucket** — never point the scratch server
   at the production R2 bucket, because a scratch server runs the sweep and can delete objects. Start a separate
   server on another port with a clean environment pointed only at the scratch database and scratch bucket, with
   outbound integrations isolated (no SMTP, `CADENZA_PUSH_RELAY=off`, no Expo/FCM credentials, outbound network
   blocked from share hosts), open a few artifacts and **check their attachments actually open** (download a file
   and view an image), not just that the library lists them. Then drop the scratch database and bucket and delete
   the drill file (it holds secrets).

R2 files are not in the database backups, and they are not immortal: deleted artifacts are purged 7 days after
deletion (archived artifacts after the owner's 30/90-day retention) and files no account holds are deleted from the
bucket. Keep bucket versioning or replication **at least as long as the database backup retention**, and restore
the bucket version that matches the backup date into the scratch bucket for drills. `rclone sync` mirrors
deletions; keep versions or dated copies ([backups](../../docs/backups.md)). See the launch checklist in
[deploy/hosted/README.md](../../deploy/hosted/README.md).

## Status page and support

- Post on `status.mutex.solutions` when users notice: an outage over 5 minutes, failing uploads, slow pages. Say
  what is affected, not the cause; update when it's fixed.
- Support mail goes to `support@mutex.solutions`. We never open anyone's content to answer a question; only a
  report's snapshot is visible to whoever handles that report.
