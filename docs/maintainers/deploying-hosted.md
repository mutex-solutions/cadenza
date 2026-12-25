# Deploying hosted

The hosted service is one server on Kubernetes at `https://cadenza.mutex.solutions`: the web app, the API and the
public pages on one origin. A separate infrastructure repository deploys it from the image this repository
publishes. The shape, the settings and what the manifests must respect are in
[deploy/hosted](../../deploy/hosted/README.md).

## From a release to production

1. A `v*` tag runs `.github/workflows/release.yml` (see [RELEASING.md](../../RELEASING.md)). After checking that the
   tag is on its release branch and CI passed on that commit, it pushes `ghcr.io/mutex-solutions/cadenza:<tag>` (and
   `cadenza-web:<tag>` for self-hosters who split the two). The newest stable `vX.Y.Z` also moves
   `latest`; prereleases and patches for an older line do not. Nothing is pushed for commits on `main`.
2. **GHCR → Argo CD.** Argo CD Image Updater sees the new semver tag and updates the manifests in the
   infrastructure repository; Argo CD rolls it out. The server is one replica with the `Recreate` strategy: the
   old server stops before the new one starts, because only one server may hold the database lock. If the old pod
   died without closing its database session, the new server waits up to `CADENZA_DATABASE_LOCK_WAIT` (3 minutes)
   for Postgres to end it before it listens; give the pod a startup probe that allows about 4 minutes (the
   [runbook](hosted-runbook.md#writer-lock-held) has the symptom and the manual unlock).

The server's secrets live in the infrastructure repository; this repository holds no production credential for it.

## Rollback

Pin the image to the previous release tag in the infrastructure repository, and pause Image Updater for it until
the fix is released.

**Do not assume migrations only add.** Migration 0020, for example, moves account email addresses out of the
`email` column into `pending_email`; a previous release that reads `email` would see accounts without addresses.
Before rolling back, confirm that the previous release can run on the migrated schema (its release notes and
migrations) or restore the database backup taken before the deploy; when unsure, restore the pre-deployment backup,
which is also what [Upgrading](https://mutex.solutions/docs/cadenza/self-host/upgrading/) requires before going back. See the
[runbook](hosted-runbook.md#rollback).
