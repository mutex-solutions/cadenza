# Sending Android test builds with Firebase App Distribution

Testers get Cadenza from Google's **App Tester** app instead of downloading the APK by hand, and are told when a
new build is out. The workflow `.github/workflows/android-firebase.yml` builds the APK, signs it with your own
upload key, and sends it to a tester group
on every `v*` tag. Until the steps below are done it skips itself.

The APK attached to GitHub releases is signed with the same key once the secrets below are set. APKs of 0.3.2 and
earlier had the public debug key (and another app id).

## What you do by hand (once)

1. **Firebase project.** At <https://console.firebase.google.com/> → **Create a project** (Google Analytics is not
   needed). The free Spark plan includes App Distribution.
2. **Android app.** In the project → **Add app → Android**, package name **`solutions.mutex.cadenza`**. Skip the config
   file and SDK steps; App Distribution does not need them. Then **Project settings → General → Your apps** shows the
   **App ID** (`1:…:android:…`).
3. **Testers.** **Release & Monitor → App Distribution → Get started**, then **Testers & Groups → Add group**,
   name `testers` (the workflow sends to the group alias `testers`; set the repository variable
   `FIREBASE_TESTER_GROUPS` to use others, comma-separated), and add the testers' emails.
4. **Service account and Workload Identity Federation.** The mutex-solutions Google Cloud organization forbids
   service account key creation (`iam.managed.disableServiceAccountKeyCreation`), so CI authenticates with
   GitHub Actions OIDC through Workload Identity Federation instead of a downloaded key. At
   <https://console.cloud.google.com/iam-admin/serviceaccounts> (pick the Firebase project) → **Create service
   account**, for example `cadenza-distribution`, role **Firebase App Distribution Admin**. Then at
   **IAM & Admin → Workload Identity Federation** create a pool and an OpenID Connect provider with issuer
   `https://token.actions.githubusercontent.com`, the default audience, mappings `google.subject=assertion.sub`,
   `attribute.repository=assertion.repository`, `attribute.repository_owner=assertion.repository_owner`,
   `attribute.ref=assertion.ref`, and condition `assertion.repository == 'mutex-solutions/cadenza' && assertion.ref == 'refs/heads/main'`. Grant the
   service account **Workload Identity User** to the principal set for `attribute.repository` =
   `mutex-solutions/cadenza`. The provider resource name is
   `projects/<project-number>/locations/global/workloadIdentityPools/<pool>/providers/<provider>`.
5. **Upload key.** The same `ANDROID_UPLOAD_*` secrets as Google Play (see
   [android-play-setup.md](android-play-setup.md), step 3 and step 7). Create the key once with `keytool`.

## GitHub secrets

In the GitHub environment `distribution`, which only jobs from `main` may use:

| Secret | Value |
|---|---|
| `FIREBASE_APP_ID` | the App ID from step 2 |
| `GCP_WORKLOAD_IDENTITY_PROVIDER` | the provider resource name from step 4 |
| `GCP_SERVICE_ACCOUNT` | the service account email from step 4 |
| `ANDROID_UPLOAD_KEYSTORE_BASE64`, `ANDROID_UPLOAD_KEYSTORE_PASSWORD`, `ANDROID_UPLOAD_KEY_ALIAS`, `ANDROID_UPLOAD_KEY_PASSWORD` | the upload key |

## For testers

The first time, testers get an invitation email: open it on the phone, accept, and sign in to **App Tester**
(it installs from the invitation if needed). Each new build then shows up in App Tester with its release notes.
Android asks once to allow installs from App Tester.

## What is automated

- After the Release workflow succeeds for a `v*` tag, and by hand from **Actions → Android to Firebase App
  Distribution → Run workflow** (with optional release notes): versionName from the tag, versionCode = 1000000 +
  the run number; an arm64 APK, built in a job that can read no secret and signed with your upload key in a second one (it fails
  unless that is the only signature); sent to the tester group with firebase-tools, whose version and packages are locked in
  `.github/tools/firebase-tools`. That last job authenticates to Google Cloud with short-lived OIDC
  credentials; no service account key file exists. A rejected tag never distributes.
- It runs from `main` only; pull requests build a debug-signed APK in CI.
- The key file is written to the runner's temp folder only while signing and deleted afterwards.
