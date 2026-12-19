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
      val iface = lanInterface(context) ?: throw SocketException("Not on Wi-Fi: there is no local network to search")
      multicastLock?.acquire()
      socket.networkInterface = iface
      socket.joinGroup(InetSocketAddress(groupAddress, DiscoveryWire.GROUP_PORT), iface)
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
    } catch (e: Exception) {
      if (active) Log.w(TAG, "Sending discovery probe failed", e)
    }
  }
}
