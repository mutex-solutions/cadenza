// Browses for _cadenza._tcp with NWBrowser (Bonjour), which needs only the
// local network permission and NSBonjourServices, not Apple's multicast
// entitlement. Each found service is resolved to an IPv4 address and port
// with a short connection, then reported like a UDP announce. Bonjour reports
// a service once, so each one is announced again every few seconds until it
// is removed: the list keeps a server for as long as it is there.
import Foundation
import Network

final class BonjourBrowser {
  private let queue: DispatchQueue
  private let emit: ([String: Any?]) -> Void
  private let fail: (String) -> Void
  private var browser: NWBrowser?
  private var resolving: [NWConnection] = []
  private var present: [String: [String: Any?]] = [:]
  private var again: DispatchSourceTimer?

  init(queue: DispatchQueue, emit: @escaping ([String: Any?]) -> Void, fail: @escaping (String) -> Void) {
    self.queue = queue
    self.emit = emit
    self.fail = fail
  }

  /// Starts browsing; call on queue.
  func start() {
    guard browser == nil else { return }
    let params = NWParameters()
    params.includePeerToPeer = false
    let b = NWBrowser(for: .bonjourWithTXTRecord(type: BonjourAnnounce.serviceType, domain: nil), using: params)
    b.browseResultsChangedHandler = { [weak self] _, changes in
      for change in changes {
        switch change {
        case .added(let result):
          self?.resolve(result)
        case .removed(let result):
          if case let .service(name, _, _, _) = result.endpoint { self?.present.removeValue(forKey: name) }
        default:
          break
        }
      }
    }
    b.stateUpdateHandler = { [weak self] state in
      switch state {
      case .failed(let error):
        self?.fail("Bonjour browsing failed: \(error)")
      case .waiting(let error):
        self?.fail("Bonjour browsing is waiting: \(error)")
      default:
        break
      }
    }
    browser = b
    b.start(queue: queue)
    let timer = DispatchSource.makeTimerSource(queue: queue)
    timer.schedule(deadline: .now() + .seconds(BonjourAnnounce.reannounceSeconds), repeating: .seconds(BonjourAnnounce.reannounceSeconds))
    timer.setEventHandler { [weak self] in
      guard let self = self else { return }
      for announce in self.present.values { self.emit(announce) }
    }
    timer.resume()
    again = timer
  }

  /// Stops browsing and resolving; call on queue.
  func stop() {
    again?.cancel()
    again = nil
    present = [:]
    browser?.cancel()
    browser = nil
    for c in resolving { c.cancel() }
    resolving = []
  }

  private func resolve(_ result: NWBrowser.Result) {
    guard case let .service(name, _, _, _) = result.endpoint else { return }
    var txt: [String: String] = [:]
    if case let .bonjour(record) = result.metadata { txt = record.dictionary }
    let params = NWParameters.tcp
    if let ip = params.defaultProtocolStack.internetProtocol as? NWProtocolIP.Options { ip.version = .v4 }
    let conn = NWConnection(to: result.endpoint, using: params)
    resolving.append(conn)
    conn.stateUpdateHandler = { [weak self, weak conn] state in
      guard let self = self, let conn = conn else { return }
      switch state {
      case .ready:
        if case let .hostPort(host, port)? = conn.currentPath?.remoteEndpoint,
           let announce = BonjourAnnounce.make(name: name, host: "\(host)", port: Int(port.rawValue), txt: txt) {
          self.present[name] = announce
          self.emit(announce)
        }
        self.done(conn)
      case .failed, .cancelled:
        self.done(conn)
      default:
        break
      }
    }
    conn.start(queue: queue)
    // A server that never answers is dropped after a few seconds.
    queue.asyncAfter(deadline: .now() + 5) { [weak self, weak conn] in
      guard let conn = conn else { return }
      self?.done(conn)
    }
  }

  private func done(_ conn: NWConnection) {
    conn.stateUpdateHandler = nil
    conn.cancel()
    resolving.removeAll { $0 === conn }
  }
}
