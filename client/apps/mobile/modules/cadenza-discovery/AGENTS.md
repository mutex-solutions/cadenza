# modules/cadenza-discovery

Local Expo module for the phone app's LAN server discovery. Read `README.md` for the wire protocol, permissions and entitlement.

## Map

- `index.ts`: optional native module lookup (`CadenzaDiscovery`).
- `android/`: Kotlin module, UDP multicast session, wire parsing, interface selection, Wi-Fi change watcher, JVM wire tests.
- `ios/`: Swift module (`NWConnectionGroup` receive + probes), wire parsing, podspec.

## Rules

- Keep it stdlib-only: no new npm, Gradle runtime or CocoaPods dependencies. The Android JVM test deps are test-only.
- Emit announce hints only; no secrets on the wire, no auto-connect. Validation, dedupe and expiry live in `src/lib/discovery/` on the TypeScript side.
- Android needs `ACCESS_NETWORK_STATE`, `ACCESS_WIFI_STATE`, `CHANGE_WIFI_MULTICAST_STATE`; iOS needs `NSLocalNetworkUsageDescription` (both set in `app.json`) and Apple's `com.apple.developer.networking.multicast` entitlement for signed builds.
- Announce interval 10s and client TTL 15s are coupled: keep 10s < 15s and update the module README when changing either.
- Keep one purpose per file and the Swift/Kotlin small; multicast is verified on a real phone, not an emulator.
