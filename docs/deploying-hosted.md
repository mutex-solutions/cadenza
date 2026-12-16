# Deploying the hosted service

Hosted ([deploy/hosted](../deploy/hosted/README.md)) is deployed by
[.github/workflows/deploy-hosted.yml](../.github/workflows/deploy-hosted.yml): the `preflight` job checks the
configuration and tag, the `api` job runs `deploy/hosted/deploy.sh <tag>` on the API VM over SSH, then the `web`
job builds the web app at that tag with `deploy/hosted/pages/build.sh` and deploys it to Cloudflare Pages with
`wrangler pages deploy`.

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
| `HOSTED_DEPLOY_DIR` | Absolute path to the copied `deploy/hosted` folder on the API VM (it holds `cadenza.env`, `compose.yml` and `Caddyfile`). Required when the SSH secrets are set. |
| `CADENZA_API_URL` | API address written into `/config.js` and the CSP, e.g. `https://cadenza-api.mutex.solutions`. |
| `CADENZA_FILES_URL` | R2 endpoint written into the CSP, e.g. `https://<account>.r2.cloudflarestorage.com` (no trailing slash). |

`deploy.sh` pulls `ghcr.io/mutex-solutions/cadenza:<tag>`, stops the old server, starts the new one and waits for
`/healthz`. It needs Docker and a filled `cadenza.env` in `HOSTED_DEPLOY_DIR`. The image is `linux/amd64`.

## Rollback

Run **Deploy to hosted** by hand with the previous tag (for example `v0.2.3` while `v0.2.4` is live). It deploys
that tag's API first and then that tag's web app, using the same preflight and ordering, so both components return
to the same version. The web app on Cloudflare Pages also keeps its earlier deployments in the Pages dashboard if
only the static site needs rolling back. Before rolling back a release whose notes say it changed existing data
rather than only adding migrations, restore the database backup taken before the deploy instead; otherwise the
previous release runs on the newer schema (migrations only add). See the
[runbook](hosted/runbook.md#rollback).
