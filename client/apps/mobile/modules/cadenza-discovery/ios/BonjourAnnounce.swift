// Turns a resolved _cadenza._tcp service into the same announce object the
// UDP path emits, so TypeScript validates, dedupes and expires both alike.
import Foundation

enum BonjourAnnounce {
  static let serviceType = "_cadenza._tcp"
  /// How often the services still present are announced again; well inside the list's lifetime for a server.
  static let reannounceSeconds = 5

  /// The announce for a service at host:port with its TXT record, or nil
  /// without a Cadenza TXT record, an id, a usable port or an IPv4 host.
  static func make(name: String, host: String, port: Int, txt: [String: String]) -> [String: Any?]? {
    guard txt["cadenza"] == "1", let id = txt["id"], !id.isEmpty, (1...65535).contains(port) else { return nil }
    let bare = host.split(separator: "%").first.map(String.init) ?? host
    let parts = bare.split(separator: ".")
    guard parts.count == 4, parts.allSatisfy({ Int($0).map { (0...255).contains($0) } ?? false }) else { return nil }
    return [
      "cadenza": 1,
      "type": "announce",
      "server_id": id,
      "name": (txt["name"]?.isEmpty == false ? txt["name"] : nil) ?? name,
      "mode": txt["mode"],
      "url": "http://\(bare):\(port)",
      "version": txt["version"],
    ]
  }
}
