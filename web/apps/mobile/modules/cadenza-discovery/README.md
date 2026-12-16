# cadenza-discovery

Local Expo module behind the phone app's LAN server discovery: the "Add a source" screen lists Cadenza servers on the same network above the server address field. It reports hints only; the app validates every announce and never connects until the person taps a server and continues the normal sign-in or device approval flow.

## Protocol

UDP IPv4 multicast, stdlib only, no extra npm dependencies.

- Group `239.255.77.77`, port `53320`, TTL `1`, max datagram `2048` bytes. Every packet is JSON with `"cadenza":1`.
- Probe (app → group, every 2 seconds while discovering):
  `{"cadenza":1,"type":"probe","nonce":"<random base64url>"}`
- Announce (server → group, and unicast reply after a probe):
  `{"cadenza":1,"type":"announce","server_id":"...","name":"...","mode":"local"|"public","url":"http://host:port","version":"0.2.4"}`
- No secrets travel on the wire. The app treats every announce as a hint: `src/lib/discovery/protocol.ts` validates `cadenza === 1`, `type === "announce"`, and an `http`/`https` URL with a host and no userinfo; the store dedupes by `server_id` and expires entries not seen for 15 seconds.

## Permissions

- **Android:** `ACCESS_NETWORK_STATE` (active interface), `ACCESS_WIFI_STATE` and `CHANGE_WIFI_MULTICAST_STATE` (Wi-Fi `MulticastLock`, held only while discovering). Declared in `web/apps/mobile/app.json` → `expo.android.permissions`.
- **iOS:** `NSLocalNetworkUsageDescription` in `web/apps/mobile/app.json` → `expo.ios.infoPlist`: "Cadenza looks for servers on your local network." iOS shows the local network permission prompt on first use on a real device.

## Platforms and files

- `index.ts` — optional native module lookup (`requireOptionalNativeModule("CadenzaDiscovery")`); null on web/tests.
- `android/src/main/java/dev/cadenza/discovery/` — `CadenzaDiscoveryModule.kt` (Expo module lifecycle), `DiscoverySession.kt` (UDP socket binding, group join, probe loop), `DiscoveryWire.kt` (probe payload, announce filter), `NetworkInterfaces.kt` (Wi-Fi / multicast interface selection).
- `ios/` — `CadenzaDiscoveryModule.swift` (Expo module, `NWConnectionGroup` receiver + `NWConnection` UDP probe sender), `DiscoveryWire.swift` (probe payload, announce filter), `CadenzaDiscovery.podspec`.

## Verification

- Android Kotlin compiles in the release build (`./gradlew assembleRelease -PreactNativeArchitectures=x86_64 ...`); App manifest includes the three permissions above.
- iOS is built for the simulator in CI; it needs no simulator permission prompt.
- Multicast does not pass reliably on Android emulators or the iOS simulator: real-device verification is required on a phone on the same Wi-Fi as a server (notes in the phone README). Verify the iOS local network permission prompt appears and lists the server; if the OS blocks multicast on a device, the iOS multicast entitlement may need to be added to the provisioning profile.
