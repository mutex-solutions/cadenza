# Over-the-air updates of the phone app

The phone app can get a new JavaScript bundle without a store release. It speaks Expo's open
[Updates protocol](https://docs.expo.dev/technical-specs/expo-updates-1/) to our own service,
`https://updates.mutex.solutions`, run by `cadenza-updates` (`cmd/cadenza-updates`, `internal/updates`). No
Expo account or EAS is involved.

## How it works

- **The app** (`client/apps/mobile/app.json`) has `expo-updates` with `updates.url`
  `https://updates.mutex.solutions/manifest`, `runtimeVersion` policy `appVersion`, `checkAutomatically: ON_LOAD`
  and `fallbackToCacheTimeout: 0`. On every start it asks for an update in the background and starts at once with
  what it has; a downloaded update runs from the **next** start. The native projects are made by `expo prebuild`
  in each store workflow, which applies the `expo-updates` config, so every store build has it.
- **Runtime version.** An update reaches only builds whose app version (`expo.version`, or the tag's version in
  CI builds) equals the update's runtime. A build of 0.2.10 never gets an update published for 0.2.11.
  An Android build run by hand between releases is named like 0.3.2-dev.35, so it gets no updates at all; test an
  update on a release build.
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

1. Make the JavaScript change and merge it as usual.
2. In Actions, run **Phone app update (OTA)** (`.github/workflows/ota.yml`) from `main`. Its secrets live in
   the GitHub environment `updates`, which only `main` may use. It exports the tag given as
   **ref**, and that tag's `app.json` `expo.version` is the runtime. `main` itself is never exported: it carries
   the *next* version and changes nobody has released. To fix the released 0.2.10, commit the fix on a branch
   made from `v0.2.10` (keeping `expo.version` 0.2.10), tag it `v0.2.10-ota.1`, push the tag, and give that tag
   as **ref**. A `-ota.` tag starts no release. Pick the platform and write a message.
3. One job runs `npx expo export` on the tag and holds no secret. A second one signs the result with `cadenza-updates
   publish`, with the runtime from the tag's `app.json`, and prints each platform's update id. Phones pick it up on their next two starts (one to download, one to run).

By hand, with the bucket variables set:

```sh
(cd client/apps/mobile && npx expo export --platform all --output-dir /tmp/dist &&
  npx expo config --type public --json > /tmp/app-config.json)
go run ./cmd/cadenza-updates publish --dist /tmp/dist --runtime 0.2.10 --platform all \
  --key ~/.config/cadenza-ota/private-key.pem --cert client/apps/mobile/certs/updates-certificate.pem \
  --app-config /tmp/app-config.json --message "Fix the reply sheet"
```

## Roll back

Run the same workflow with **rollback** set and a tag of the version to roll back as **ref**, or
`cadenza-updates rollback` by hand:

- `embedded`: phones go back to the bundle built into their store build (`--embedded`).
- an earlier update id: that update is published again under a new id (`--to <id>`). Each platform has its own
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
- the files under `modules/` or `plugins/`;
- a change of `expo.version` (that starts a new runtime: the new builds get only updates published for it).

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

The workflow does not run after a release tag: the store builds of that tag already embed the same bundle, so an
update would only make every phone download what it has.
