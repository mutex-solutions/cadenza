# Deploying the hosted service

Hosted ([deploy/hosted](../deploy/hosted/README.md)) is deployed by
[.github/workflows/deploy-hosted.yml](../.github/workflows/deploy-hosted.yml): the `api` job runs
`deploy/hosted/deploy.sh <tag>` on the API VM over SSH, then the `web` job builds the web app at that tag with
`deploy/hosted/pages/build.sh` and deploys it to Cloudflare Pages with `wrangler pages deploy`.

## When it runs

- **After a release.** The Release workflow completes successfully for a `v*` tag pushed to this repository. Its
  first job, `verify`, requires the tagged commit to be an ancestor of `main` and to have a successful CI run on
  `main`, so the order is: merge through the queue → CI green on `main` → tag.
- **By hand.** Actions → **Deploy to hosted** → **Run workflow**, with a tag (use the previous tag to roll back).
- Runs are serialized by `concurrency: deploy-hosted` (`cancel-in-progress: false`): only one server may use the
  database at a time, so never run two deploys together.
- Both jobs use the GitHub environment **`hosted`**. Create it under Settings → Environments and add **Required
  reviewers** (and optionally restrict deployment branches to `main`); each deploy then waits for approval. If the
  secrets or variables below are missing, the job logs a notice and skips instead of failing.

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
