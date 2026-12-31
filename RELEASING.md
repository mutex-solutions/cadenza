# Releasing

Releases are built by GoReleaser when a version tag is pushed.

The same steps as a checklist for coding agents: [.claude/skills/release/SKILL.md](.claude/skills/release/SKILL.md).

## Branches and tags

- **`main` takes every pull request, at any time**, from the team and from outside. It holds the next minor. A release
  never freezes it, and it carries no release tags.
- **`release/vX.Y`** is made from `main` once per minor. It takes only fixes. **A fix goes to `main` first** and is then
  cherry-picked (`git cherry-pick -x`) to the release branch through a pull request. Only a bug that `main` no longer has
  is fixed on the release branch directly.
- **Every tag is on its release branch**: `v0.3.5` on `release/v0.3`. The Release workflow refuses any other.
- **Two branches are maintained**, `main` and the newest release branch. While the stores review a new minor there are
  three: phones still run the old one, so it keeps getting fixes for serious bugs. When the stores have released the new
  minor, the old branch ends: no more picks or tags.

| Tag | Hosted server | Phone apps | Latest, `latest` images, Homebrew |
|---|---|---|---|
| `v0.4.0-rc.1`, a candidate | No | Test builds only | No |
| `v0.4.0`, a new minor | Updates itself | Test builds; with the native side of the store's app over the air after an approval, else to App Review after an approval, to Google Play by hand | Yes |
| `v0.4.1`, a patch for the newest line | Updates itself | Test builds; over the air after an approval | Yes |
| `v0.3.6`, a patch for an older line | No, it runs v0.4 | Over the air after an approval, no test builds | No |

`scripts/release-line.sh` decides what is newest, from the releases that are out. While `v0.4.0-rc.1` is with testers, a
`v0.3.6` still becomes Latest and reaches the hosted server, but sends testers no builds.

**A patch release** before 1.0 may hold new features and database migrations as well as fixes. Migrations stay
numbered in one row: a server refuses to start with two of one number, so a migration reaches a release branch with the
number it has on `main`. Once the line's first release is out, CI checks `expo.runtimeVersion`
(`client/apps/mobile/app.json`) in a pull request to its branch (`cadenza-check patch`):

- **When the phone app's native side changed, the patch sets `expo.runtimeVersion` to its own version.** Releases that
  share a runtime version send their fixes to phones over the air, which can replace only JavaScript. Such a patch is a
  new build: phones get it from the stores or as an APK, and phones with the older build take none of its updates.
  A patch for an older line can't do this: it gets no test builds, so nothing could be submitted.
- **When it did not change, the patch keeps the old one**, or phones would wait for the stores for no reason.

The check looks at what the official app is built from, not at which files changed: it generates the native projects of
this commit and of the release named by `expo.runtimeVersion`, and compares them and the native packages in them. The
development app's settings and pictures, and pictures that only JavaScript loads, don't count. Run it before you choose
the number (it compares commits, so commit first): `go run ./cmd/cadenza-check patch`. It takes a few minutes.

## Start a new minor

1. Check that `main` already carries it: `expo.version` and `expo.runtimeVersion` in `client/apps/mobile/app.json` are both
   `X.Y.0`. If not, merge that first. A new `runtimeVersion` means new store builds; the Release workflow refuses a new minor without one.
2. Make the branch: `git push origin origin/main:refs/heads/release/vX.Y`.
3. Move `main` on at once, with a pull request that sets both versions to the next minor and starts its changelog section.
4. Before the first candidate, and again on the commit that becomes `vX.Y.0`, run these two on Linux with Docker, with the
   release branch checked out. Both must end without an error; a tag waits until they do:

   ```sh
   scripts/e2e-together.sh        # several agents, browsers and CLIs on one server, also nightly on main
   scripts/upgrade-rehearsal.sh   # a used server of the last release, upgraded to this commit
   ```

   Set the last release at the top of the second script first ([tools/rehearsal](tools/rehearsal/README.md#for-the-next-release)).
5. Release candidates (`vX.Y.0-rc.1`) and then `vX.Y.0` from the branch, as below.
6. Submit the store builds: [Store builds](#store-builds).

## Cut a release

1. On the release branch, with a pull request: set `expo.version` in `client/apps/mobile/app.json` to the release, leave
   `expo.runtimeVersion` as it is unless `cadenza-check patch` asks for a new one, and give the release its section in
   `CHANGELOG.md`.

2. Validate locally:

   ```sh
   make check
   (cd client && pnpm -r typecheck && pnpm -r test)
   make web
   # The version release.yml uses.
   go run github.com/goreleaser/goreleaser/v2@v2.20.5 check
   go run github.com/goreleaser/goreleaser/v2@v2.20.5 release --snapshot --clean --skip=publish
   ```

3. Wait until **CI passed** is green for the merged commit on the release branch. macOS and iOS don't run on pushes, and
   the release needs them on the same commit. Start them and wait for green:

   ```sh
   gh workflow run macos.yml --ref release/vX.Y
   ```

   Start the CLI's tests on Windows too, and look at the result. The release doesn't check that they passed:

   ```sh
   gh workflow run windows-cli.yml --ref release/vX.Y
   ```

4. Tag and push:

   ```sh
   git fetch origin
   git tag -a vX.Y.Z -m "cadenza vX.Y.Z" origin/release/vX.Y
   git push origin vX.Y.Z
   ```

5. When the phone app changed, send it to phones. The run **Phone release** of the tag says which way it goes, and waits for
   an approval. When the App Store has a build with the tag's `expo.runtimeVersion`, that is over the air:

   1. The tag makes the test builds: TestFlight, and Google Play's internal track once its key is set
      ([android-play-setup.md](docs/maintainers/android-play-setup.md), step 5). Wait for them.
   2. Try the app there. This is where a release is tried: updates have no channel for testers.
   3. Make sure that no store is reviewing a build with that `expo.runtimeVersion`: the reviewer would get the update, too.
   4. Approve the run (**Review deployments** on its page): [Phone app updates](#phone-app-updates-ota). When nothing
      changed for phones, leave it: the next release takes its place.

   When the App Store has no such build, the release goes to the stores: [Store builds](#store-builds).

`.github/workflows/release.yml` then:

- verifies the tag is on its release branch, that the phone app's versions fit it, and that CI and the macOS and iOS run
  passed on that commit,
- pushes two images by digest, without a tag, and signs both with keyless Cosign:
  - `ghcr.io/mutex-solutions/cadenza`, the server for `linux/amd64` and `linux/arm64` (`Dockerfile`);
  - `ghcr.io/mutex-solutions/cadenza-web`, the web app alone for a split deployment, `linux/amd64` (`web.Dockerfile`;
    its settings are in [deploy/hosted](deploy/hosted/README.md)),
- gives the server in the image and in the archives this release's key for the daily
  [update check](docs/update-check.md), derived from the secret `UPDATE_CHECK_MASTER` of the environment `release`, and checks
  it (`scripts/update-check-key.py`, below). Without the secret the release goes on with a warning on
  the page of the run, and its servers never ask: look for that warning before you announce a release.
  - What stops the release: a server that signs with another key than this release's, or as another version, and a key or
    master key that can be read as plain bytes, hexadecimal or base64.
  - What is looked at: the amd64 image is run and searched, the arm64 image is searched but not run, with the provenance of
    both. Of the archives nothing is looked at: a Linux server built like them, from the same key file, is run and searched
    before GoReleaser starts.
  - What it can't find: a wrong `UPDATE_CHECK_MASTER`. The keys are made with it and checked against it, so they agree, and
    the update service refuses the servers of that release (`http_401`). After changing the secret, or for the first
    release with it, start the new server's request once and look for `ok` in **Admin → Server → Updates**,
- builds the web app in a job without secrets; the images and the archives take it from there,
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
- signs `checksums.txt` in a job that runs nothing else and verifies the signature,
- publishes the draft if its files are the ones in the signed checksums (`scripts/publish-release.sh`), and adds
  `checksums.txt.sigstore.json`; the newest stable `vX.Y.Z` is marked **Latest**, a tag with a suffix
  (`v1.2.3-rc.1`) is a pre-release,
- tags the two signed digests with the release tag, last of all; `latest` moves only for the newest stable `vX.Y.Z`,
  prereleases and patches of an older line stay pinned to their tag
  ([how to check a signature](SECURITY.md#verify-a-container-image)),
- regenerates `Formula/cadenza.rb` and `Formula/cadenza-server.rb` in `mutex-solutions/homebrew-tap`, from the signed
  checksums, when the tap deploy key secret is set and this is the newest stable release,
- starts `.github/workflows/publish-update.yml` on `main` for the newest stable release: it checks that the release is out
  and stable and tells the update service the version, and servers show their owners that it is out. This is a job of its
  own, `announce`, which leaves a finished release green when it fails; start the workflow by hand then. To withdraw a
  version, run it by hand with the lower one and `rollback`.

Images are published only for release tags, never for pushes to `main`.

If a job fails, run the failed jobs again (`gh run rerun <run> --failed`). Until the job **Publish the release**, people
see nothing of a release that failed: its images have no tag yet. Never publish the draft by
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
macOS) and `checksums.txt` from the release, checks that file's signature and the archive's SHA-256, runs the new binary's `version` before
and after swapping it in, and keeps the old binary until then. The checksum file comes from the same release over
HTTPS. The darwin build is additionally signed with a Developer ID Application certificate and notarized by Apple
(see [docs/maintainers/macos-notarization-setup.md](docs/maintainers/macos-notarization-setup.md)); the checksum flow is unchanged.
macOS installs older than the universal archive must reinstall once with `install.sh` (or `brew upgrade`) because
their old self-updater looks for the removed per-architecture archive names. Don't rename the other archives or
`checksums.txt`: older CLIs look for these names.

`checksums.txt.sigstore.json` is the signature of `checksums.txt`, made by `release.yml` with keyless Cosign; how to
check it by hand is in [SECURITY.md](SECURITY.md#verify-a-download). Nothing may change `checksums.txt` after the
release is published, or its signature is void.

`cadenza upgrade`, `cadenza-server upgrade` and the four install scripts check that signature before they trust
`checksums.txt`, from v0.3.5 on (`FirstSigned`); an older release has none and is installed on its checksum when
somebody names it to an install script or to `cadenza-server upgrade` (`cadenza upgrade` never goes back). They check that the certificate comes from Sigstore's authority, names `release.yml` of this
repository at the release's tag, and that its key signed the file. The upgrade commands do it in Go
(`internal/selfupdate`), the shell scripts with `openssl`, `install.ps1` with .NET.

Each of them carries its own copy of what it trusts: Sigstore's root and intermediate certificate
(`internal/selfupdate/sigstore.pem`), the workflow's name and the issuer. A test keeps the five copies the same.
Plan a change of any of them ahead, because an installed program cannot learn it later:

- **Sigstore's certificates** end in October 2031 and may be replaced before; Sigstore announces it. Add the new ones
  to `sigstore.pem` and the scripts (the old ones stay) at least two releases before the first release they sign.
- **Renaming `release.yml`, the repository or the organization** changes the signer's name. Add the new name to
  `ReleaseSigner` and the scripts first, release that, and rename only afterwards. A program that does not know the new
  name refuses the release as wrongly signed and asks to report it: a new name looks the same as a forged one.
- A program too old to know the new certificates says so and names the install script, which is always the one on `main`.
- The check does not read the transparency log entry in the signature file, so a change of that log's format or keys
  breaks nothing here.

The installers are tried where they run: the nightly and pre-release macOS run (`.github/workflows/macos.yml`, job
"Installers") installs the real v0.3.5, CLI and server, with the system's LibreSSL, and `scripts/test-install-release.sh`
checks there that changed copies of that release are refused;
`windows-installer.yml` does the same for `install.ps1` with Windows PowerShell 5.1 and PowerShell 7. The
Windows one runs for every pull request that changes `install.ps1` or its test, and by hand:
`gh workflow run windows-installer.yml --ref <branch>`. The installers' own tests run on Linux only; there
`CADENZA_TEST_AS=darwin sh scripts/test-install.sh` also tries a Mac's archive names.

## Android app

After the Release workflow succeeds for a version tag, `.github/workflows/android-release.yml` builds (with
`android.yml`) `cadenza-android-arm64.apk` and attaches it to that release, for installing on a phone with
`adb install`, with its own signature (`cadenza-android-arm64.apk.sigstore.json`). It only runs for a successful Release workflow on a `v*` tag pushed to this repository, and it
refuses to create a release: if the release does not exist or is still a draft it fails with an error, so a rejected tag (for example,
one whose commit is not on its release branch or has no green CI run) never gets a release or APK. That APK is signed with
the same upload key as the test distributions, so a phone can move between them without uninstalling. In a fork
without the `ANDROID_UPLOAD_*` secrets the signing job fails and nothing is attached. To
attach an APK to an existing release, run
the workflow by hand with the tag; a missing or draft release still fails instead of creating one.

The same Release-success gate applies to the test distributions, which send a build signed with your own upload
key when the secrets are set: `.github/workflows/android-firebase.yml` through Firebase App Distribution (testers
install from App Tester; see [docs/maintainers/android-firebase-setup.md](docs/maintainers/android-firebase-setup.md)) and
`.github/workflows/android-play.yml` to a Google Play testing track (see
[docs/maintainers/android-play-setup.md](docs/maintainers/android-play-setup.md)). They skip a tag that is older than another release or
candidate that is out, which would move testers back. Both still run by hand for builds that are not tied to
a release; a rejected tag triggers neither. Google Play requires a yearly target SDK update: plan it into the
yearly upgrade window with the other dependency updates.

The four phone workflows build and sign in separate jobs. The build runs packages from npm, Gradle and CocoaPods and can
read no secret. The next job signs with `scripts/sign-android.sh` or `scripts/sign-ios.sh`, and a last one uploads. The
Android build arrives with the public debug key, and the script fails unless the upload key's signature is the only one left.
`firebase-tools` and Wrangler come from lock files in `.github/tools`; to update one, change the version in its `package.json` and run
`npm install --package-lock-only --ignore-scripts --before=<14 days ago>` there.

## iOS app

After the Release workflow succeeds for a version tag of the newest line, `.github/workflows/ios-testflight.yml` builds
the signed iOS release IPA and uploads it to TestFlight for internal testers; a candidate goes there as its release's
version (see
[docs/maintainers/ios-testflight-setup.md](docs/maintainers/ios-testflight-setup.md)). It also runs by hand from Actions for builds that
are not tied to a release; a rejected tag triggers neither. Nightly and before a release
(`.github/workflows/macos.yml`) the app is built for the iOS simulator and used there: it starts, signs in with a password, and
opens a question, a web page and a note. A crash or an error the app logs fails the run; its pictures and logs are kept for five days as
`ios-simulator`. Push, sharing into the app, Universal Links and updates over the air are tested only on a real iPhone.

A build run by hand takes its version from `expo.version` in `client/apps/mobile/app.json`, which on `main` is the
next minor: TestFlight hides a build whose version is below one testers already have.

## Phone app updates (OTA)

A patch release reaches the phones that have a store build with its `expo.runtimeVersion` without a store release. It never
happens by itself. After each stable release `.github/workflows/phone-release.yml` compares the native side of the tag with
the version the App Store has now (`scripts/phone-release.sh`):

- **The same:** the run waits until one of the required reviewers of the environment `phone-release` approves it, and then
  starts `.github/workflows/ota.yml` for both platforms. The page of the run says what goes out and what to check first.
- **An older one:** the release needs a store build, and the approval submits it: [Store builds](#store-builds).
- **This very build, or a later native side,** or a newer release takes its place: nothing goes out. Most phones have
  something newer, and an older update would take them back.

A run waits for up to 30 days and then fails, which changes nothing. When a newer release takes its place, the older run is
cancelled. To ask again, for example when the App Store has released the build that was in review:

```sh
gh workflow run phone-release.yml --ref main -f ref=vX.Y.Z
```

The approval is a last look, not a lock: whoever may write to this repository can still run `ota.yml` by hand from `main`, for
one platform, or to roll back at once. Its secrets are in the `updates` environment, which only `main` may use.

```sh
gh workflow run ota.yml --ref main -f ref=vX.Y.Z -f platform=all -f message="What it fixes"
```

`ota.yml` takes only a published stable release. There is no test channel: every phone with that `runtimeVersion` gets it. Don't run it while a store reviews a
build with that `runtimeVersion`, or the reviewer gets it too. Native changes need a store build: a release that has some sets a `runtimeVersion` of its own. How it works, rolling back and what needs a store build: [docs/maintainers/ota-updates.md](docs/maintainers/ota-updates.md). The update service
(`/cadenza-updates`) ships in the server image.

### Store builds

A release with a native side of its own, such as every new minor, reaches phones only through the stores.

**App Store.** **Phone release** asks for an approval and then submits the build that TestFlight has from this tag
(`fastlane ios submit`). Before that:

1. Write What's New, in plain words and up to 4000 characters, in
   `client/apps/mobile/fastlane/whats-new/X.Y.Z.txt` on `main`. The run shows it to whoever approves, and without it asks
   nobody. After adding or changing it, start the workflow again with the tag, as above: a run that is there already, also when
   it is run again, keeps the text it started with. When an earlier release with the same native side is still in review, write
   nothing: this one goes over the air once the App Store has that one.
2. Try the build in TestFlight.
3. Upgrade the test server that App Review signs in to to this release, and leave it alone until Apple answers. It is not the
   hosted server, which upgrades itself: its address is in App Store Connect, under App Review Information.

Everything else on the store page, with the reviewer's sign-in, stays as in the version before. For a release that needs other
pictures or another description, submit it by hand instead. The submission stops, and changes nothing, while App
Store Connect has another version that is not released yet. When Apple has approved the build, it goes to the App Store by
itself, at any hour. To choose the moment, set the version to manual release in App Store Connect while it waits for review.
Look at the promotional text afterwards: Apple may leave it empty in a new version. It can be changed at any time.

**When Apple rejects a build,** answer it in App Store Connect. If the fix needs a new build, tag the next patch and submit that
one by hand, in the version that was rejected: **Phone release** doesn't touch it, so reject its run.

**Google Play** is by hand, in the Play Console.

### The first update over the air: v0.3.8

v0.3.8 has the native side of v0.3.7 (`expo.runtimeVersion` 0.3.7). Phones with the app of v0.3.7 get it over the air. Phones
with an older app get nothing: they install the new app from the store, or the APK.

When a later release with this native side is out by then, send that one instead, in the same way.

**Before.** Start only when all of this is true:

1. **No store is reviewing a build with runtime 0.3.7**, on the App Store or on Google Play. v0.3.7 itself went to App Review
   with it, so wait until it is approved and released, or withdrawn. Look in App Store Connect and the Play Console.
2. `go run ./cmd/cadenza-check patch` on the commit of the tag says that phones with the build of v0.3.7 can take it.
3. The release v0.3.8 is published, and its Android build passed the size check, which also fails when the build forgot
   `--init-script ../metro/function-names.gradle`.
4. The test builds of v0.3.8 work on a real iPhone and a real Android phone: sign in, read an artifact, answer a question, attach a file,
   write a note, search.
5. One iPhone and one Android phone are ready with the app of **v0.3.7**, signed in, with a note on them. **Settings → About** says
   `0.3.7`. A test build of v0.3.8 can't show whether the update works: it has the new code already.
6. The update service has nothing for this runtime yet. Both platforms answer `204`:

   ```sh
   for p in ios android; do
     curl -s -o /dev/null -w "$p %{http_code}\n" -H 'accept: multipart/mixed' -H 'expo-protocol-version: 1' \
       -H "expo-platform: $p" -H 'expo-runtime-version: 0.3.7' https://updates.mutex.solutions/manifest
   done
   ```

**Send it**, Android first, and iPhone when Android is good. Do it by hand this time: **Phone release** sends both at once. If
it waits with v0.3.8, reject that run.

```sh
gh workflow run ota.yml --ref main -f ref=v0.3.8 -f platform=android -f message="v0.3.8"
gh workflow run ota.yml --ref main -f ref=v0.3.8 -f platform=ios -f message="v0.3.8"
```

**After each one:**

1. The run is green and its summary says `published android update <id> for runtime 0.3.7`. Keep the id: later updates can go
   back to it.
2. The command above answers `200` for that platform.
3. On the phone with v0.3.7: open the app and leave it open for a minute, close it fully, open it again. **Settings → About** says
   `0.3.8, on 0.3.7 (…)`. You are still signed in, the note is there, and the list of step 4 works.
4. A phone with an older app, if you have one, stays as it is.
5. Look at the reports of crashes in App Store Connect and the Play Console that day and the next.

**Take it back** when the app doesn't start, signs people out or loses what they wrote. There is no earlier update, so the only way
back is the code in the installed app:

```sh
gh workflow run ota.yml --ref main -f ref=v0.3.8 -f platform=all -f rollback=embedded
```

Phones load that at their next start and run v0.3.7 again from the one after; **About** says `0.3.7`. Test builds and APKs of v0.3.8 stay on
v0.3.8. A phone whose app can't start may not get it: reinstalling the app helps, but deletes what was only on
that phone. Then fix the bug and send v0.3.9 the same way.

## Homebrew tap

The workflow pushes the formula with a write deploy key on `mutex-solutions/homebrew-tap`, stored as the secret
`HOMEBREW_TAP_DEPLOY_KEY` of the environment `release`. Without the secret the step is skipped and the release still succeeds.
