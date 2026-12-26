# Sending iOS test builds through TestFlight

Testers install beta builds from Apple's **TestFlight** app and are told when a new build is out. The workflow
`.github/workflows/ios-testflight.yml` builds the signed release IPA and uploads it to App Store Connect with
fastlane. It runs after the Release workflow succeeds for a `v*` tag, and by hand. Until the secrets below are
set it skips itself with a notice.

The app and its share extension are two App IDs with two App Store provisioning profiles:
`solutions.mutex.cadenza` (app) and `solutions.mutex.cadenza.share-extension` (share extension). Both App IDs have
the **App Groups** capability (`group.solutions.mutex.cadenza`); the app also has **Associated Domains** and **Push
Notifications**.

## What you do by hand (once)

1. **Apple Developer team and app record.** With the Apple Developer account's Team ID, register the App Group
   `group.solutions.mutex.cadenza`, the two explicit App IDs above with their capabilities, and create the app record in
   App Store Connect (bundle ID `solutions.mutex.cadenza`; the name "Cadenza" is already taken on the App Store, so the
   record here is "Cadenza Mobile"). Note its numeric **Apple ID** (App Store Connect → App → App Information).
2. **Distribution certificate.** In Apple Developer → Certificates, create an **Apple Distribution** certificate
   from a CSR, download it, and export it as a password-protected `.p12` containing its private key:

   ```sh
   openssl req -new -newkey rsa:2048 -nodes -keyout dist.key -out dist.csr -subj "/CN=Cadenza Distribution"
   # upload dist.csr in the portal, download distribution.cer, then:
   openssl x509 -inform DER -in distribution.cer -out dist.pem
   openssl pkcs12 -export -legacy -out dist.p12 -inkey dist.key -in dist.pem -passout pass:"$P12_PASSWORD"
   ```

3. **Provisioning profiles.** Create two **App Store Connect** distribution profiles with that certificate:
   - `Cadenza App Store` for `solutions.mutex.cadenza`
   - `Cadenza Share App Store` for `solutions.mutex.cadenza.share-extension`

   Download both `.mobileprovision` files. If you change an App ID's capabilities later (for example to assign
   the App Group after the profiles already exist), Apple marks those profiles **Invalid**; edit and save each
   profile again to regenerate it, then update the two `*_PROFILE_BASE64` secrets.
4. **App Store Connect API key.** Users and Access → Integrations → App Store Connect API → Team Keys → Generate
   API Key, role **App Manager**. Download the `.p8` once and note the **Key ID** and **Issuer ID**. The same key submits
   builds to App Review ([RELEASING.md](../../RELEASING.md#store-builds)).
5. **Internal testers.** In App Store Connect → TestFlight → Internal Testing, create an internal tester group
   (for example `Internal Testers`), let it access all builds (the workflow uploads the IPA without waiting for
   processing or assigning builds), and add the team members who should test. The App Manager API key can also
   manage testers.

### External testers (no App Store Connect seats)

Internal testers must be App Store Connect team users. Team users are included in the flat Apple Developer
Program fee, but each one takes an App Store Connect user seat and gets access to App Store Connect. For people
who only need to install the build, use an **external** TestFlight group instead:

1. In TestFlight → External Testing, create a group (for example `External Testers`) and add their email
   addresses. They do not need App Store Connect accounts.
2. In TestFlight → Test Information, fill the beta app description, feedback email, privacy policy URL and the
   Beta App Review contact. Every external tester can see the builds once approved.
3. Assign the processed build to the external group and submit it for **Beta App Review**. Once approved,
   TestFlight emails the testers their invitation. Each later build needs to be assigned and submitted for
   review again; the workflow only uploads the build.

## GitHub secrets

All signing material is stored base64-encoded in the secrets of the GitHub environment
`distribution`, which only jobs from `main` may use; none of it is written to the repository:

| Secret | Value |
|---|---|
| `APPLE_TEAM_ID` | Apple Developer Team ID |
| `ASC_KEY_ID` | App Store Connect API Key ID |
| `ASC_ISSUER_ID` | App Store Connect API Issuer ID |
| `ASC_APP_APPLE_ID` | numeric App Store Connect app ID |
| `ASC_KEY_P8_BASE64` | the `.p8` key: `base64 -w0 AuthKey_XXXXXXXXXX.p8` (macOS: `base64 -i …`) |
| `IOS_DIST_P12_BASE64` | the distribution certificate and key: `base64 -w0 dist.p12` |
| `IOS_DIST_P12_PASSWORD` | the `.p12` export password |
| `IOS_PROFILE_BASE64` | `base64 -w0` of `Cadenza App Store.mobileprovision` |
| `IOS_PROFILE_NAME` | `Cadenza App Store` |
| `IOS_SHARE_PROFILE_BASE64` | `base64 -w0` of `Cadenza Share App Store.mobileprovision` |
| `IOS_SHARE_PROFILE_NAME` | `Cadenza Share App Store` |

## What is automated

- After the Release workflow succeeds for a `v*` tag, and by hand from **Actions → iOS to TestFlight → Run
  workflow**: versionName from the tag (`v0.2.4` → `0.2.4`; a manual dispatch on a branch uses `expo.version` from
  `app.json`), build number = 1000000 + the workflow's run number, so every upload grows. A rejected tag never
  distributes.
- **Build**, in a job that can read no secret: `expo prebuild --platform ios` generates the native project and installs
  pods, `aps-environment` is set to `production`, and Xcode makes an unsigned archive. An ad-hoc signature, which needs no
  key, records the entitlements in it.
- **Sign**, in a second job: `scripts/sign-ios.sh` imports the certificate into a temporary keychain, installs both
  profiles, exports the IPA with Xcode, and fails if the app or the share extension lost an entitlement.
- **Upload**, in a third job: fastlane sends the IPA to App Store Connect with `upload_to_testflight`.
- The IPA is uploaded as the workflow artifact `cadenza-ios-ipa` (14 days) as a recovery copy; signing material is
  removed from the runner afterwards.
- Pull requests never run this pipeline. The unsigned simulator build (`.github/workflows/ios.yml`) runs nightly, on
  demand and before a release.
