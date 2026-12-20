# Running the hosted service (cadenza.mutex.solutions)

> **Not launched yet.** The legal texts are drafts ([docs/hosted/legal](../../docs/hosted/legal/README.md)) and
> the launch checklist below is open. This folder is the deployment shape and runbook, not an announcement that
> the service is available.

Hosted is Public mode run by us (ADR-0011), with the same open-source code as every self-hosted server
(ADR-0014). Only credentials, keys and customer data are private. This folder is how we run it; a
self-hoster who wants the same shape can copy it.

## The shape (ADR-0020, split)

| Part | Runs as | Address |
|---|---|---|
| Web app | Cloudflare Pages project `cadenza` (static files) | `https://cadenza.mutex.solutions` |
| API, `/api/mcp`, `/p/`, `/s/`, `/healthz`, `/metrics` | `ghcr.io/mutex-solutions/cadenza:<tag>` | `https://cadenza-api.mutex.solutions` |
| Database | Postgres (managed, with point-in-time recovery) | private network / TLS |
| Files | Cloudflare R2 (S3-compatible) | signed links, straight to apps and agents |

- Both hostnames share the parent `mutex.solutions`, so browsers treat them as the same site: the sign-in
  cookie stays HttpOnly, Secure and SameSite, and the API accepts browser calls only from the web origin
  (`CADENZA_WEB_URL`, plus any `CADENZA_CORS_ORIGINS`).
- The web app is the same build everywhere; only `/config.js` names the API. On Pages it is written at deploy
  time by `cadenza-web pages`, the same program and settings as the `cadenza-web` image, which self-hosters can
  run instead (below); nothing about the API is baked into the app's code.
- The CLI, phone apps and agents use the API address (`CADENZA_PUBLIC_URL`).
- Passkeys belong to the web app's host: their relying party ID is `cadenza.mutex.solutions` (the host of
  `CADENZA_WEB_URL`), the address people see, and the one the phone apps' `webcredentials:` names. So
  `CADENZA_WEB_URL` must not change after launch (every passkey would stop working), and the web host must serve
  the `.well-known` files (Pages and the web image both do, from the phone app settings below).

## Images, Pages, and where deployment lives

The release workflow (`.github/workflows/release.yml`) builds and pushes two images **on release tags only**
(`v*`), never on pushes to `main`: `ghcr.io/mutex-solutions/cadenza` (the API) and
`ghcr.io/mutex-solutions/cadenza-web` (the web app alone, for self-hosters who split the two). Each gets the
release tag (`v0.2.5`); stable `vX.Y.Z` tags also move `latest`, prereleases do not. Both are `linux/amd64` for now.

The hosted **web app** is deployed to Cloudflare Pages by this repository (`.github/workflows/deploy-pages.yml`,
[below](#the-web-app-on-cloudflare-pages)). The hosted **API** runs on a Kubernetes cluster deployed by Argo CD
from a **separate infrastructure repository**; this repository holds no Kubernetes manifests and no deploy scripts
for it. Argo CD Image Updater follows the API image's semver release tags. What those manifests must respect:

- **One API replica, never overlapping.** Live updates are put in order inside the server process, so only one
  server may use the database. The server holds a Postgres advisory lock while it runs; a second one refuses to
  start. Use `replicas: 1` and the `Recreate` strategy (stop the old pod, then start the new one): a few seconds of
  downtime, and the apps reconnect and catch up on their own. No blue-green, canary or rolling overlap.
- **The API needs a writable `/data`** (an `emptyDir` is enough with Postgres and R2: it holds the console key).
  It listens on `:8080`, runs as user 65532, and answers `/healthz` for probes.
- **A restart may wait for the database lock.** When the previous pod died without closing its Postgres session
  (a NAT or load balancer in between can hide that from Postgres), the new server logs who holds the lock and
  waits up to `CADENZA_DATABASE_LOCK_WAIT` (3 minutes) for Postgres to end that session, before it listens. Give
  the API a startup probe that allows about 4 minutes, so it is not restarted while waiting
  ([runbook](../../docs/hosted/runbook.md#writer-lock-held)).
- **Live updates are long-lived responses** (server-sent events): the ingress in front of the API must not buffer
  them and must allow idle connections of several minutes.
- **The web image** (a self-hosted split; hosted uses Pages) listens on `:8080`, runs as user 65532 with no
  capabilities, writes nothing (a read-only root file system works), and answers `/healthz` for probes. Any number
  of replicas.
- **Keep versions compatible one release apart.** The web app and the API update independently; the web app at
  release N must work against the API at N-1 and N+1 for the minutes between the two rollouts.

To try the whole shape on one machine first, with the same two images, use [deploy/local-hosted](../local-hosted/README.md).

### The web app on Cloudflare Pages

After the Release workflow succeeds for a **stable** `vX.Y.Z` tag, `.github/workflows/deploy-pages.yml` builds that
tag's web app, writes the Pages directory with `cadenza-web pages <build> <out>` (the settings below), checks it
and serves it once locally with `wrangler pages dev` (`scripts/check-pages.sh`), then runs
`wrangler pages deploy` to the project `cadenza`, branch `main` (the production branch, so the custom domain
`cadenza.mutex.solutions` serves it). Prereleases are not deployed on their own: their API image is not rolled
out, so their web app could call an API that lacks what it needs. Any release tag can be deployed by hand: Actions
→ **Deploy web app to Pages** → Run workflow, with the tag (`gh workflow run deploy-pages.yml -f tag=v0.2.4`);
that is also the rollback.

The directory has exactly what the `cadenza-web` image serves, written by the same code: `/config.js` with the
API's address; `_headers` with the same Content-Security-Policy and security headers, hashed assets cached for a
year and everything else (`index.html`, `/config.js`, `sw.js`) revalidated, Pages' default
`Access-Control-Allow-Origin: *` removed; `_redirects` sending `/p/`, `/s/`, `/invites/` and `/invite/` to the API
host with `302`; the `.well-known` files as `application/json`; `/healthz`. There is no top-level `404.html`, so
Pages falls back to `index.html` for app routes; a missing file under `/assets/` is a `404`. CI
(`Web app for Pages builds and serves`) checks the same on every web or server change.

It runs in the GitHub environment **`hosted`** of this repository, which the infrastructure repository creates.
Its deployment branch policy allows only `main`, so the deploy never runs from the tag push itself: the
automatic deploy is a `workflow_run` (which runs on `main`) and the by-hand one is dispatched from `main`.

| Name | Kind | Value |
|---|---|---|
| `CLOUDFLARE_API_TOKEN` | environment secret | The `pages-deploy-cadenza` token: **Pages Write** only, on this account. |
| `CLOUDFLARE_ACCOUNT_ID` | environment variable | The Cloudflare account id (`vars.CLOUDFLARE_ACCOUNT_ID`; not a secret). |
| `CADENZA_TURNSTILE_SITE_KEY` | variable, optional | The API's Turnstile site key (public), so the Pages security policy allows Turnstile. Unset when the API doesn't use it. |
| `CADENZA_WEB_SOURCES` | variable, optional | `on` when the API has `CADENZA_WEB_SOURCES=on`, so the Pages security policy lets the app reach the other servers it adds. |
| `CADENZA_API_URL`, `CADENZA_FILES_URL`, `CADENZA_ANDROID_APP_ID`, `CADENZA_APPLE_APP_ID`, `CADENZA_ANDROID_CERT_SHA256` | variables, optional | Override hosted's values, set in the workflow: `https://cadenza-api.mutex.solutions`, the R2 endpoint `https://162c7048d981edcb11e3efdd137fbd25.r2.cloudflarestorage.com`, `dev.cadenza.app`, `X7PS9SMPS6.dev.cadenza.app`, and the Android upload key's fingerprint. They are the API's values too (the infrastructure repository's ConfigMap `cadenza-phone-apps`): change both together, for example when the Play app signing key's fingerprint is added. |

Without the token or the account id the deploy is skipped with a notice; the release itself never fails on it. The Pages
project `cadenza` (direct upload, production branch `main`, custom domain `cadenza.mutex.solutions`) is created by
the infrastructure repository, and DNS for `cadenza.mutex.solutions` points at Pages, not the cluster.

To build the same directory by hand:

```sh
(cd client && pnpm install --frozen-lockfile && pnpm --filter @cadenza/web build)
CADENZA_API_URL=https://cadenza-api.mutex.solutions CADENZA_FILES_URL=<R2 endpoint> \
  go run ./cmd/cadenza-web pages client/apps/web/dist /tmp/pages
CADENZA_API_URL=https://cadenza-api.mutex.solutions sh scripts/check-pages.sh /tmp/pages
```

### The web image's settings

`cadenza-web pages` reads the same settings, except `CADENZA_ADDR`.

| Variable | Required | What it does |
|---|---|---|
| `CADENZA_API_URL` | yes | The API's origin (`https://…`, no path). Written into `/config.js` for the app, added to the page's security policy, and where `/p/`, `/s/`, `/invites/` and `/invite/` on the web host are redirected (those pages, and their takedowns, live on the API host). The container refuses to start without a valid origin. |
| `CADENZA_FILES_URL` | with R2 | Origins the app loads files from (the R2 endpoint), comma-separated; `https://*.<host>` covers virtual-host style buckets. Added to the security policy's `img-src`, `media-src` and `connect-src`. |
| `CADENZA_ANDROID_APP_ID`, `CADENZA_ANDROID_CERT_SHA256`, `CADENZA_APPLE_APP_ID` | for the phone apps | The same values as the API's: the web host serves `/.well-known/assetlinks.json` and `/.well-known/apple-app-site-association`, so links on `cadenza.mutex.solutions` open the apps. |
| `CADENZA_TURNSTILE_SITE_KEY` | with Turnstile | The API's Turnstile site key: allows Turnstile's script and frame (`https://challenges.cloudflare.com`) in the page's security policy. Leave it unset when the API doesn't use Turnstile. |
| `CADENZA_WEB_SOURCES` | with web sources | `on` when the API has `CADENZA_WEB_SOURCES=on`: allows `https:` (and `http://localhost`, `http://127.0.0.1`) in the page's security policy, so Add a server can reach other servers. |
| `CADENZA_ADDR` | no | Where to listen; default `:8080`. |

It sends the same security headers as the server sends with its built-in web app (Content-Security-Policy,
`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, HSTS), caches hashed assets for a year and
revalidates `index.html`, `/config.js` and the service worker on every load. Pages serves the same.

Behind Cloudflare (Pages on a custom domain, or the image behind the proxy), the zone's **Browser Cache TTL**
replaces any shorter `Cache-Control` on files it caches by extension, `.js` included: with the default 4 hours,
browsers keep an old `/config.js`, and so the old API address, for up to 4 hours after it changes. Set the zone's
Browser Cache TTL to **Respect existing headers**, or add a Cache Rule for the web host's `/config.js` with
**Browser TTL: Respect origin**. Check with `curl -sI https://<web host>/config.js`: it must say
`cache-control: no-cache`, not `max-age=14400`.

### The API image's settings

[`cadenza.env.example`](cadenza.env.example) lists the hosted API's environment, with every value that must come
from the secrets store marked `CHANGE`; [the configuration reference](../../docs/reference/configuration.md) has
every variable. The ones the split shape depends on: `CADENZA_PUBLIC_URL` (the API's address),
`CADENZA_WEB_URL` (the web app's), `CADENZA_MODE=public`, `CADENZA_DATABASE`, the `CADENZA_S3_*` settings for
R2, `CADENZA_SMTP_URL` and `CADENZA_SMTP_FROM`, `CADENZA_OWNER_EMAIL` (the owner's address), `CADENZA_SIGNUP`
(`invite` until launch, then `open`), `CADENZA_METRICS_TOKEN`, `CADENZA_TRUSTED_PROXIES` (the ingress)
and the legal links.

**Cloudflare Turnstile (optional).** Set `CADENZA_TURNSTILE_SITE_KEY` (public: the ConfigMap) and
`CADENZA_TURNSTILE_SECRET` (secret: `infra-k8s/cadenza`) on the API, and the same site key on the web app
(`CADENZA_TURNSTILE_SITE_KEY` for `cadenza-web` or the Pages build, so its security policy allows Turnstile's
script and frame; the app reads the key itself from `/api/v1/version`). The widget's allowed hostnames must include the
web app's host (`cadenza.mutex.solutions`) and the API's (`cadenza-api.mutex.solutions`, for the script-free invite
page); those two are the only widget hosts Cadenza accepts: another web origin (for example one added with
`CADENZA_CORS_ORIGINS`) can't use the check. With both keys, the web app's public forms need Turnstile's check: asking for a sign-in code, owner setup (Local mode),
reporting content and accepting an invite. Signed-in calls, agents, the CLI, MCP and the phone app never do; the
phone app's code requests get stricter limits instead (App Attest and Play Integrity are the planned follow-up). If
Cloudflare can't be reached those forms are refused with "try again in a minute" (fail closed). Local mode ignores it.

## Files here

| File | What it is |
|---|---|
| `cadenza.env.example` | The hosted API's environment, for the infrastructure repository to set. |
| `monitoring/` | Prometheus scrape config, alert rules, blackbox probes, an Alertmanager example. |

The on-call runbook is [docs/hosted/runbook.md](../../docs/hosted/runbook.md); the legal drafts are in
[docs/hosted/legal/](../../docs/hosted/legal/). How a release reaches production is in
[docs/maintainers/deploying-hosted.md](../../docs/maintainers/deploying-hosted.md).

## If the API ever needs several instances

Event ordering has to move into the database first (a high-water mark from `pg_current_xact_id` bounded by
`pg_snapshot_xmin`, plus LISTEN/NOTIFY to wake streams on every instance). That is a code change, not a deploy
setting.

## Launch, step by step

1. **DNS and TLS.** `cadenza-api.mutex.solutions` → the cluster's ingress, with a certificate;
   `cadenza.mutex.solutions` → the Pages project `cadenza` (its custom domain; Pages issues the certificate).
2. **Postgres.** Create the `cadenza` database and user; note the URL with `sslmode=require`. Turn on daily
   backups and point-in-time recovery.
3. **R2.** Create the `cadenza` bucket and an API token limited to it. Add a CORS rule:
   origins `https://cadenza.mutex.solutions`; methods `GET, PUT, HEAD`; headers `content-type,
   x-amz-checksum-sha256, x-amz-meta-upload-id`; expose `ETag`; max age 3600.
4. **Secrets and settings.** Put the API's environment (`cadenza.env.example`) into the infrastructure repository
   and its secrets store, and the `hosted` environment's secrets and variables (above) into this repository.
5. **Deploy** a release tag: the API through Argo CD (Image Updater picks up the newest semver tag), the web app
   with **Deploy web app to Pages** for that tag.
6. **First account.** Set `CADENZA_OWNER_EMAIL` to the owner's address before the first start (it needs
   `CADENZA_SMTP_URL`) and confirm Public mode (`CADENZA_MODE=public` locks it). There is no setup step and no setup
   token: the server works from the start, shows the normal sign-in page and stays invite-only. Its log says
   `the owner address becomes the owner when it first signs in` with that address. Whenever the owner is ready, open
   `https://cadenza.mutex.solutions`, accept the terms (the box shows while there is no owner) and enter the address.
   The email has a 6-digit code and a link. Type the code on the page that asked (or open the link in that same
   browser) within 10 minutes. That first sign-in makes the owner, with no password. Then add a passkey for a faster
   sign-in, or choose **Not now**. The owner can always sign in again with a code emailed to the address. Any other
   address gets the same answer and no email, so the page never says which address is the owner's. The code works
   once, only with the page that asked, and five wrong codes end it. Ten wrong codes for the address lock codes (not
   the link) for an hour, then a day. The phone app's first sign-in sends the owner to the browser when the server
   has terms. A reset database needs nobody to act: the next sign-in of the address makes the owner again. Once the
   owner exists, the variable has no effect.
7. **Monitoring.** Put `monitoring/` on the monitoring host with the metrics token in
   `/etc/prometheus/cadenza-metrics-token`; route Alertmanager to the pager. Point the status page's checks at
   `https://cadenza-api.mutex.solutions/healthz` and `https://cadenza.mutex.solutions/`.
8. **Legal.** Publish the reviewed terms, privacy policy and takedown policy; set `CADENZA_TERMS_URL`,
   `CADENZA_TERMS_VERSION`, `CADENZA_PRIVACY_URL`; register the designated DMCA agent.
9. Walk the launch checklist below, then open sign-ups: set `CADENZA_SIGNUP=open` and restart. Anyone can then make
   an account: the sign-in page says "Sign in or create an account", any address that asks gets a code (the answer
   is the same whether or not it has an account), and the account is made only once the code or the link is used,
   with the terms accepted on that page. New accounts get the default quotas below; Turnstile, the code limits and
   the lockouts apply as for any sign-in, and invites keep working. `/api/v1/version` says `"signup": "open"`. To close
   sign-ups again, set it back to `invite`: codes already sent for new addresses then stop working. Admins see the
   server's health (email, storage, push, Turnstile), the sign-up mode and the default quotas in the web app's
   admin area (`GET /api/v1/admin/status`).

## Quotas for hosted accounts

Quotas are open code. Only **artifacts** and **stored file megabytes** have configurable quotas in this release;
set them as server defaults with `CADENZA_QUOTA_ARTIFACTS` and `CADENZA_QUOTA_MB` (`0` = no limit), and override
one account with `POST /api/v1/accounts/{id}/quota` (`{"max_artifacts":N,"max_bytes":N}`; both `0` clears the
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
  with a link to the counter-notice form. Public pages (`/p/`, `/s/`) are served by the API host; the web host
  redirects those paths to the API, so the `451` applies to links on either host.
- **Rate limits** on every call that needs no sign-in, and quotas per account (above).
- **Repeat infringers:** look up earlier reports for the same account in `GET /api/v1/reports` before deciding;
  account suspension exists today (Settings → Accounts); permanent account deletion is not implemented yet.

## What the infra teammate must provide

- **Cloudflare:** the account, DNS for `mutex.solutions`, R2, and the Pages project `cadenza` with its custom
  domain and a Pages-only deploy token (the `hosted` environment above).
- **Cluster:** the Kubernetes cluster, Argo CD with Image Updater, and the infrastructure repository holding the
  manifests (API: 1–2 vCPU, 2 GB RAM, one replica), in the chosen data location.
- **Postgres:** managed (or self-run in the cluster) Postgres 18 with daily backups, point-in-time recovery and a
  tested restore; the connection URL.
- **R2:** the bucket, a scoped access key and secret, the account endpoint, and the CORS rule above.
- **Email:** an SMTP or email-API provider with SPF/DKIM/DMARC for `mutex.solutions`, set as `CADENZA_SMTP_URL`
  and `CADENZA_SMTP_FROM` (needed for email sign-in codes, email verification and invites; Alertmanager can reuse
  it).
- **Monitoring and on-call:** a Prometheus (or compatible, e.g. Grafana Cloud) that scrapes over HTTPS, a blackbox
  exporter, Alertmanager routed to a pager (PagerDuty, Opsgenie, Grafana OnCall, ntfy…), and an on-call rota.
- **Status page:** a provider (Instatus, Better Stack, Uptime Kuma…) at `status.mutex.solutions`, checking the two
  URLs above.
- **Support:** a support mailbox (`support@mutex.solutions`) and who answers it.
- **Takedown:** a designated DMCA agent registered with the US Copyright Office, and an abuse mailbox.
- **Secrets:** a secrets store for the database URL, R2 keys, metrics token and push credentials (Vault, SOPS or
  sealed secrets in the infra repo). Never in this repository.
- **Push (optional at launch):** the Expo access token / Firebase service account, and APNs via the push relay.

## Launch checklist

- [ ] `CADENZA_OWNER_EMAIL` was set before the first start, the API's log shows no `cz_setup_` token, and the
      owner account was made by that address's first sign-in with the emailed code or link, without a password.
- [ ] `https://cadenza-api.mutex.solutions/healthz` answers `200` with every part `ok`.
- [ ] The web app signs in; the cookie is set by the API host and sent on API calls from the web host.
- [ ] A call from another origin gets no `Access-Control-Allow-Origin` (CORS refuses it).
- [ ] Uploads and file views work from the web app (R2 CORS) and from the CLI.
- [ ] `/metrics` answers with the token and `401` without it; Prometheus shows targets up; a test alert reaches the
      pager.
- [ ] Deploying the next tag and back again (rollback) both end healthy; a second API server refuses to start.
- [ ] A backup restored into a scratch database (restore drill in the runbook).
- [ ] Terms, privacy policy, DPA and takedown policy reviewed by a lawyer and published; sign-up records the terms
      version.
- [ ] A test report at `/report` reaches the on-call queue; disabling it makes the page answer `451`; a counter
      notice is accepted.
- [ ] Status page live; support mailbox answered; TRADEMARK.md published.
- [ ] Quotas set for hosted accounts.
- [ ] Threat model reviewed again, external security review done (threat model, H1).
