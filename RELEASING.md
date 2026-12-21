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
   git tag -a vX.Y.Z -m "cadenza vX.Y.Z"
   git push origin vX.Y.Z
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
- pushes two images with the release tag, the server for `linux/amd64` and `linux/arm64`, the web app for
  `linux/amd64`; `latest` moves only for stable `vX.Y.Z` tags, prereleases stay pinned to their tag:
  - `ghcr.io/mutex-solutions/cadenza`, the server (`Dockerfile`);
  - `ghcr.io/mutex-solutions/cadenza-web`, the web app alone for a split deployment (`web.Dockerfile`; its settings
    are in [deploy/hosted](deploy/hosted/README.md)),
- regenerates `Formula/cadenza.rb` and `Formula/cadenza-server.rb` in `mutex-solutions/homebrew-tap` when the tap deploy key secret is set. The
  workflow updates the tap for **every** tag, prereleases included; only the `latest` image tag is restricted to
  stable `vX.Y.Z`. (If the tap should follow stable tags only, the workflow needs a condition there.)

Images are published only for release tags, never for pushes to `main`.

The hosted service then updates in two independent halves ([docs/maintainers/deploying-hosted.md](docs/maintainers/deploying-hosted.md),
including rollback):

- **Frontend → Cloudflare Pages.** After the Release workflow succeeds for a stable `vX.Y.Z` tag,
  `.github/workflows/deploy-pages.yml` builds the tag's web app and deploys it to the Pages project `cadenza`
  (`https://cadenza.mutex.solutions`). Prereleases are not deployed. Without the `hosted` environment.s Cloudflare
  token and account id the deploy is skipped with a notice and the release is unaffected. Deploy any tag by hand with
  `gh workflow run deploy-pages.yml -f tag=<tag>`.
- **Backend → GHCR → Argo CD.** The infrastructure repository's Argo CD Image Updater follows the server image's
  semver tags and rolls the API out.

The frontend usually goes live a few minutes before the API (or after, if the rollout is quick), so for a short
while each runs against the other's previous release. That is safe because the API stays compatible within 0.x
(the deprecation policy below): a release's web app must keep working with the previous release's API.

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

- **The API stays under `/api/v1` for the rest of 0.x.** It moved there from `/v1` (and MCP from `/mcp` to
  `/api/mcp`) once, in v0.2.9, with no alias: that was the one break, made before there were outside users, so that
  hosted and self-hosted servers serve the same paths on one origin. Old apps and CLIs that call `/v1` or `/mcp` get
  `426 outdated` with "update". From here on, fields and calls are added, never changed in meaning. A field or call
  that goes away is first marked deprecated in its release notes and keeps working for **at least two minor releases
  and at least 90 days**, whichever is longer.
- **Renamed agent commands and flags keep their old name for one minor release**: it still works, prints one line
  saying the new name, and is left out of help and the agent guide (`renamed` in `internal/cli/app.go`,
  `RenamedTo` in `internal/spec/commands.go`). The release after that removes it and says so in its notes.
- **Older CLIs keep working** against newer servers within those limits. When a release needs a newer CLI,
  raise `DefaultMinCLIVersion` in `internal/app/config.go` (never past a release that is at least 90 days old
  unless a security fix requires it) and say so in the release notes. Every call from an older CLI then fails with
  one line: `this cadenza is 0.1.7; the server (0.3.0) needs 0.2.0 or newer`, and the fix is `cadenza upgrade`
  (or the install command, for CLIs from before `cadenza upgrade`). `GET /api/v1/version` stays open, so
  `cadenza status` explains too. Self-hosters can override it with `CADENZA_MIN_CLI_VERSION`.
- **A CLI newer than its server** (a later minor release) works for everything the server knows; a call the
  server lacks fails with a note that the CLI is newer and how to match the two (`cadenza upgrade --version
  <server version>`, or upgrade the server).
- **Phone apps** read `min_app_version` (`DefaultMinAppVersion`, `CADENZA_MIN_APP_VERSION`) from `/api/v1/version` or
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

A build run by hand takes its version from `expo.version` in `client/apps/mobile/app.json`. Set it to the
next release (for example 0.2.9 while v0.2.8 is out) when work for it starts: TestFlight hides a build whose
version is below one testers already have.

## Phone app updates (OTA)

A fix to the phone app's JavaScript can reach store builds without a store release: run
`.github/workflows/ota.yml` by hand from `main` (its secrets are in the `updates` environment, which only `main`
may use), exporting `main` or a tag whose `app.json` version equals those builds' version. Native changes still need a store build. How it works, rolling back and what
needs a store build: [docs/maintainers/ota-updates.md](docs/maintainers/ota-updates.md). The update service
(`/cadenza-updates`) ships in the server image.

## Homebrew tap

The workflow pushes the formula with a write deploy key on `mutex-solutions/homebrew-tap`, stored as the secret
`HOMEBREW_TAP_DEPLOY_KEY`. Without the secret the step is skipped and the release still succeeds.
