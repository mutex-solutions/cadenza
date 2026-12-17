# Running the hosted service (cadenza.mutex.solutions)

> **Not launched yet.** The legal texts are drafts ([docs/hosted/legal](../../docs/hosted/legal/README.md)) and
> the launch checklist below is open. This folder is the deployment shape and runbook, not an announcement that
> the service is available.

Hosted is Public mode run by us (ADR-0011), with the same open-source code as every self-hosted server
(ADR-0014). Only credentials, keys and customer data are private. This folder is how we run it; a
self-hoster who wants the same shape can copy it.

## The shape (ADR-0020, split)

| Part | Where | Address |
|---|---|---|
| Web app | Cloudflare Pages, static, at the edge | `https://cadenza.mutex.solutions` |
| API, `/mcp`, `/healthz`, `/metrics` | one server process on one VM (or one Fly machine) | `https://cadenza-api.mutex.solutions` |
| Database | Postgres (managed, with point-in-time recovery) | private network / TLS |
| Files | Cloudflare R2 (S3-compatible) | signed links, straight to apps and agents |

- Both hostnames share the parent `mutex.solutions`, so browsers treat them as the same site: the sign-in
  cookie stays HttpOnly, Secure and SameSite, and the API accepts browser calls only from the web origin
  (`CADENZA_WEB_URL`, plus any `CADENZA_CORS_ORIGINS`).
- The web build is the same everywhere. It reads its API address from `/config.js` when it starts;
  `pages/build.sh` writes that file for Pages.
- The CLI, phone apps and agents use the API address (`CADENZA_PUBLIC_URL`).

## Files here

| File | What it is |
|---|---|
| `compose.yml`, `Caddyfile`, `cadenza.env.example` | The API on a VM: the server, Caddy for TLS, optional Postgres (`compose.db.yml`, `--profile db`). |
| `deploy.sh` | Deploys a version: stops the old server, starts the new one, waits for `/healthz`. |
| `fly.toml` | The same API on Fly.io instead of a VM. |
| `pages/build.sh`, `pages/_headers` | Builds the web app for Pages with its API address and security headers. |
| `monitoring/` | Prometheus scrape config, alert rules, blackbox probes, an Alertmanager example. |

The on-call runbook is [docs/hosted/runbook.md](../../docs/hosted/runbook.md); the legal drafts are in
[docs/hosted/legal/](../../docs/hosted/legal/). To try the whole shape on one machine first, use
[deploy/local-hosted](../local-hosted/README.md).

Deploys can run from CI after a successful release or by hand with a tag: see
[docs/maintainers/deploying-hosted.md](../../docs/maintainers/deploying-hosted.md) for the workflow and the secrets and variables it needs.

## One server per database: deploys stop the old one first

Live updates are put in order inside the server process, so only one server may use the database. The server
holds a Postgres advisory lock while it runs (PR #32); a second one refuses to start. So:

- **Stop the old process, then start the new one.** `deploy.sh` does exactly that. A few seconds of downtime; the
  apps reconnect and catch up on their own.
- No blue-green, canary or overlapping rolling deploys; never run two API machines. On Fly, keep one machine and
  the `rolling` strategy in `fly.toml`.
- `cadenza-server backup` is safe while the server runs; `restore` and `owner reset-password` need it stopped.

If the service ever needs several API instances, event ordering has to move into the database first (a
high-water mark from `pg_current_xact_id` bounded by `pg_snapshot_xmin`, plus LISTEN/NOTIFY to wake streams
on every instance). That is a code change, not a deploy setting.

## Launch, step by step

1. **DNS and TLS.** `cadenza-api.mutex.solutions` → the API VM (A/AAAA, "DNS only", or proxied with Full (strict)
   TLS). `cadenza.mutex.solutions` → the Pages project (custom domain).
2. **Postgres.** Create the `cadenza` database and user; note the URL with `sslmode=require`. Turn on daily
   backups and point-in-time recovery. To run Postgres on the same VM instead, use the optional `compose.db.yml`
   layer (it requires `POSTGRES_PASSWORD`; see its header and `cadenza.env.example`).
3. **R2.** Create the `cadenza` bucket and an API token limited to it. Add a CORS rule:
   origins `https://cadenza.mutex.solutions`; methods `GET, PUT, HEAD`; headers `content-type,
   x-amz-checksum-sha256, x-amz-meta-upload-id`; expose `ETag`; max age 3600.
4. **API VM.** Install Docker. Copy this folder, `cp cadenza.env.example cadenza.env`, fill every `CHANGE`,
   `chmod 600 cadenza.env` (the example sets `CADENZA_MODE=public`; keep it). `cadenza.env.example` sets
   `CADENZA_TRUSTED_PROXIES` to Caddy's fixed address on the compose network (`172.30.0.2/32`); keep it in
   step with `compose.yml` so rate limits and the security log see real clients instead of Caddy. Managed
   Postgres needs no `POSTGRES_PASSWORD`. To run Postgres on the same VM instead, use the optional
   `compose.db.yml` layer (`POSTGRES_PASSWORD=... docker compose -f compose.yml -f compose.db.yml --profile db up -d`);
   it requires `POSTGRES_PASSWORD`, as its header and `cadenza.env.example` say. On a fresh VM, bring the stack
   up once with `docker compose up -d` so **Caddy** (TLS/reverse proxy) and an initial API container start:
   `./deploy.sh` only restarts `cadenza` with `--no-deps` and does not start Caddy. Then deploy a real release
   tag with `./deploy.sh <tag>`. On Fly.io, also add the app's ingress IPv4 from `fly ips list` to
   `CADENZA_TRUSTED_PROXIES` (see `fly.toml`).
5. **Web app.** `CADENZA_API_URL=https://cadenza-api.mutex.solutions CADENZA_FILES_URL=<R2 endpoint>
   deploy/hosted/pages/build.sh`, then `wrangler pages deploy client/apps/web/dist --project-name cadenza`.
6. **First account.** Read the setup token on the API host (`docker compose logs cadenza | grep -o 'cz_setup_[A-Za-z0-9_-]*'`),
   open `https://cadenza.mutex.solutions`, set up the owner account (paste the token, accept the terms), and
   confirm Public mode (`CADENZA_MODE=public` from `cadenza.env` locks it).
7. **Monitoring.** Put `monitoring/` on the monitoring host with the metrics token in
   `/etc/prometheus/cadenza-metrics-token`; route Alertmanager to the pager. Point the status page's checks at
   `https://cadenza-api.mutex.solutions/healthz` and `https://cadenza.mutex.solutions/`.
8. **Legal.** Publish the reviewed terms, privacy policy and takedown policy; set `CADENZA_TERMS_URL`,
   `CADENZA_TERMS_VERSION`, `CADENZA_PRIVACY_URL`; register the designated DMCA agent.
9. Walk the launch checklist below, then open sign-ups.

## Quotas for hosted accounts

Quotas are open code. Only **artifacts** and **stored file megabytes** have configurable quotas in this release;
set them as server defaults with `CADENZA_QUOTA_ARTIFACTS` and `CADENZA_QUOTA_MB` (`0` = no limit), and override
one account with `POST /v1/accounts/{id}/quota` (`{"max_artifacts":N,"max_bytes":N}`; both `0` clears the
override). Growth limits that are not configurable per account yet (largest single file, public copies, machines)
are shown for reference and are not enforced as account quotas.

| Limit | Hosted target | Self-hosted default |
|---|---|---|
| Storage per account (files, after dedupe) | 2 GB (`CADENZA_QUOTA_MB=2048`) | none |
| Artifacts per account | 10,000 (`CADENZA_QUOTA_ARTIFACTS=10000`) | none |
| Invites per account per day | 20 (`CADENZA_INVITES_PER_DAY=20`) | 20 |
| Reports and counter-notices per address | 5 a minute | 5 a minute (built in) |
| Sign-in and setup attempts per address | 10 a minute | 10 a minute (built in) |
| Share copies to people per account | 60 an hour, 20 invites a day | same (built in) |

## Abuse handling

- **Reports:** anyone reports a page or file at `https://cadenza.mutex.solutions/report`. Each report logs a
  `content reported` warning and raises `cadenza_reports_open`; the `ReportWaiting` alert opens a ticket if one
  waits a day. Decisions, counter-notices and the 10-business-day wait are in the runbook.
- **Takedown:** disabling a report makes its address, and everything under it, answer `451` on the API host,
  with a link to the counter-notice form. Public pages (`/p/`, `/s/`) are served by the API host; if they are
  ever served from the web domain, Pages must send those paths to the API so the `451` applies.
- **Rate limits** on every call that needs no sign-in, and quotas per account (above).
- **Repeat infringers:** look up earlier reports for the same account in `GET /v1/reports` before deciding;
  account suspension exists today (Settings → Accounts); permanent account deletion is not implemented yet.

## What the infra teammate must provide

- **Cloudflare:** the account, a Pages project named `cadenza` with the custom domain, DNS for
  `mutex.solutions`, and an API token for `wrangler pages deploy` (CI secret).
- **API host:** a VM (1–2 vCPU, 2 GB RAM, Docker, SSH for deploys, in the chosen data location) or a Fly.io
  organisation with one machine and a volume.
- **Postgres:** managed (or self-run on the VM) Postgres 18 with daily backups, point-in-time recovery and a
  tested restore; the connection URL.
- **R2:** the bucket, a scoped access key and secret, the account endpoint, and the CORS rule above.
- **Email:** an SMTP or email-API provider with SPF/DKIM/DMARC for `mutex.solutions`, set as `CADENZA_SMTP_URL`
  and `CADENZA_SMTP_FROM` (needed for email sign-in links, email verification and invites; Alertmanager can reuse
  it).
- **Monitoring and on-call:** a Prometheus (or compatible, e.g. Grafana Cloud) that scrapes over HTTPS, a blackbox
  exporter, Alertmanager routed to a pager (PagerDuty, Opsgenie, Grafana OnCall, ntfy…), and an on-call rota.
- **Status page:** a provider (Instatus, Better Stack, Uptime Kuma…) at `status.mutex.solutions`, checking the two
  URLs above.
- **Support:** a support mailbox (`support@mutex.solutions`) and who answers it.
- **Takedown:** a designated DMCA agent registered with the US Copyright Office, and an abuse mailbox.
- **Secrets:** a secrets store for the database URL, R2 keys, metrics token, push credentials and the Cloudflare
  token (1Password, Vault, Fly secrets, or SOPS in the infra repo). Never in this repository. For deploys from CI,
  add the GitHub `hosted` environment secrets and variables listed in
  [docs/maintainers/deploying-hosted.md](../../docs/maintainers/deploying-hosted.md).
- **Push (optional at launch):** the Expo access token / Firebase service account, and APNs via the push relay.

## Launch checklist

- [ ] `https://cadenza-api.mutex.solutions/healthz` answers `200` with every part `ok`.
- [ ] The web app signs in; the cookie is set by the API host and sent on API calls from the web host.
- [ ] A call from another origin gets no `Access-Control-Allow-Origin` (CORS refuses it).
- [ ] Uploads and file views work from the web app (R2 CORS) and from the CLI.
- [ ] `/metrics` answers with the token and `401` without it; Prometheus shows targets up; a test alert reaches the
      pager.
- [ ] `deploy.sh` with the next tag and back again (rollback) both end healthy; a second server refuses to start.
- [ ] A backup restored into a scratch database (restore drill in the runbook).
- [ ] Terms, privacy policy, DPA and takedown policy reviewed by a lawyer and published; sign-up records the terms
      version.
- [ ] A test report at `/report` reaches the on-call queue; disabling it makes the page answer `451`; a counter
      notice is accepted.
- [ ] Status page live; support mailbox answered; TRADEMARK.md published.
- [ ] Quotas set for hosted accounts.
- [ ] Threat model reviewed again, external security review done (threat model, H1).
