# Signing and notarizing the macOS binaries

Each release's darwin builds of `cadenza` and `cadenza-server` (amd64 and arm64) are code-signed with an Apple
**Developer ID Application** certificate and notarized by Apple, so Gatekeeper accepts them when they are
downloaded outside Homebrew. GoReleaser does both before creating the tarballs and `checksums.txt`, using
[`notarize.macos`](https://goreleaser.com/customization/sign/notarize/): the signed, notarized binaries are the
ones inside `cadenza_darwin_<arch>.tar.gz` and `cadenza-server_darwin_<arch>.tar.gz`.

The certificate and App Store Connect API key belong to the mutex-solutions Apple Developer account
(`admin@mutex.solutions`, Team ID `X7PS9SMPS6`). The iOS TestFlight pipeline uses the same API key.

## What you do by hand (once)

1. **Developer ID Application certificate.** In Apple Developer → Certificates, create a
   **Developer ID Application** certificate from a CSR, download it, and export the certificate and its private
   key as a password-protected `.p12`:

   ```sh
   openssl req -new -newkey rsa:2048 -nodes -keyout devid.key -out devid.csr -subj "/CN=Cadenza Developer ID"
   # upload devid.csr in the portal, download developerID_application.cer, then:
   openssl x509 -inform DER -in developerID_application.cer -out devid.pem
   openssl pkcs12 -export -legacy -out devid.p12 -inkey devid.key -in devid.pem -passout pass:"$P12_PASSWORD"
   ```

2. **App Store Connect API key.** Users and Access → Integrations → App Store Connect API → Team Keys → Generate
   API Key. The key used for iOS TestFlight (role **App Manager**, key ID, Issuer ID and `.p8`) works for
   `notarytool`/quill too; no separate key is required. Download the `.p8` once if it is not already stored.

## GitHub secrets

The secrets are synced from 1Password through the mutex infra repository like the other repository secrets:

| Secret | Value |
|---|---|
| `MACOS_SIGN_P12` | `base64 -w0 devid.p12` (macOS: `base64 -i devid.p12`) |
| `MACOS_SIGN_PASSWORD` | the `.p12` export password |
| `ASC_KEY_P8_BASE64` | base64 of the App Store Connect `.p8` key (shared with iOS TestFlight) |
| `ASC_KEY_ID` | App Store Connect API Key ID (shared with iOS TestFlight) |
| `ASC_ISSUER_ID` | App Store Connect API Issuer ID (shared with iOS TestFlight) |

`release.yml` maps the API key secrets to `MACOS_NOTARY_KEY`, `MACOS_NOTARY_KEY_ID` and
`MACOS_NOTARY_ISSUER_ID`. When `MACOS_SIGN_P12` is unset, GoReleaser skips signing and notarization (local
snapshots and forks); a release tag in this repository has all five secrets set.

## What is automated

- On a `v*` release tag, `release.yml` runs GoReleaser; before archives and checksums are written it signs every
  darwin binary of `cadenza` and `cadenza-server` (both architectures) with `Developer ID Application`, hardened
  runtime and an Apple timestamp, then submits it to Apple's notary service and waits for acceptance.
- The signed, notarized binaries are packed into the usual tarballs and listed in `checksums.txt`; the Homebrew
  tap and `install.sh` keep working unchanged.
- A rejected or timed-out notarization fails the release job instead of publishing an unsigned macOS build.
- To check a downloaded release binary locally:

  ```sh
  codesign --verify --strict --verbose=2 /path/to/cadenza
  spctl --assess --type execute --verbose=2 /path/to/cadenza
  ```
