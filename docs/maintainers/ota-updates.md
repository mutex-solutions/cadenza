# Over-the-air updates of the phone app

The phone app can get a new JavaScript bundle without a store release. It speaks Expo's open
[Updates protocol](https://docs.expo.dev/technical-specs/expo-updates-1/) to our own service,
`https://updates.mutex.solutions`, run by `cadenza-updates` (`cmd/cadenza-updates`, `internal/updates`). No
Expo account or EAS is involved.

## How it works

- **The app** (`client/apps/mobile/app.json`) has `expo-updates` with `updates.url`
  `https://updates.mutex.solutions/manifest`, a fixed `runtimeVersion`, `checkAutomatically: ON_LOAD`
  and `fallbackToCacheTimeout: 0`. On every start it asks for an update in the background and starts at once with
  what it has; a downloaded update runs from the **next** start. The native projects are made by `expo prebuild`
  in each store workflow, which applies the `expo-updates` config, so every store build has it.
- **Runtime version.** `expo.runtimeVersion` names the native side of the app: the version of the first release that had
  it. An update reaches only builds with the same one. The releases of a minor share it (0.3.4 carries `0.3.3`) until one
  changes the native side: that one is named after itself (0.3.5, 0.3.6 and 0.3.7 each are; 0.3.8 carries `0.3.7`). A new minor always gets a new one, so
  a build of 0.3 never gets an update made for 0.4. Up to v0.3.3 it was the app's own
  version. An Android build run by hand between releases is named like 0.3.2-dev.35 and gets that as its runtime, and
  so does a candidate of a minor's first release (0.4.0-rc.1), whose native side may still change. They get no updates;
  test an update on a release build.
- **Version shown.** Settings → About names both: `0.3.4, on 0.3.3 (1000037)` is release 0.3.4 on the store build of
  0.3.3. The notice that a server needs a newer app compares with the first. Under it are the commit the running code was
  built from (`app.config.js` reads it from the checkout, `extra.commit`) and the id of the update, the one `ota.yml` prints
  and takes to roll back. A tap copies all of it for a bug report.
- **Signing.** The app embeds `client/apps/mobile/certs/updates-certificate.pem` and rejects any manifest or
  directive that is not signed by its key (`codeSigningMetadata` keyid `main`, alg `rsa-v1_5-sha256`). The private
  key is the `EXPO_UPDATES_PRIVATE_KEY` secret; only the publisher has it. The service stores and sends the
  publisher's bytes and signature unchanged, so neither the service nor the bucket can make the app run code we
  did not sign. The certificate must have the **Digital Signature** key usage and the **Code Signing** extended
  key usage, or the app rejects every update; `cadenza-updates publish --cert` checks this before uploading.
  Each signed manifest names its platform (`metadata.platform`), and the service refuses to send one to the
  other platform's phones, or one that names none: after upgrading the service, publish again so the current
  update has it. Asset URLs must be `https`.
- **Storage.** One Cloudflare R2 bucket, laid out as the `internal/updates` package comment describes:
  content-addressed `assets/<sha256>`, one `updates/<runtime>/<platform>/<id>.json` per update, and a small
  `pointers/<runtime>/<platform>.json` saying what phones get now. Publishing uploads the assets, then the
  manifest, and moves the pointer last.
- **The service** is stateless: `GET /manifest`, `GET /assets/<sha256>` (cached for a year, immutable),
  `GET /healthz`. It runs from the server image (`ghcr.io/mutex-solutions/cadenza`) with the command
  `/cadenza-updates`, behind Cloudflare Tunnel, and reads:

  | Variable | Meaning |
  |---|---|
  | `CADENZA_UPDATES_ADDR` | Listen address, default `:8080` |
  | `CADENZA_UPDATES_PUBLIC_URL` | `https://updates.mutex.solutions` (asset URLs are built from it when publishing) |
  | `CADENZA_UPDATES_S3_ENDPOINT` | The R2 endpoint, `https://<account>.r2.cloudflarestorage.com` |
  | `CADENZA_UPDATES_S3_REGION` | Default `auto` |
  | `CADENZA_UPDATES_S3_BUCKET`, `CADENZA_UPDATES_S3_ACCESS_KEY`, `CADENZA_UPDATES_S3_SECRET_KEY` | The bucket and an R2 token; the service needs read access, the publisher read and write |

## Publish an update

1. Release the fix as a patch from the release branch ([RELEASING.md](../../RELEASING.md)).
2. Approve the run **Phone release** of the tag, which then starts the next workflow for both platforms
   ([RELEASING.md](../../RELEASING.md#phone-app-updates-ota)). Or, in Actions, run **Phone app update (OTA)**
   (`.github/workflows/ota.yml`) yourself from `main`. Its secrets live in
   the GitHub environment `updates`, which only `main` may use. It exports the release tag given as
   **ref**, such as `v0.3.5`, and that tag's `expo.runtimeVersion` says which builds get it. `main` itself is never
   exported: it carries the *next* minor and changes nobody has released. Pick the platform and write a message.
   Every phone with that runtime gets it: there is no test channel.
3. One job runs `npx expo export` on the tag and holds no secret. A second one signs the result with `cadenza-updates
   publish`, with the runtime from the tag's `app.json`, and prints each platform's update id. Phones pick it up on their next two starts (one to download, one to run).

By hand, with the bucket variables set, always from the release's tag:

```sh
git switch --detach v0.3.5 && (cd client && pnpm install --frozen-lockfile)
runtime=$(REF=v0.3.5 sh scripts/check-update-tag.sh runtime .)
(cd client/apps/mobile && npx expo export --platform all --source-maps --output-dir /tmp/dist &&
  npx expo config --type public --json > /tmp/app-config.json)
go run ./cmd/cadenza-updates publish --dist /tmp/dist --runtime "$runtime" --platform all \
  --key ~/.config/cadenza-ota/private-key.pem --cert client/apps/mobile/certs/updates-certificate.pem \
  --app-config /tmp/app-config.json --message "Fix the reply sheet"
```

Always export with `--source-maps`: without it Hermes keeps what the map would say inside the code, and the update is about
1 MB larger than the installed app's. The maps are not published: `cadenza-updates` takes only the files that the export's
`metadata.json` names, and the workflow deletes them before it uploads the export.

## Roll back

Run the same workflow with **rollback** set and the tag of the broken update as **ref**, or
`cadenza-updates rollback` by hand. The tag only says which runtime to roll back; v0.3.0 to v0.3.2 each had one of
their own, so theirs would leave the phones on 0.3.3 as they are.

Reject a run of **Phone release** that still waits with that tag: its approval would send the broken update again.

- `embedded`: phones go back to the bundle built into their store build (`--embedded`), without any earlier update.
- an earlier update id, from the summary of its run: that update is published again under a new id (`--to <id>`). Each platform has its own
  ids, so pick `ios` or `android`, not `all`. The app only moves to an
  update newer than the one it runs, so pointing back at the old id would not reach phones that already took a
  later one.

Either way only the pointer changes; nothing is deleted.

## Two app ids, one update stream

The service picks an update by runtime and platform only; it does not know which app asks. Up to 0.3.2 the app was
`dev.cadenza.app`; from 0.3.3 it is `solutions.mutex.cadenza`. So an update for 0.3.2 is for the old app, and no
version may be built under both ids.

## What needs a store build instead

An update can change only the JavaScript bundle and the assets it imports. A store build (TestFlight, Google Play)
is needed for:

- a new or upgraded native module, an Expo SDK or React Native upgrade, any `package.json` change to a package
  with native code;
- anything in `app.json` or `app.config.js` that ends up in the native projects: permissions, plugins, icons,
  splash, the scheme, linked domains, `expo-font` fonts, the update settings themselves;
- the native code under `modules/`, and a change under `plugins/` that changes the generated projects, also when it is only
  a flag for a compiler. A flag that doesn't change what the build can run is given to Gradle from outside instead, as
  `client/apps/mobile/metro/function-names.gradle` does;
- a change of `expo.runtimeVersion` (the new builds get only updates published for it).

`cadenza-check patch` refuses these in a pull request to a release branch whose first release is out, and a new
`expo.runtimeVersion` when there is none of them. It runs `client/apps/mobile/scripts/native-side.mjs` for both sides:
`expo prebuild` generates the official app's native projects, and `@expo/fingerprint` lists the native packages and
modules linked into them. Not in it: the versions of Xcode, the Android tools and CocoaPods, and what the store workflows
do after `expo prebuild`.

An update that needs native code the build lacks crashes on start. expo-updates tries to fall back to the
previous bundle, but do not rely on it: roll back at once.

## Make a new certificate

The app trusts one certificate; changing it needs a store build. To make one for the existing key (the key file
never leaves your machine), keep the subject and add the usages the app checks:

```sh
openssl req -x509 -new -key private-key.pem -sha256 -days 3650 \
  -subj "/CN=Cadenza app updates/O=Mutex Solutions" \
  -addext "keyUsage=critical,digitalSignature" -addext "extendedKeyUsage=critical,codeSigning" \
  -out certificate.pem
```

Copy `certificate.pem` (never the key) to `client/apps/mobile/certs/updates-certificate.pem`.

## Not automatic after a release

After a release tag, **Phone release** only asks. A new minor needs no update, because its store builds embed the same
bundle. A patch does, and somebody decides when: it goes to every phone at once, and not while a store is reviewing a
build with its runtime version.
