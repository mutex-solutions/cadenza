// Native LAN discovery over UDP multicast: a NWConnectionGroup receives
// announces and sends probes on 239.255.77.77:53320 (multicast and unicast),
// so unicast replies arrive on the same socket. Announces are hints; the app
// validates them and never connects without the person tapping one.

import ExpoModulesCore
import Foundation
import Network

public class CadenzaDiscoveryModule: Module {
  private let queue = DispatchQueue(label: "dev.cadenza.discovery")
  private var group: NWConnectionGroup?
  private var timer: DispatchSourceTimer?
  private var running = false
  private var groupReady = false
  private var sentInitialProbe = false
  private var bonjour: BonjourBrowser?
  // Each path failed; the screen hears an error only when both did, so
  // Bonjour keeps the scan alive on an iPhone without the multicast entitlement.
  private var udpFailed = false
  private var bonjourFailed = false

  public func definition() -> ModuleDefinition {
    Name("CadenzaDiscovery")
    Events("onAnnounce", "onError")

    Function("start") { [weak self] in
      guard let self = self else { return }
      self.start()
    }

    Function("stop") { [weak self] in
      guard let self = self else { return }
      self.stop()
    }

    OnDestroy { [weak self] in
      guard let self = self else { return }
      self.stop()
    }
  }

  private func start() {
    queue.sync {
      startOnQueue()
    }
  }

  private func stop() {
    queue.sync {
      stopOnQueue()
    }
  }

  private func reportError(_ message: String) {
    NSLog("CadenzaDiscovery: %@", message)
    udpFailed = true
    if bonjourFailed || bonjour == nil { sendEvent("onError", ["message": message]) }
  }

  private func reportBonjourError(_ message: String) {
    NSLog("CadenzaDiscovery: %@", message)
    bonjourFailed = true
    if udpFailed { sendEvent("onError", ["message": message]) }
  }

  private func startBonjour() {
    guard bonjour == nil else { return }
    bonjourFailed = false
    let b = BonjourBrowser(queue: queue, emit: { [weak self] announce in
      guard let self = self, self.running else { return }
      self.sendEvent("onAnnounce", announce)
    }, fail: { [weak self] message in
      self?.reportBonjourError(message)
    })
    bonjour = b
    b.start()
  }

  private func startOnQueue() {
    guard !running else { return }
    udpFailed = false
    startBonjour()
    guard let port = NWEndpoint.Port(rawValue: DiscoveryWire.port) else {
      reportError("Invalid multicast port \(DiscoveryWire.port)")
      return
    }

    let multicast: NWMulticastGroup
    do {
      multicast = try NWMulticastGroup(
        for: [NWEndpoint.hostPort(host: NWEndpoint.Host(DiscoveryWire.host), port: port)],
        disableUnicast: false
      )
    } catch {
      reportError("Could not join the local network multicast group: \(error)")
      return
    }

    let parameters = NWParameters.udp
    parameters.allowLocalEndpointReuse = true
    parameters.requiredLocalEndpoint = NWEndpoint.hostPort(host: .ipv4(.any), port: port)
    let receiver = NWConnectionGroup(with: multicast, using: parameters)
    receiver.setReceiveHandler(maximumMessageSize: DiscoveryWire.maxDatagram, rejectOversizedMessages: true) { [weak self] _, content, _ in
      self?.handlePacket(content)
    }
    receiver.stateUpdateHandler = { [weak self, weak receiver] state in
      // A group replaced by a newer start, or already stopped, says nothing.
      guard let self = self, let receiver = receiver, self.group === receiver else { return }
      switch state {
      case .ready:
        self.groupReady = true
        if self.running && !self.sentInitialProbe {
          self.sentInitialProbe = true
          self.sendProbe()
        }
      case .waiting(let error):
        // No local network permission, no multicast entitlement or no Wi-Fi:
        // say so now instead of "Looking…" for the full 25 s.
        self.groupReady = false
        self.reportError("Local network discovery is waiting: \(error)")
      case .failed(let error):
        self.stopUdp()
        self.reportError("Local network discovery failed: \(error)")
      default:
        break
      }
    }

    running = true
    groupReady = false
    sentInitialProbe = false
    group = receiver
    receiver.start(queue: queue)

    let probeTimer = DispatchSource.makeTimerSource(queue: queue)
    probeTimer.schedule(deadline: .now() + .seconds(DiscoveryWire.probeIntervalSeconds), repeating: .seconds(DiscoveryWire.probeIntervalSeconds))
    probeTimer.setEventHandler { [weak self] in
      self?.sendProbe()
    }
    probeTimer.resume()
    timer = probeTimer
  }

  private func stopOnQueue() {
    bonjour?.stop()
    bonjour = nil
    running = false
    stopUdp()
  }

  /// Stops the UDP group and probes only; Bonjour browsing goes on.
  private func stopUdp() {
    groupReady = false
    sentInitialProbe = false
    timer?.cancel()
    timer = nil
    group?.cancel()
    group = nil
  }

  private func sendProbe() {
    guard running, groupReady, let group = group, let data = DiscoveryWire.probePayload() else { return }
    guard data.count <= DiscoveryWire.maxDatagram else { return }
    group.send(content: data, to: nil, message: .default, completion: { error in
      if let error = error {
        NSLog("CadenzaDiscovery: sending probe failed: %@", String(describing: error))
      }
    })
  }

  private func handlePacket(_ content: Data?) {
    guard running, let content = content, let announce = DiscoveryWire.parseAnnounce(content) else { return }
    sendEvent("onAnnounce", announce)
  }
}
