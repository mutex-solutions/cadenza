# modules/cadenza-discovery

Local Expo module for the phone app's LAN server discovery. Read `README.md` for the wire protocol, permissions and entitlement.

## Map

- `index.ts`: optional native module lookup (`CadenzaDiscovery`).
- `android/`: Kotlin module, UDP multicast session, wire parsing, interface selection, Wi-Fi change watcher, JVM wire tests.
- `ios/`: Swift module (`NWConnectionGroup` receive + probes; `BonjourBrowser` for `_cadenza._tcp`), wire parsing, podspec.
- Both platforms also browse mDNS `_cadenza._tcp` (Android `NsdBrowser`, iOS `BonjourBrowser`) and emit the same announce map; the screen hears `onError` only when both paths failed.

## Rules

- Keep it stdlib-only: no new npm, Gradle runtime or CocoaPods dependencies. The Android JVM test deps are test-only.
- Emit announce hints only; no secrets on the wire, no auto-connect. Validation, dedupe and expiry live in `src/lib/discovery/` on the TypeScript side.
- Android needs `ACCESS_NETWORK_STATE`, `ACCESS_WIFI_STATE`, `CHANGE_WIFI_MULTICAST_STATE`; iOS needs `NSLocalNetworkUsageDescription` (both set in `app.json`) `NSBonjourServices: ["_cadenza._tcp"]` for Bonjour, and Apple's `com.apple.developer.networking.multicast` entitlement only for the UDP path in signed builds.
- Announce interval 10s and client TTL 30s are coupled: keep the TTL at three announces and update the module README when changing either. mDNS reports a service once, so both browsers announce what is still present every 5s.
- Keep one purpose per file and the Swift/Kotlin small; multicast is verified on a real phone, not an emulator.
