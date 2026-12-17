# Deploying hosted

This repository publishes the hosted service's two images and nothing else; production is deployed from a
separate infrastructure repository. The shape, the images' settings and what the manifests must respect are in
[deploy/hosted](../../deploy/hosted/README.md).

## From a release to production

1. A `v*` tag runs `.github/workflows/release.yml` (see [RELEASING.md](../../RELEASING.md)). After checking that the
   tag is on `main` and CI passed there, it pushes:
   - `ghcr.io/mutex-solutions/cadenza:<tag>`, the server (API, `/mcp`, the script-free pages);
   - `ghcr.io/mutex-solutions/cadenza-web:<tag>`, the web app on its own origin (`web.Dockerfile`).

   Stable `vX.Y.Z` tags also move `latest` on both; prereleases do not. Nothing is pushed for commits on `main`.
2. Argo CD Image Updater, in the cluster, sees the new semver tag of each image and updates the manifests in the
   infrastructure repository; Argo CD rolls them out. The API is one replica with the `Recreate` strategy: the old
   server stops before the new one starts, because only one server may hold the database lock.
3. The web image reads `CADENZA_API_URL` when it starts, so the same image works against any API; there is no
   per-environment web build.

No secret for production lives in this repository or its GitHub environments.

## Keeping the two images compatible

The images update independently, minutes apart, in either order. Keep each release's web app working against the
previous and the next release's API (the usual rule for API changes: add, then remove a release later).

## Rollback

Pin both images to the previous release tag in the infrastructure repository (and pause Image Updater for them
until the fix is released).

**Do not assume migrations only add.** Migration 0020, for example, moves account email addresses out of the
`email` column into `pending_email`; a previous release that reads `email` would see accounts without addresses.
Before rolling back, confirm that the previous release can run on the migrated schema (its release notes and
migrations) or restore the database backup taken before the deploy; when unsure, restore the pre-deployment backup,
which is also what [Upgrading](https://mutex.solutions/docs/cadenza/self-host/upgrading/) requires before going back. See the
[runbook](../hosted/runbook.md#rollback).
