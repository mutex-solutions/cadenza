# Deploying hosted

The hosted service is two parts released from one tag: the **web app** on Cloudflare Pages, which this
repository deploys, and the **API** on Kubernetes, which a separate infrastructure repository deploys from the
image this repository publishes. The shape, the settings, the GitHub environment and what the manifests must
respect are in [deploy/hosted](../../deploy/hosted/README.md).

## From a release to production

1. A `v*` tag runs `.github/workflows/release.yml` (see [RELEASING.md](../../RELEASING.md)). After checking that the
   tag is on `main` and CI passed there, it pushes:
   - `ghcr.io/mutex-solutions/cadenza:<tag>`, the server (API, `/api/mcp`, the script-free pages);
   - `ghcr.io/mutex-solutions/cadenza-web:<tag>`, the web app on its own origin (`web.Dockerfile`).

   Stable `vX.Y.Z` tags also move `latest` on both; prereleases do not. Nothing is pushed for commits on `main`.
   Hosted runs only the first; the web image is for self-hosters who split the two.
2. **API → GHCR → Argo CD.** Argo CD Image Updater, in the cluster, sees the new semver tag of the API image and
   updates the manifests in the infrastructure repository; Argo CD rolls it out. The API is one replica with the
   `Recreate` strategy: the old server stops before the new one starts, because only one server may hold the
   database lock. If the old pod died without closing its database session, the new server waits up to
   `CADENZA_DATABASE_LOCK_WAIT` (3 minutes) for Postgres to end it before it listens; give the pod a startup probe
   that allows about 4 minutes (the [runbook](../hosted/runbook.md#writer-lock-held) has the symptom and the
   manual unlock).
3. **Web app → Pages.** When the Release workflow succeeds for a stable `vX.Y.Z` tag,
   `.github/workflows/deploy-pages.yml` builds that tag's web app, writes the Pages files with
   `cadenza-web pages` (`/config.js` naming `https://cadenza-api.mutex.solutions`, `_headers`, `_redirects`,
   `.well-known`), checks them with `scripts/check-pages.sh` (served once locally by `wrangler pages dev`), and runs
   `wrangler pages deploy` to the project `cadenza`, branch `main`. Prereleases are not deployed on their own.
   Without the secret `CLOUDFLARE_API_TOKEN` and the variable `CLOUDFLARE_ACCOUNT_ID` in the `hosted`
   environment the step is skipped with a notice.

The only production credential in this repository is that Pages-only deploy token, in the `hosted` environment;
the API's secrets live in the infrastructure repository.

## Deploying a tag's web app by hand

Actions → **Deploy web app to Pages** → Run workflow (from `main`) with the tag, or:

```sh
gh workflow run deploy-pages.yml -f tag=v0.2.4
```

It checks that the tag exists and is on `main`, builds that tag's web app, and writes the Pages files with the
code on `main` (so the headers always match the current `cadenza-web`). Use it to deploy a release made before
this workflow existed, to retry a failed deploy, or to roll the web app back.

## Keeping the web app and the API compatible

The two update independently, minutes apart, in either order: Pages deploys as soon as the release is built,
while the API waits for Image Updater and the rollout. For those minutes the new web app talks to the previous API
(or the reverse). The API stays `/v1` and only adds within 0.x ([RELEASING.md](../../RELEASING.md#deprecation-policy)),
so keep each release's web app working against the previous and the next release's API (the usual rule for API
changes: add, then remove a release later).

## Rollback

Pin the API image to the previous release tag in the infrastructure repository (and pause Image Updater for it
until the fix is released), and deploy the previous tag's web app by hand (above) or roll back to the previous
deployment in the Pages dashboard.

**Do not assume migrations only add.** Migration 0020, for example, moves account email addresses out of the
`email` column into `pending_email`; a previous release that reads `email` would see accounts without addresses.
Before rolling back, confirm that the previous release can run on the migrated schema (its release notes and
migrations) or restore the database backup taken before the deploy; when unsure, restore the pre-deployment backup,
which is also what [Upgrading](https://mutex.solutions/docs/cadenza/self-host/upgrading/) requires before going back. See the
[runbook](../hosted/runbook.md#rollback).
