// Wire tests for DiscoveryWire.swift, run on macOS CI (ios.yml):
//   swiftc ios/DiscoveryWire.swift ios/BonjourAnnounce.swift tests/main.swift -o wire-tests && ./wire-tests
// Kept outside ios/ so the pod never compiles them into the app.
import Foundation

var failures = 0
func check(_ ok: Bool, _ what: String) {
  if !ok {
    failures += 1
    print("FAIL: \(what)")
  }
}

func announce(_ fields: [String: Any]) -> Data {
  var base: [String: Any] = ["cadenza": 1, "type": "announce", "server_id": "home", "name": "Home",
                             "mode": "local", "url": "http://192.168.1.5:7380", "version": "0.2.4"]
  for (k, v) in fields { base[k] = v }
  return try! JSONSerialization.data(withJSONObject: base)
}

let parsed = DiscoveryWire.parseAnnounce(announce([:]))
check(parsed?["server_id"] as? String == "home", "a valid announce parses")
check(DiscoveryWire.parseAnnounce(announce(["cadenza": 2])) == nil, "another protocol version is ignored")
check(DiscoveryWire.parseAnnounce(announce(["type": "probe"])) == nil, "a probe is not an announce")
check(DiscoveryWire.parseAnnounce(Data("garbage".utf8)) == nil, "garbage is ignored")
check(DiscoveryWire.parseAnnounce(Data(repeating: 32, count: DiscoveryWire.maxDatagram + 1)) == nil, "oversized is ignored")
let objectName = DiscoveryWire.parseAnnounce(announce(["name": ["x": 1]]))
check(objectName != nil && (objectName!["name"] ?? nil) == nil, "non-primitive fields pass as nil for JS to reject")

if let probe = DiscoveryWire.probePayload(),
   let json = try? JSONSerialization.jsonObject(with: probe) as? [String: Any],
   let nonce = json["nonce"] as? String {
  check(json["type"] as? String == "probe" && json["cadenza"] as? Int == 1, "a probe has the protocol fields")
  check(nonce.count == 22 && nonce.range(of: "[^A-Za-z0-9_-]", options: .regularExpression) == nil, "the nonce is 16 bytes base64url")
  check(DiscoveryWire.probePayload() != probe, "each probe has a fresh nonce")
} else {
  check(false, "a probe encodes")
}

let bonjour = BonjourAnnounce.make(name: "vm2", host: "192.168.100.102%en0", port: 20123,
                                   txt: ["cadenza": "1", "id": "srv_1", "mode": "local", "version": "0.2.9"])
check(bonjour?["url"] as? String == "http://192.168.100.102:20123", "a Bonjour service maps to a UDP-style announce, without the interface suffix")
check(bonjour?["server_id"] as? String == "srv_1", "the TXT id is the server id")
let named = BonjourAnnounce.make(name: "vm2-a1b2c3", host: "192.168.1.2", port: 80, txt: ["cadenza": "1", "id": "a", "name": "Studio"])
check(named?["name"] as? String == "Studio", "the TXT name is what people see")
check(BonjourAnnounce.make(name: "x", host: "192.168.1.2", port: 80, txt: [:]) == nil, "a service without the Cadenza TXT record is ignored")
check(BonjourAnnounce.make(name: "x", host: "fe80::1", port: 80, txt: ["cadenza": "1", "id": "a"]) == nil, "IPv6 hosts are ignored")
check(BonjourAnnounce.make(name: "x", host: "192.168.1.2", port: 0, txt: ["cadenza": "1", "id": "a"]) == nil, "a bad port is ignored")

if failures > 0 {
  exit(1)
}
print("DiscoveryWire: all checks passed")
