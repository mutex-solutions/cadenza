# Cadenza for iOS and Android

The phone app for Cadenza, one code base for Android and iOS (phones, foldables, tablets and iPad). Log in to your Cadenza server, see every thread
from every machine, look at what your agents showed, answer their questions
(with photos), and get a notification when an agent needs you.

Built with Expo (SDK 58, New Architecture). Agent work is drawn by the same
viewer the web app uses: the app loads `/viewer/viewer.js` from your server
inside a locked-down WebView. Agent webpages run in a sandboxed frame inside
it, with no network and no way to reach the app.

## Commands (from `client/`)

```sh
pnpm --filter @cadenza/mobile typecheck
pnpm --filter @cadenza/mobile test      # plain logic in src/lib, runs in Node
pnpm --filter @cadenza/mobile start     # Expo dev server
```

## Build your own app (self-hosting)

Configured **official** iOS and Android builds (made with the app's own
Firebase/push credentials) get notifications through the Cadenza push relay at
`https://push.mutex.solutions` by default (run by Mutex Solutions; it carries
the notification kind, id and badge count, and the text you let notifications show). A self-built app with
**your own** Expo project and Firebase project sends through Expo/Firebase
with your own credentials, not through the relay. On your Cadenza server set
`CADENZA_PUSH_RELAY=off` so apps pick your own Firebase/Expo route instead of
the relay: the app prefers the relay whenever the server offers it, even when
it also has its own Firebase/Expo configuration present.

1. **Expo project.** Install the EAS CLI (`npm i -g eas-cli`), log in
   (`eas login`), then in `client/apps/mobile` run `eas init`. Put the project id
   it prints into `app.json` → `expo.extra.eas.projectId`.
2. **App id.** Change `expo.android.package` in `app.json` from
   `solutions.mutex.cadenza` to your own, e.g. `com.yourname.cadenza`.
3. **Firebase.** Create a Firebase project, add an Android app with the same
   package name, download `google-services.json` into `client/apps/mobile`, and
   set `expo.android.googleServicesFile` to `"./google-services.json"`.
4. **Push key.** In Firebase → Project settings → Service accounts, create a
   private key (FCM V1). Upload it with `eas credentials` → Android →
   your build profile → Push Notifications → FCM V1 service account key.
5. **Server.** Either point the server at your Firebase service account JSON
   with `CADENZA_FCM_SERVICE_ACCOUNT_FILE=/path/service-account.json`, or
   create an Expo access token (expo.dev → Account settings → Access tokens)
   and set `CADENZA_EXPO=1` and `CADENZA_EXPO_ACCESS_TOKEN=…` on the server.
   Set `CADENZA_PUSH_RELAY=off` so the app does not pick the relay route.
6. **Build.** `eas build -p android --profile preview` makes an APK you can
   install directly. Use `--profile production` for a Play Store bundle. EAS
   signs both with the key it keeps for you. Google Play refuses a version code
   it has seen, so raise `versionCode` before every upload: set
   `CADENZA_VERSION_CODE` in the profile's `env` in `eas.json`.

The profiles in `eas.json` set `CADENZA_UPDATES=off`. Keep it, and set it for a build without EAS too: otherwise
your app takes the official app's over-the-air updates, which replace its JavaScript and its Expo project id.

Then open the app, enter your server address and password, and turn on
notifications in Settings → Notifications. "Test all devices" goes to every
device that has notifications on; its button says when the test reached this
phone, and "Recent" lists what was sent and what failed. On a server that cannot
send to phones the page says "Push not set up", and quiet hours, the preview and
which kinds notify can still be changed.

The official Android builds (the APK attached to releases, Firebase App
Distribution and Google Play) are built with the official app's
`google-services.json`, which CI writes from the `ANDROID_GOOGLE_SERVICES_JSON`
secret (`CADENZA_GOOGLE_SERVICES_FILE` in `app.config.js`), so they get a push
token and receive notifications through the relay. A build without it, such as
your own build before step 3, works but gets no notifications; it shows new
questions while open. `CADENZA_PUSH_RELAY=off` turns the relay off, and
building your own app with your own Firebase/Expo project uses only services
you own.

## Notes

- Use an `https://` server address. Plain `http://` is accepted only for
  your own network or Tailscale (10.x, 192.168.x, 172.16–31.x, 169.254.x,
  100.64–127.x, IPv6 unique-local and link-local, `*.local`, `*.ts.net`,
  `localhost`). A bare address gets `http://` on those and `https://`
  elsewhere. One rule (`isLanHost`/`checkServerUrl` in `@cadenza/app-state`)
  decides this for typed and discovered servers alike.
- Connect your server (reached from the Welcome, Settings → Add server, or
  the empty library) looks for Cadenza servers on the same network
  by mDNS (`_cadenza._tcp`: NsdManager on Android, Bonjour on iOS) and UDP
  multicast (`239.255.77.77:53320`), both in `modules/cadenza-discovery`,
  only while that screen is open, after a note saying why the phone will ask.
  Tapping a found server connects to it: the app asks the server its mode and
  goes on to Approve this phone (Local) or the browser sign-in (Public).
  Signing in to a known source or the hosted one never starts discovery, and a
  server address that came from a link waits for an explicit Continue. Android declares the
  Wi-Fi multicast and network-state permissions in `app.json`; future Android
  local-network permission requirements are noted in the module README. iOS
  asks for local network access on first use (`NSLocalNetworkUsageDescription`)
  and browses Bonjour with `NSBonjourServices: ["_cadenza._tcp"]`, which needs
  no special entitlement. Only the UDP path needs Apple's
  `com.apple.developer.networking.multicast` entitlement in signed builds.
  Scanning the server's QR code (`cadenza://add-source?url=…`) opens Add a
  source with the address filled in. Most emulators cannot pass multicast, so check the list on a real
  phone on the same Wi-Fi as a server.
- Sign-ins (each source's tokens and push registration), answers not sent,
  canvas text not saved and small preferences are kept in the secure store
  (`expo-secure-store`: the Keychain on iOS, Keystore-backed storage on
  Android). Every key is listed in
  `src/lib/storeKeys.ts`; a test fails on a secure-store write that uses any
  other key.
- Deleting the app signs you out, on iOS too. iOS keeps Keychain items after
  an app is deleted, so on launch the app checks a "has run since install"
  marker kept in iOS user defaults, which deleting the app does clear. With no
  marker it deletes every key in `storeKeys.ts` (and each source's keys),
  sets the marker, and opens on the Welcome (`src/lib/freshInstall.ts`). An
  update keeps the marker and everything else. The first launch of the first
  build with this check also counts as fresh on iOS (no marker yet), so an
  iPhone updated from an earlier build signs in once more. Android clears the
  secure store with the app's data on uninstall, so it skips the check.
- While the app is open it checks for changes every 5 seconds; when it's
  closed, notifications take over (only in a build configured for push, as
  above).
- The thread view needs the server to serve `/viewer/viewer.js` (the web
  app build does this). If the phone has never loaded it and is offline, posts
  show their titles only.

## Read an error of a released app

An error in the phone's log names no function (`function-name-stripped`): the names would take about 0.4 MB of the
app's code (`metro/functionNames.js`). It still says where in the code it happened (`address at index.android.bundle:1:N`).
To get the files and lines, make the source map from the commit that **Settings → About** names, then give it the error:

```sh
git checkout <commit> && pnpm -C client install --frozen-lockfile && cd client/apps/mobile
npx expo export --platform android --source-maps --output-dir /tmp/app
npx metro-symbolicate /tmp/app/_expo/static/js/android/*.hbc.map < error.txt
```

## Checked on an emulator

Release build on a Pixel 6a emulator profile (Android 15, x86_64 on KVM), November 2026:

- Logged in to an `http://` server on the local network, saw the inbox update live, opened a thread (images,
  markdown, lists render), answered a question; the agent's `cadenza wait` returned the answer.
- Cold start (`am start -W`, TotalTime): 0.61–0.75 s. A real Pixel 6a is slower than the emulator on this host;
  measure on the device before a release.
- Single-ABI release APK: 24 MB (both ABIs: 41 MB). The Play Store delivers per device.

Every release has `cadenza-android-arm64.apk` attached (native libraries are unpacked at install, so it
also runs on x86_64 emulators with arm64 translation):
`adb install -r cadenza-android-arm64.apk`. To build it yourself (debug-signed for sideloading):
`CADENZA_UPDATES=off CADENZA_ALLOW_DEBUG_SIGNING=1 npx expo prebuild --platform android`, then
`cd android` and `CADENZA_ALLOW_DEBUG_SIGNING=1 ./gradlew --init-script ../metro/function-names.gradle assembleRelease -PreactNativeArchitectures=arm64-v8a`.

## iOS

The same code builds for iOS (`app.json` → `expo.ios`): bundle id `solutions.mutex.cadenza`, Universal Links and
passkeys for the link domain (`applinks:` and `webcredentials:` from `app.config.js`), the login token in the
Keychain (`expo-secure-store`), and a share extension ("Cadenza Share", from `expo-share-intent`) so Share →
Cadenza works from other apps. Every night and before a release, CI builds it for the
simulator, starts it, signs in and opens a question, a web page and a note (`.github/workflows/ios.yml`, `scripts/ios-e2e.sh`,
`e2e/ios/`). To build it yourself on a Mac: `CADENZA_UPDATES=off npx expo prebuild --platform ios`, then open `ios/Cadenza.xcworkspace` in Xcode, pick your team for the app and the share extension, and run.

TestFlight and the App Store need the Apple developer account. `.github/workflows/ios-testflight.yml` builds the
signed release IPA and uploads it to TestFlight after a `v*` Release tag (or by hand); see
`docs/maintainers/ios-testflight-setup.md`. The server for the link domain sets `CADENZA_APPLE_APP_ID` so Universal Links
verify (see https://mutex.solutions/docs/cadenza/self-host/push-notifications/).

## The development app

`CADENZA_APP_VARIANT=dev` turns a build into **Cadenza Dev**, which installs beside the official app and shares nothing
with it: app id `solutions.mutex.cadenza.dev`, an amber icon and `cadenza-dev://` links. It opens no web links, takes no
over-the-air updates and gets no push notifications. Set the variable for `expo prebuild` and for the build after it:

```sh
export CADENZA_APP_VARIANT=dev CADENZA_ALLOW_DEBUG_SIGNING=1
npx expo prebuild --platform android --clean
cd android && ./gradlew --init-script ../metro/function-names.gradle assembleRelease -PreactNativeArchitectures=arm64-v8a
```

For an iPhone, run `.github/workflows/ios-dev.yml` by hand (**Actions → iOS development app**). It keeps an unsigned
`.ipa`, which you sign with your own development certificate and profiles. On Android, signing in with the browser needs
a server of v0.3.5 or later; the other ways to sign in work with every server.

## Links

Links on the link domain (`CADENZA_LINK_HOST` when building, default `cadenza.mutex.solutions`) open the app:
`/a/` artifacts, `/p/` and `/s/` public and shared pages, `/app/` sign-in returns. Android verifies them against
the server's `/.well-known/assetlinks.json` (`CADENZA_ANDROID_CERT_SHA256`, see `docs/maintainers/android-play-setup.md`).
Every server's "Open in Cadenza" uses `cadenza://`.

The hosted service is one address, `https://cadenza.mutex.solutions`, for the web app, the API, links and passkeys
(`HOSTED_URL` and `HOSTED_LINK_HOST` in `@cadenza/app-state`). It serves `/.well-known/assetlinks.json`,
`/.well-known/apple-app-site-association` and `/viewer/viewer.js` itself.

## Tablets and foldables

The app follows window size classes (`src/lib/layout.ts`): compact under 600 dp, medium 600–839, expanded 840+.

- From 700 dp wide it shows the inbox and the open thread side by side. That covers tablets and a book-style
  foldable's inner screen (Galaxy Z Fold, about 707–830 dp) in both orientations; a phone or the cover screen
  keeps one pane.
- Forms, settings, the reply panel and the text of posts have maximum widths so nothing stretches across a big screen.
  An agent's web page uses the whole width, in a box about 70% as tall as the window.
- **Full screen** on a web page covers the app's window inside the safe areas, without reloading the page. **Exit full
  screen** and Android's Back leave it, and it stays through folding and rotating. The viewer page asks for it over the
  bridge and `ArtifactScreen` hides everything else.
- Orientation is not locked. Rotation, fold/unfold, split-screen resizing and density changes are handled in
  place (`plugins/large-screens.js` sets `configChanges` and `resizeableActivity`), so the open thread stays open.

Checked on the emulator at phone, Fold inner (portrait and landscape), Fold cover and tablet (portrait and
landscape) sizes, including density changes, with the thread staying open and the process never restarting.

Also checked on the emulator's 7.6" fold-in foldable profile with the v0.1.2 release APK: device states CLOSED,
HALF_OPENED and OPENED (via `cmd device_state`) in portrait and landscape keep the process running and the open
thread open. That profile has a single display, so the switch to a separate cover screen was covered with size and
density changes instead.

In the half-opened "book" posture the two panes split exactly on the hinge: `modules/cadenza-fold` is a small
local Expo module that reports the fold from Jetpack WindowManager (`FoldingFeature`), and `src/lib/fold.ts`
places the split there (and leaves a physical hinge gap empty). That also gives two panes on an inner screen
narrower than the usual 700 dp. Lying flat, the width rules apply; held sideways (tabletop, horizontal hinge) the
fold is ignored. Checked on the emulator's 7.6" foldable: book posture split at 884 px on a 1768 px screen (the
hinge), back to one pane when flat, thread kept open throughout.

Web pages were checked in December 2026 on the same profile (Android 15, WebView 124) at 2448x1848 (a Galaxy Z Fold's
inner screen), 1080x2520 (its cover screen, also rotated) and 1080x2400 px: the box, full screen, Back, and resizing in
full screen, with the page never reloading.

Not covered at all without hardware: real performance and a real Galaxy Z Fold's two displays.

## End-to-end test

`scripts/android-e2e.sh` runs the app for real on an emulator: a Cadenza server and the `cadenza` CLI (as the agent)
show work and ask a question, the Maestro flow `e2e/answer-question.yaml` logs in, opens the thread and taps an
answer, and the script checks the agent's `cadenza wait` received it. Then `e2e/swipe-pictures.yaml` swipes across a
row of pictures. CI runs it on every change to the app (`.github/workflows/android-e2e.yml`). Locally, with an emulator
booted and Maestro installed:

```sh
make web   # the phone gets the viewer of artifacts from the server
scripts/android-e2e.sh client/apps/mobile/android/app/build/outputs/apk/release/app-release.apk
```
