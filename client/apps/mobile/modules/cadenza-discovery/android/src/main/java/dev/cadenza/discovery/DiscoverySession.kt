package dev.cadenza.discovery

import android.content.Context
import android.net.wifi.WifiManager
import android.util.Log
import java.net.DatagramPacket
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.MulticastSocket
import java.net.SocketAddress
import java.net.SocketException
import java.net.SocketTimeoutException
import java.security.SecureRandom

private const val PROBE_INTERVAL_MS = 2_000L
private const val RECEIVE_TIMEOUT_MS = 200
/** Report a send failure to JavaScript after this many probes in a row fail (one retry). */
private const val SEND_FAILURES_BEFORE_ERROR = 2
private const val TAG = "CadenzaDiscovery"

/**
 * One UDP multicast discovery session: binds 53320 with address reuse, joins
 * 239.255.77.77 on the Wi-Fi interface, sends a probe immediately and every
 * 2 seconds, and emits valid announces. Close stops the loop and releases the
 * Wi-Fi multicast lock.
 */
internal class DiscoverySession(
  private val context: Context,
  private val emit: (Map<String, Any?>) -> Unit,
  private val fail: (String) -> Unit,
) {
  private val groupAddress: InetAddress = InetAddress.getByName(DiscoveryWire.GROUP_HOST)
  private val random = SecureRandom()
  private val socket: MulticastSocket
  private val multicastLock: WifiManager.MulticastLock?
  private val sendFailures = FailureStreak(SEND_FAILURES_BEFORE_ERROR)
  @Volatile
  private var broadcast: InetAddress? = null

  @Volatile
  private var active = true
  private var thread: Thread? = null

  init {
    val wifi = context.getSystemService(Context.WIFI_SERVICE) as? WifiManager
    multicastLock = wifi?.createMulticastLock("cadenza-discovery")?.apply { setReferenceCounted(false) }
    val bound = MulticastSocket(null as SocketAddress?)
    try {
      bound.reuseAddress = true
      bound.bind(InetSocketAddress(DiscoveryWire.GROUP_PORT))
      bound.setTimeToLive(1)
    } catch (e: Exception) {
      // A failed bind must not leave the port's socket open.
      bound.close()
      throw e
    }
    socket = bound
  }

  /** Joins the group on the Wi-Fi (or Ethernet) interface; on failure the session is closed. */
  fun start() {
    try {
      val link = lanLink(context) ?: throw SocketException("Not on Wi-Fi: there is no local network to search")
      multicastLock?.acquire()
      // Route through Wi-Fi even when the default network is mobile data or a VPN. A VPN that forbids
      // bypass refuses this; multicast with IP_MULTICAST_IF may still leave, so log and go on.
      try {
        link.network.bindSocket(socket)
      } catch (e: Exception) {
        Log.w(TAG, "Could not bind discovery to ${link.iface.name}", e)
      }
      socket.networkInterface = link.iface
      socket.joinGroup(InetSocketAddress(groupAddress, DiscoveryWire.GROUP_PORT), link.iface)
      broadcast = link.broadcast
      socket.broadcast = broadcast != null
      Log.i(TAG, "Probing ${DiscoveryWire.GROUP_HOST}:${DiscoveryWire.GROUP_PORT} and ${broadcast?.hostAddress ?: "no broadcast"} on ${link.iface.name}")
    } catch (e: Exception) {
      close()
      throw e
    }
    thread = Thread({ run() }, "cadenza-discovery").also { it.start() }
  }

  fun close() {
    active = false
    try {
      socket.close()
    } catch (e: SocketException) {
      Log.w(TAG, "Closing discovery socket failed", e)
    }
    val lock = multicastLock ?: return
    try {
      if (lock.isHeld) lock.release()
    } catch (e: RuntimeException) {
      Log.w(TAG, "Releasing Wi-Fi multicast lock failed", e)
    }
  }

  private fun run() {
    val buffer = ByteArray(DiscoveryWire.MAX_DATAGRAM + 1)
    try {
      socket.soTimeout = RECEIVE_TIMEOUT_MS
      var nextProbe = 0L
      while (active && !socket.isClosed) {
        val now = System.currentTimeMillis()
        if (now >= nextProbe) {
          sendProbe()
          nextProbe = now + PROBE_INTERVAL_MS
        }
        val packet = DatagramPacket(buffer, buffer.size)
        try {
          socket.receive(packet)
        } catch (_: SocketTimeoutException) {
          continue
        }
        if (packet.length in 1..DiscoveryWire.MAX_DATAGRAM) {
          DiscoveryWire.parseAnnounce(packet.data, packet.length)?.let(emit)
        }
      }
    } catch (e: Exception) {
      if (active) {
        Log.w(TAG, "Discovery receive loop failed", e)
        fail(e.message ?: "Local network discovery stopped")
      }
    }
  }

  private fun sendProbe() {
    val payload = DiscoveryWire.probePayload(random)
    if (payload.size > DiscoveryWire.MAX_DATAGRAM) return
    try {
      socket.send(DatagramPacket(payload, payload.size, groupAddress, DiscoveryWire.GROUP_PORT))
      if (sendFailures.succeeded()) Log.i(TAG, "Discovery probe sent")
    } catch (e: Exception) {
      if (!active) return
      Log.w(TAG, "Sending discovery probe failed", e)
      // Tell JavaScript once per streak, so the screen stops promising a scan.
      if (sendFailures.failed()) fail(e.message ?: "Could not send on the local network")
    }
    // The same probe to the subnet's broadcast address: the server listens on 0.0.0.0, and some
    // access points drop multicast between clients. Best effort.
    val to = broadcast ?: return
    try {
      socket.send(DatagramPacket(payload, payload.size, to, DiscoveryWire.GROUP_PORT))
    } catch (e: Exception) {
      if (active) Log.d(TAG, "Broadcast probe failed", e)
    }
  }
}
