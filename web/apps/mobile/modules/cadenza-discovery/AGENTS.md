# modules/cadenza-discovery

Local Expo module for the phone app's LAN server discovery. Read `README.md` for the wire protocol and permissions.

## Map
- `index.ts`: optional native module lookup (`CadenzaDiscovery`).
- `android/`: Kotlin module, UDP multicast session, wire parsing, interface selection.
- `ios/`: Swift module, Network framework receiver/sender, wire parsing, podspec.

## Rules
- Keep it stdlib-only: no new npm, Gradle or CocoaPods dependencies.
- Emit announce hints only; no secrets on the wire, no auto-connect. Validation, dedupe and expiry live in `src/lib/discovery/` on the TypeScript side.
- Android needs `ACCESS_NETWORK_STATE`, `ACCESS_WIFI_STATE`, `CHANGE_WIFI_MULTICAST_STATE`; iOS needs `NSLocalNetworkUsageDescription` (both set in `app.json`).
- Keep one purpose per file and the Swift/Kotlin small; multicast is verified on a real phone, not an emulator.
