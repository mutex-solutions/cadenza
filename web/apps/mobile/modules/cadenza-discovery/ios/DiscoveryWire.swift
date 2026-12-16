// The wire format of Cadenza LAN discovery: multicast group, probe payload
// and announce filter. Shared by the iOS network session.
import Foundation

enum DiscoveryWire {
  static let host = "239.255.77.77"
  static let port: UInt16 = 53320
  static let probeIntervalSeconds = 2
  static let maxDatagram = 2048

  /// A fresh probe datagram with a random base64url nonce.
  static func probePayload() -> Data? {
    let probe: [String: Any] = ["cadenza": 1, "type": "probe", "nonce": randomNonce()]
    return try? JSONSerialization.data(withJSONObject: probe)
  }

  /// Parses a valid announce datagram into the object JavaScript receives, or nil.
  /// Field values are passed through without coercion so TypeScript validates
  /// their types exactly as it does for the Android module.
  static func parseAnnounce(_ data: Data) -> [String: Any?]? {
    guard !data.isEmpty, data.count <= maxDatagram else { return nil }
    guard
      let object = try? JSONSerialization.jsonObject(with: data),
      let json = object as? [String: Any],
      let version = json["cadenza"] as? Int,
      version == 1,
      let type = json["type"] as? String,
      type == "announce"
    else { return nil }
    return [
      "cadenza": primitive(json["cadenza"]),
      "type": primitive(json["type"]),
      "server_id": primitive(json["server_id"]),
      "name": primitive(json["name"]),
      "mode": primitive(json["mode"]),
      "url": primitive(json["url"]),
      "version": primitive(json["version"]),
    ]
  }

  private static func primitive(_ value: Any?) -> Any? {
    if value is String || value is NSNumber {
      return value
    }
    return nil
  }

  private static func randomNonce() -> String {
    var generator = SystemRandomNumberGenerator()
    let bytes = (0..<16).map { _ in UInt8.random(in: 0...255, using: &generator) }
    return Data(bytes)
      .base64EncodedString()
      .replacingOccurrences(of: "+", with: "-")
      .replacingOccurrences(of: "/", with: "_")
      .replacingOccurrences(of: "=", with: "")
  }
}
