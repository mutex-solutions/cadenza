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
2. **A dump.** Make a database dump before the release goes live, always when it changes the database (new files in
   `internal/infrastructure/persistence/sqlstore/schema/postgres`). The infrastructure repository has the steps.
3. **The version it may take.** The infrastructure repository names it (`cadenza.versionConstraint`). With a range, the
   newest stable tag that fits goes live by itself, so make the dump before you push the tag. With one exact version
   (`0.3.5`, without the `v`) nothing changes until a merge request names the next one; that is the safer setting.
4. **GHCR → Argo CD.** Argo CD Image Updater takes that version and Argo CD rolls it out. The
   server is one replica with the `Recreate` strategy: the old server stops before the new one starts, because only
   one server may hold the database lock. If the old pod died without closing its database session, the new server
   waits up to `CADENZA_DATABASE_LOCK_WAIT` (3 minutes) for Postgres to end it before it listens; give the pod a
   startup probe that allows about 4 minutes (the [runbook](hosted-runbook.md#writer-lock-held) has the symptom and
   the manual unlock).
5. **Check.** `curl -fsS https://cadenza.mutex.solutions/api/v1/version` names the new version and `/healthz` answers
   `200`. The first start of v0.3.8 goes on [reading older artifacts for search](hosted-runbook.md#deploy) after that.

The server's secrets live in the infrastructure repository; this repository holds no production credential for it.

## Rollback

Follow the [runbook](hosted-runbook.md#rollback). If the release changed the database, going back needs the backup from
before the deploy. Use the same image (v0.3.11 or later) for `open-links save`, `check` and `close`. Check
`access` for sign-ins and machines as well as `shares` for people and share links before reopening. Never only
set `cadenza.versionConstraint` back: the older release refuses the changed database.
