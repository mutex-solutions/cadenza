# Releasing

Releases are built by GoReleaser when a version tag is pushed.

## Cut a release

1. Validate locally:

   ```sh
   make check
   (cd client && pnpm -r typecheck && pnpm -r test)
   make web
   goreleaser check
   goreleaser release --snapshot --clean --skip=publish
   ```

2. Merge through the merge queue and wait until **CI passed** is green on `main`. The release workflow checks
   that the tagged commit is an ancestor of `main` and that CI succeeded on it, so tag only after this.

3. Tag and push:

   ```sh
   git tag -a v0.2.4 -m "cadenza v0.2.4"
   git push origin v0.2.4
   ```

`.github/workflows/release.yml` then:

- verifies the tag is on `main` and CI passed on that commit,
- builds the web app and embeds it in the server,
- builds `cadenza` for linux, darwin and windows and `cadenza-server` for linux and darwin, amd64 and arm64,
  both with `-tags=nodynamic` (never load a system libwebp); combines the two darwin architectures of each program
  into one universal (fat) binary, signs it with the Developer ID Application certificate and notarizes it with
  Apple when the signing secrets are set,
- publishes `cadenza_<os>_<arch>.tar.gz` / `cadenza_darwin_universal.tar.gz` (zip on Windows),
  `cadenza-server_<os>_<arch>.tar.gz` / `cadenza-server_darwin_universal.tar.gz` and `checksums.txt` as a GitHub
  release,
- attaches `cadenza-docs.tar.gz` and its `.sha256` (`make docs-archive`, also listed in `checksums.txt`): the docs
  site as a static export with base path `/cadenza/docs`, its files at the archive's root. The company site pins a
  release and unpacks it into `dist/cadenza/docs/` for <https://mutex.solutions/cadenza/docs>,
- pushes the server image (`linux/amd64`) to `ghcr.io/mutex-solutions/cadenza`; `latest` moves only for stable
  `vX.Y.Z` tags, prereleases stay pinned to their tag (arm64 waits for a cross-compiling Dockerfile),
- regenerates `Formula/cadenza.rb` in `mutex-solutions/homebrew-tap` when the tap deploy key secret is set. The
  workflow updates the tap for **every** tag, prereleases included; only the `latest` image tag is restricted to
  stable `vX.Y.Z`. (If the tap should follow stable tags only, the workflow needs a condition there.)

After the release succeeds, `.github/workflows/deploy-hosted.yml` deploys the hosted service behind the `hosted`
environment approval, in this order:

1. `preflight` checks every required secret and variable, and that the tag exists and is a safe `v*` tag. If
   anything is missing the whole run stops before either component deploys, so API and web never deploy mismatched
   versions.
2. `api` runs `deploy/hosted/deploy.sh <tag>` on the API VM. It pulls the server image for that tag, **stops the
   old server, then starts the new one** (only one server may hold the database lock) and waits for `/healthz`.
3. `web` builds the web app at the same tag with `deploy/hosted/pages/build.sh` and deploys it to Cloudflare
   Pages. The web app reads its API address from `/config.js` at start-up, which is why the API goes first; the
   old web app keeps working against the new API across one release (keep changes compatible with the previous
   web build).

**Rollback** is the same workflow run with the previous tag: Actions → **Deploy to hosted** → **Run workflow**,
enter the previous `v*` tag. It deploys that tag's API first and then its web app, with the same preflight and
ordering. **Do not assume database migrations only add.** For example, migration 0020 moves account email addresses
out of `email` into `pending_email`, so a previous release reading `email` would see accounts without addresses.
Before rolling back, confirm the previous release can run on the migrated schema (check its release notes and
migrations) or restore the database backup taken before the deploy; when unsure, restore the pre-deployment backup
([runbook](docs/hosted/runbook.md#rollback), [backups](docs/backups.md#before-upgrading)). See
[docs/maintainers/deploying-hosted.md](docs/maintainers/deploying-hosted.md) for the secrets and variables.

`install.sh`, `install.ps1` and `brew install mutex-solutions/tap/cadenza` read from that release.

## Release notes

Each release note ends with this paragraph until real-device testing is available:

> Android: tested on the Android emulator only (Pixel 6a and foldable profiles). Real-device checks are
> waived; emulator timings are not representative of real phones.

## Version

The version comes from the tag through `-ldflags -X main.Version`. Check it after a release:

```sh
cadenza version
cadenza-server version
```

## Deprecation policy

What a release may change, and how long older clients keep working:

- **The API stays `/v1` for all of 0.x.** Fields and calls are added, never changed in meaning. A field or call that
  goes away is first marked deprecated in its release notes and keeps working for **at least two minor releases
  and at least 90 days**, whichever is longer.
- **Renamed agent commands and flags keep their old name for one minor release**: it still works, prints one line
  saying the new name, and is left out of help and the agent guide (`renamed` in `internal/cli/app.go`,
  `RenamedTo` in `internal/spec/commands.go`). The release after that removes it and says so in its notes.
- **Older CLIs keep working** against newer servers within those limits. When a release needs a newer CLI,
  raise `DefaultMinCLIVersion` in `internal/app/config.go` (never past a release that is at least 90 days old
  unless a security fix requires it) and say so in the release notes. Every call from an older CLI then fails with
  one line: `this cadenza is 0.1.7; the server (0.3.0) needs 0.2.0 or newer`, and the fix is `cadenza upgrade`
  (or the install command, for CLIs from before `cadenza upgrade`). `GET /v1/version` stays open, so
  `cadenza status` explains too. Self-hosters can override it with `CADENZA_MIN_CLI_VERSION`.
- **A CLI newer than its server** (a later minor release) works for everything the server knows; a call the
  server lacks fails with a note that the CLI is newer and how to match the two (`cadenza upgrade --version
  <server version>`, or upgrade the server).
- **Phone apps** read `min_app_version` (`DefaultMinAppVersion`, `CADENZA_MIN_APP_VERSION`) from `/v1/version` or
  the `Cadenza-Min-App-Version` header on any response, and ask to be updated when they are older.
- Every `/v1` response carries `Cadenza-Server-Version`, `Cadenza-Min-Cli-Version` and `Cadenza-Min-App-Version`.

## Self-update and signatures

`cadenza upgrade` downloads `cadenza_<os>_<arch>.tar.gz` (zip on Windows, `cadenza_darwin_universal.tar.gz` on
macOS) and `checksums.txt` from the release, checks the archive's SHA-256, runs the new binary's `version` before
and after swapping it in, and keeps the old binary until then. The checksum file comes from the same release over
HTTPS. The darwin build is additionally signed with a Developer ID Application certificate and notarized by Apple
(see [docs/maintainers/macos-notarization-setup.md](docs/maintainers/macos-notarization-setup.md)); the checksum flow is unchanged.
macOS installs older than the universal archive must reinstall once with `install.sh` (or `brew upgrade`) because
their old self-updater looks for the removed per-architecture archive names. Tarball signatures (cosign or
minisign) are not in place yet; when they are, `internal/cli/selfupdate` verifies them before the checksum, and
this section says how. Don't rename the other archives or `checksums.txt`: older CLIs look for these names.

## Android app

After the Release workflow succeeds for a version tag, `.github/workflows/android-release.yml` builds (with
`android.yml`) `cadenza-android-arm64.apk` and attaches it to that release, for installing on a phone with
`adb install`. It only runs for a successful Release workflow on a `v*` tag pushed to this repository, and it
refuses to create a release: if the release does not exist it fails with an error, so a rejected tag (for example,
one whose commit is not on `main` or has no green CI run) never gets a release or APK. That APK is signed with the
build's debug key: fine for your own devices, not for the Play Store. To attach an APK to an existing release, run
the workflow by hand with the tag; a missing release still fails instead of creating one.

The same Release-success gate applies to the test distributions, which send a build signed with your own upload
key when the secrets are set: `.github/workflows/android-firebase.yml` through Firebase App Distribution (testers
install from App Tester; see [docs/maintainers/android-firebase-setup.md](docs/maintainers/android-firebase-setup.md)) and
`.github/workflows/android-play.yml` to a Google Play testing track (see
[docs/maintainers/android-play-setup.md](docs/maintainers/android-play-setup.md)). Both still run by hand for builds that are not tied to
a release; a rejected tag triggers neither. Google Play requires a yearly target SDK update: plan it into the
yearly upgrade window with the other dependency updates.

## iOS app

After the Release workflow succeeds for a version tag, `.github/workflows/ios-testflight.yml` builds the signed
iOS release IPA and uploads it to TestFlight for internal testers (see
[docs/maintainers/ios-testflight-setup.md](docs/maintainers/ios-testflight-setup.md)). It also runs by hand from Actions for builds that
are not tied to a release; a rejected tag triggers neither. Pull requests only build the unsigned iOS simulator
app through `.github/workflows/ios.yml`.

## Homebrew tap

The workflow pushes the formula with a write deploy key on `mutex-solutions/homebrew-tap`, stored as the secret
`HOMEBREW_TAP_DEPLOY_KEY`. Without the secret the step is skipped and the release still succeeds.
