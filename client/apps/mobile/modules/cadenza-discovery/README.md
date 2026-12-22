# cadenza-discovery

Local Expo module behind the phone app's LAN server discovery: the "Add a source" screen lists Cadenza servers on the same network above the server address field. It reports hints only; the app validates every announce and never connects until the person taps a server and continues the normal sign-in or device approval flow.

## Protocol

UDP IPv4 multicast, stdlib only, no extra npm dependencies.

- Group `239.255.77.77`, port `53320`, TTL `1`, max datagram `2048` bytes. Every packet is JSON with `"cadenza":1`.
- Probe (app → group, every 2 seconds while discovering):
  `{"cadenza":1,"type":"probe","nonce":"<random base64url>"}`
- Announce (server → group, and unicast reply after a probe):
  `{"cadenza":1,"type":"announce","server_id":"...","name":"...","mode":"local"|"public","url":"http://host:port","version":"0.2.4"}`
- **Keep the intervals in sync:** the server announces to the group every **10 seconds**; the phone keeps a server for **30 seconds** without an announce (`ANNOUNCE_TTL_MS`), which leaves room for two lost announcements. Changing either interval alone can make servers flicker or disappear.
- No secrets travel on the wire. The app treats every announce as a hint: `src/lib/discovery/protocol.ts` validates `cadenza === 1`, `type === "announce"`, and an `http`/`https` URL on a private, link-local or `.local` host with no userinfo; it strips control and bidi-override characters from the name and caps it at 128 characters; the store dedupes by `server_id` and expires entries not seen for 30 seconds.
- Native events: `onAnnounce` with each valid announce object, and `onError` with `{"message": "..."}` when the socket cannot start or fails: on Android also when the phone is on neither Wi-Fi nor Ethernet (never a cellular interface), on iOS also when the group is waiting (no permission, entitlement or Wi-Fi yet; announces still arrive if it becomes ready). Android rebinds only when a Wi-Fi network comes or goes or its interface or addresses change. The UI stops showing "Looking for servers on your network…" on an error or after 25 seconds.

## Permissions

- **Android:** `ACCESS_NETWORK_STATE` (active interface and Wi-Fi change callbacks), `ACCESS_WIFI_STATE` and `CHANGE_WIFI_MULTICAST_STATE` (Wi-Fi `MulticastLock`, held only while discovering). Declared in `client/apps/mobile/app.json` → `expo.android.permissions`.
- **No Android permission prompt is expected at target SDK 36.** The module uses `NsdManager`, UDP multicast and a Wi-Fi multicast lock, not the [Wi-Fi management APIs](https://developer.android.com/develop/connectivity/wifi/wifi-permissions) that require `NEARBY_WIFI_DEVICES` on Android 13+. Android 16 used that permission for an opt-in local network restriction only. When targeting SDK 37, handle [Android 17 local network access](https://developer.android.com/privacy-and-security/local-network-permission) (`ACCESS_LOCAL_NETWORK`) before discovery and direct LAN connections.
- **iOS requires the multicast networking entitlement `com.apple.developer.networking.multicast`.** Apple must approve the entitlement request and it must be added to the app's provisioning profile before signed builds can join `NWMulticastGroup` on device. Without it the group cannot join and the module emits `onError`, so the UI stops promising a scan. `NSLocalNetworkUsageDescription` is also required in `client/apps/mobile/app.json` → `expo.ios.infoPlist` ("Cadenza looks for servers on your local network."); iOS shows the local network permission prompt on first use on a real device.

## Platforms and files

- `index.ts` — optional native module lookup (`requireOptionalNativeModule("CadenzaDiscovery")`); null on web/tests.
- `android/src/main/java/dev/cadenza/discovery/`
  - `CadenzaDiscoveryModule.kt` — Expo module lifecycle, restarts discovery on network changes
  - `DiscoverySession.kt` — UDP socket binding, group join, probe loop, close/lock release
  - `DiscoveryWire.kt` — probe payload, announce filter (raw field types preserved)
  - `NetworkInterfaces.kt` — Wi-Fi / multicast interface selection
  - `NetworkWatcher.kt` — `ConnectivityManager` Wi-Fi callback that restarts discovery
- `android/src/test/java/dev/cadenza/discovery/DiscoveryWireTest.kt` — plain JVM tests for announce parsing and probe nonce format.
- `ios/`
  - `CadenzaDiscoveryModule.swift` — Expo module, `NWConnectionGroup` receiving and sending probes on the bound 53320 socket
  - `DiscoveryWire.swift` — probe payload, announce filter (raw field types preserved)
  - `CadenzaDiscovery.podspec`

## Verification

- Android Kotlin compiles in the release build (`./gradlew assembleRelease -PreactNativeArchitectures=x86_64 ...`); plain JVM tests run with `./gradlew :cadenza-discovery:testDebugUnitTest`; the app manifest includes the three permissions above.
- iOS is built for the simulator in CI; it needs no simulator permission prompt, but the simulator does not pass multicast.
- Multicast does not pass reliably on Android emulators or the iOS simulator: real-device verification is required on a phone on the same Wi-Fi as a server. Verify the iOS local network permission prompt appears and lists the server; a signed iOS build also needs the approved multicast entitlement. The Android Wi-Fi-change restart is verified on a real phone because emulators cannot switch Wi-Fi networks.

## mDNS (`_cadenza._tcp`)

The server also advertises itself over multicast DNS as `_cadenza._tcp`, with a TXT record `cadenza=1`, `id`, `name`,
`mode` and `version`. Android browses it with `NsdManager` (`NsdBrowser.kt`), iOS with `NWBrowser`
(`BonjourBrowser.swift`; needs `NSBonjourServices`, not the multicast entitlement). A resolved service becomes the same
announce map as UDP (`NsdAnnounce.kt`, `BonjourAnnounce.swift`), so the TypeScript side dedupes both by `server_id`.
mDNS reports a service once, when it appears. Both browsers therefore announce every service still present again each
5 seconds and stop when it is lost (`PresentServices.kt`, `BonjourBrowser.swift`), so a server found only over mDNS stays
in the list while it runs and leaves 30 seconds after it goes.

Troubleshooting on Android: `adb logcat -s CadenzaDiscovery` shows the interface probed, the first probe sent, and
mDNS browsing.
