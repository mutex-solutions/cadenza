# Releasing

Releases are built by GoReleaser when a version tag is pushed.

## Cut a release

1. Validate locally:

   ```sh
   make check
   (cd client && pnpm -r typecheck && pnpm -r test)
   make web
   # The version release.yml uses.
   go run github.com/goreleaser/goreleaser/v2@v2.20.5 check
   go run github.com/goreleaser/goreleaser/v2@v2.20.5 release --snapshot --clean --skip=publish
   ```

2. Merge through the merge queue and wait until **CI passed** is green on `main`. The release workflow checks
   that the tagged commit is an ancestor of `main` and that CI succeeded on it, so tag only after this.

   macOS and iOS don't run on pushes, and the release needs them on the same commit. Start them and wait for green:

   ```sh
   gh workflow run macos.yml --ref main
   ```

3. Tag and push:

   ```sh
   git tag -a vX.Y.Z -m "cadenza vX.Y.Z"
   git push origin vX.Y.Z
   ```

`.github/workflows/release.yml` then:

- verifies the tag is on `main`, and that CI and the macOS and iOS run passed on that commit,
- builds the web app in a job without secrets; the next job embeds it in the server,
- builds `cadenza` for linux, darwin and windows and `cadenza-server` for linux and darwin, amd64 and arm64,
  both with `nodynamic` (never load a system libwebp). The server also uses `nopgxregisterdefaulttypes`:
  the Postgres store registers only the parameter types it uses,
- combines the two darwin architectures of each program into one universal (fat) binary,
  signs it with the Developer ID Application certificate and notarizes it with
  Apple when the signing secrets are set,
- puts `cadenza_<os>_<arch>.tar.gz` / `cadenza_darwin_universal.tar.gz` (zip on Windows),
  `cadenza-server_<os>_<arch>.tar.gz` / `cadenza-server_darwin_universal.tar.gz`, `cadenza-compose.tar.gz` (the
  Docker Compose stacks, `up.sh` and their README from `deploy/compose`, which `install-docker.sh` downloads) and
  `checksums.txt` into a **draft** GitHub release,
- pushes two images by digest, without a tag:
  - `ghcr.io/mutex-solutions/cadenza`, the server for `linux/amd64` and `linux/arm64` (`Dockerfile`);
  - `ghcr.io/mutex-solutions/cadenza-web`, the web app alone for a split deployment, `linux/amd64` (`web.Dockerfile`;
    its settings are in [deploy/hosted](deploy/hosted/README.md)),
- signs both images and `checksums.txt` in a job that runs nothing else, verifies the signatures, and only then tags
  the images with the release tag; `latest` moves only for stable `vX.Y.Z` tags,
- publishes the draft if its files are the ones in the signed checksums (`scripts/publish-release.sh`), and adds
  `checksums.txt.sigstore.json`; a stable `vX.Y.Z` tag is marked **Latest**, a tag with a suffix (`v1.2.3-rc.1`) is a
  pre-release,
- regenerates `Formula/cadenza.rb` and `Formula/cadenza-server.rb` in `mutex-solutions/homebrew-tap` when the tap deploy key secret is set. The
  workflow updates the tap for **every** tag, prereleases included; only the `latest` image tag is restricted to
  stable `vX.Y.Z`. (If the tap should follow stable tags only, the workflow needs a condition there.)

Images are published only for release tags, never for pushes to `main`.

If a job fails, run the failed jobs again (`gh run rerun <run> --failed`). Until the job **Publish the release**, people
see nothing of a release that failed, except its images once they are signed and tagged. Never publish the draft by
hand: its files would have no signature.

Never create a release for the tag by hand either: the workflow refuses a tag that already has a public release, so that
no unsigned file gets into it. If there is one, delete that release but keep the tag, then run the failed jobs again.

The hosted server then updates through Argo CD: the infrastructure repository names the versions it may take, and a new
stable tag that fits rolls out by itself. Make a database dump before you push the tag
([docs/maintainers/deploying-hosted.md](docs/maintainers/deploying-hosted.md), including rollback).

`install.sh`, `install.ps1`, `install-server.sh`, `install-docker.sh` and `brew install mutex-solutions/tap/cadenza`
read from that release.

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
- **Phone apps** read `min_app_version` (`DefaultMinAppVersion`, `CADENZA_MIN_APP_VERSION`) from `/api/v1/version` of
  each source when they start or their sources change. When the installed app is older, the library shows an **Update
  Cadenza** notice that can be dismissed until the app starts again; nothing is refused. Apps up to 0.3.3 don't show it.
- Every `/v1` response carries `Cadenza-Server-Version`, `Cadenza-Min-Cli-Version` and `Cadenza-Min-App-Version`.

## Self-update and signatures

`cadenza upgrade` downloads `cadenza_<os>_<arch>.tar.gz` (zip on Windows, `cadenza_darwin_universal.tar.gz` on
macOS) and `checksums.txt` from the release, checks the archive's SHA-256, runs the new binary's `version` before
and after swapping it in, and keeps the old binary until then. The checksum file comes from the same release over
HTTPS. The darwin build is additionally signed with a Developer ID Application certificate and notarized by Apple
(see [docs/maintainers/macos-notarization-setup.md](docs/maintainers/macos-notarization-setup.md)); the checksum flow is unchanged.
macOS installs older than the universal archive must reinstall once with `install.sh` (or `brew upgrade`) because
their old self-updater looks for the removed per-architecture archive names. Don't rename the other archives or
`checksums.txt`: older CLIs look for these names.

`checksums.txt.sigstore.json` is the signature of `checksums.txt`, made by `release.yml` with keyless Cosign; how to
check it is in [SECURITY.md](SECURITY.md#verify-a-download). `cadenza upgrade` and the install scripts don't check it
yet (issue #43). Nothing may change `checksums.txt` after the release is published, or its signature is void.

## Android app

After the Release workflow succeeds for a version tag, `.github/workflows/android-release.yml` builds (with
`android.yml`) `cadenza-android-arm64.apk` and attaches it to that release, for installing on a phone with
`adb install`, with its own signature (`cadenza-android-arm64.apk.sigstore.json`). It only runs for a successful Release workflow on a `v*` tag pushed to this repository, and it
refuses to create a release: if the release does not exist or is still a draft it fails with an error, so a rejected tag (for example,
one whose commit is not on `main` or has no green CI run) never gets a release or APK. That APK is signed with
the same upload key as the test distributions, so a phone can move between them without uninstalling. In a fork
without the `ANDROID_UPLOAD_*` secrets it is signed with the public debug key: fine for your own devices only. To
attach an APK to an existing release, run
the workflow by hand with the tag; a missing or draft release still fails instead of creating one.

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
are not tied to a release; a rejected tag triggers neither. The unsigned iOS simulator
app builds nightly and before a release (`.github/workflows/macos.yml`).

A build run by hand takes its version from `expo.version` in `client/apps/mobile/app.json`. Set it to the
next release (for example 0.2.9 while v0.2.8 is out) when work for it starts: TestFlight hides a build whose
version is below one testers already have.

## Phone app updates (OTA)

A fix to the phone app's JavaScript can reach store builds without a store release: run
`.github/workflows/ota.yml` by hand from `main` (its secrets are in the `updates` environment, which only `main`
may use), giving a tag like `v0.3.3-ota.1` whose `app.json` version equals those builds' version. Such a tag starts no
release. Native changes still need a store build. How it works, rolling back and what needs a store build: [docs/maintainers/ota-updates.md](docs/maintainers/ota-updates.md). The update service
(`/cadenza-updates`) ships in the server image.

## Homebrew tap

The workflow pushes the formula with a write deploy key on `mutex-solutions/homebrew-tap`, stored as the secret
`HOMEBREW_TAP_DEPLOY_KEY` of the environment `release`. Without the secret the step is skipped and the release still succeeds.
