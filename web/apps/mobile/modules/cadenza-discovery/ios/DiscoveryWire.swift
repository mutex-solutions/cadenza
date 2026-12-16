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
    var announce: [String: Any?] = [:]
    for (key, value) in json {
      announce[key] = value
    }
    return announce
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
