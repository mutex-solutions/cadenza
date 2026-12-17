# Deploying the hosted service

Hosted ([deploy/hosted](../../deploy/hosted/README.md)) is deployed by
[.github/workflows/deploy-hosted.yml](../../.github/workflows/deploy-hosted.yml): the `preflight` job checks the
configuration and tag, the `api` job runs `deploy/hosted/deploy.sh <tag>` on the API VM over SSH, then the `web`
job builds the web app at that tag with `deploy/hosted/pages/build.sh` and deploys it to Cloudflare Pages with
`wrangler pages deploy`. The same build puts the docs site (`docs-site/`, built from `docs/`) in the output's
`docs/` folder, so the docs at <https://cadenza.mutex.solutions/docs> always match the deployed tag.

**Order: API first, then the web app.** `preflight` runs before either job, so a missing secret or variable stops
both and they never deploy mismatched versions. The API goes first because the web build gets its API address
from `/config.js` and compatibility is kept across one release: the previous web app keeps working against the new
API while the `web` job runs. `deploy.sh` stops the old API process before starting the new one (only one server
may use the database), so there are a few seconds of downtime.

## When it runs

- **After a release.** The Release workflow completes successfully for a `v*` tag pushed to this repository. Its
  first job, `verify`, requires the tagged commit to be an ancestor of `main` and to have a successful CI run on
  `main`, so the order is: merge through the queue → CI green on `main` → tag.
- **By hand.** Actions → **Deploy to hosted** → **Run workflow**, with a tag (use the previous tag to roll back).
  The same preflight checks apply.
- Runs are serialized by `concurrency: deploy-hosted` (`cancel-in-progress: false`): only one server may use the
  database at a time, so never run two deploys together.
- All three jobs use the GitHub environment **`hosted`**. Create it under Settings → Environments and add **Required
  reviewers** (and optionally restrict deployment branches to `main`); the jobs then wait for approval.
- **Preflight.** Before anything deploys, `preflight` requires every secret and variable below to be present and
  checks that the tag is a safe `v*` tag that exists in this repository (including the tag carried by a
  `workflow_run`). If any check fails the workflow stops with an error and neither the API nor the web app
  deploys; there are no notice-only skips, so the two jobs can never deploy mismatched versions. Manual runs with
  **Run workflow** use the same checks.

## Secrets and variables

Set the secrets under the `hosted` environment (or repository secrets).

| Secret | Value |
|---|---|
| `HOSTED_SSH_KEY` | Private SSH key for the deploy user on the API VM (no passphrase). |
| `HOSTED_SSH_HOST` | Hostname or IP address of the API VM. |
| `HOSTED_SSH_USER` | SSH user that can run `docker compose` in `deploy/hosted` on the VM. |
| `HOSTED_SSH_KNOWN_HOSTS` | The VM's pinned host public key line, e.g. from the provider console or `ssh-keyscan -t ed25519 <host>` (`[host]:22 ssh-ed25519 AAAA…`). Written to `known_hosts`; never fetched at deploy time. |
| `CLOUDFLARE_API_TOKEN` | Cloudflare API token with the **Cloudflare Pages: Edit** permission. |
| `CLOUDFLARE_ACCOUNT_ID` | Cloudflare account ID. |

Set the variables as repository (or environment) variables.

| Variable | Value |
|---|---|
| `HOSTED_DEPLOY_DIR` | Absolute path to the copied `deploy/hosted` folder on the API VM (it holds `cadenza.env`, `compose.yml`, `Caddyfile` and, if Postgres runs on the VM, `compose.db.yml`). Required when the SSH secrets are set. |
| `CADENZA_API_URL` | API address written into `/config.js` and the CSP, e.g. `https://cadenza-api.mutex.solutions`. |
| `CADENZA_FILES_URL` | R2 endpoint written into the CSP, e.g. `https://<account>.r2.cloudflarestorage.com` (no trailing slash). |

`deploy.sh` pulls `ghcr.io/mutex-solutions/cadenza:<tag>`, stops the old server, starts the new one and waits for
`/healthz`. It needs Docker and a filled `cadenza.env` in `HOSTED_DEPLOY_DIR`. The image is `linux/amd64`.

**First-time bootstrap:** `deploy.sh` starts only the `cadenza` service (`docker compose up -d --no-deps
cadenza`), so it does not start Caddy on a fresh VM. Bring the stack up once with `docker compose up -d` in
`HOSTED_DEPLOY_DIR` (which starts Caddy and an initial API container) before using `deploy.sh` for version
deploys; see [deploy/hosted/README.md](../../deploy/hosted/README.md#launch-step-by-step). Ensure `cadenza.env` sets
`CADENZA_MODE=public` — it locks Public mode; without it a fresh database on this public URL still starts Public,
but the mode is not locked. Managed Postgres needs no `POSTGRES_PASSWORD`. To run Postgres on the same VM instead,
use the optional `compose.db.yml` layer, which requires `POSTGRES_PASSWORD`:
`POSTGRES_PASSWORD=... docker compose -f compose.yml -f compose.db.yml --profile db up -d`.
`cadenza.env.example` also sets `CADENZA_TRUSTED_PROXIES` to Caddy's fixed address (`172.30.0.2/32`); keep it in
step with `compose.yml` so rate limits and the security log see real clients.

## Rollback

Run **Deploy to hosted** by hand with the previously deployed release tag (`<previous-tag>` — it must be a real
tag in this repository, because preflight rejects unknown tags). It deploys that tag's API first and then that
tag's web app, using the same preflight and ordering, so both components return to the same version. The web app
on Cloudflare Pages also keeps its earlier deployments in the Pages dashboard if only the static site needs
rolling back.

**Do not assume migrations only add.** Migration 0020, for example, moves account email addresses out of the
`email` column into `pending_email`; a previous release that reads `email` would see accounts without addresses.
Before rolling back, confirm that the previous release can run on the migrated schema (its release notes and
migrations) or restore the database backup taken before the deploy; when unsure, restore the pre-deployment backup,
which is also what [Upgrading](../self-host/upgrading.md) requires before going back. See the
[runbook](../hosted/runbook.md#rollback).
