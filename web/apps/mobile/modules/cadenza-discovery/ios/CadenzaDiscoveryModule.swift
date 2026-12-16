// Native LAN discovery over UDP multicast: a NWConnectionGroup receives
// announces on 239.255.77.77:53320 (multicast and unicast) and a NWConnection
// UDP sender probes immediately and every 2 seconds. Announces are hints;
// the app validates them and never connects without the person tapping one.

import ExpoModulesCore
import Foundation
import Network

public class CadenzaDiscoveryModule: Module {
  private let queue = DispatchQueue(label: "dev.cadenza.discovery")
  private var group: NWConnectionGroup?
  private var sender: NWConnection?
  private var timer: DispatchSourceTimer?
  private var running = false
  private var senderReady = false
  private var sentInitialProbe = false

  public func definition() -> ModuleDefinition {
    Name("CadenzaDiscovery")
    Events("onAnnounce")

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

  private func startOnQueue() {
    guard !running else { return }
    guard let port = NWEndpoint.Port(rawValue: DiscoveryWire.port) else { return }

    let multicast: NWMulticastGroup
    do {
      multicast = try NWMulticastGroup(
        for: [NWEndpoint.hostPort(host: NWEndpoint.Host(DiscoveryWire.host), port: port)],
        disableUnicast: false
      )
    } catch {
      NSLog("CadenzaDiscovery: could not join multicast group: %@", String(describing: error))
      return
    }

    let parameters = NWParameters.udp
    parameters.allowLocalEndpointReuse = true
    parameters.requiredLocalEndpoint = NWEndpoint.hostPort(host: .ipv4(.any), port: port)
    let receiver = NWConnectionGroup(with: multicast, using: parameters)
    receiver.setReceiveHandler(maximumMessageSize: DiscoveryWire.maxDatagram, rejectOversizedMessages: true) { [weak self] _, content, _ in
      self?.handlePacket(content)
    }
    receiver.stateUpdateHandler = { state in
      if case .failed(let error) = state {
        NSLog("CadenzaDiscovery: receive group failed: %@", String(describing: error))
      }
    }

    let probeSender = NWConnection(host: NWEndpoint.Host(DiscoveryWire.host), port: port, using: .udp)
    probeSender.stateUpdateHandler = { [weak self] state in
      guard let self = self else { return }
      switch state {
      case .ready:
        self.senderReady = true
        if !self.sentInitialProbe {
          self.sentInitialProbe = true
          self.sendProbe()
        }
      case .failed(let error):
        self.senderReady = false
        NSLog("CadenzaDiscovery: probe sender failed: %@", String(describing: error))
      default:
        break
      }
    }

    running = true
    senderReady = false
    sentInitialProbe = false
    group = receiver
    sender = probeSender
    receiver.start(queue: queue)
    probeSender.start(queue: queue)

    let probeTimer = DispatchSource.makeTimerSource(queue: queue)
    probeTimer.schedule(deadline: .now() + .seconds(DiscoveryWire.probeIntervalSeconds), repeating: .seconds(DiscoveryWire.probeIntervalSeconds))
    probeTimer.setEventHandler { [weak self] in
      self?.sendProbe()
    }
    probeTimer.resume()
    timer = probeTimer
  }

  private func stopOnQueue() {
    running = false
    timer?.cancel()
    timer = nil
    group?.cancel()
    group = nil
    sender?.cancel()
    sender = nil
    senderReady = false
    sentInitialProbe = false
  }

  private func sendProbe() {
    guard running, senderReady, let sender = sender, let data = DiscoveryWire.probePayload() else { return }
    guard data.count <= DiscoveryWire.maxDatagram else { return }
    sender.send(content: data, completion: .contentProcessed { error in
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
