package dev.cadenza.discovery

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import java.net.Inet4Address
import java.net.InetAddress
import java.net.NetworkInterface

/** The local network to search: its Android Network (for routing) and its interface (for multicast). */
internal class LanLink(val network: Network, val iface: NetworkInterface) {
  /** The IPv4 subnet's broadcast address, for a second probe past access points that drop multicast. */
  val broadcast: InetAddress?
    get() = iface.interfaceAddresses.firstOrNull { it.address is Inet4Address && it.broadcast != null }?.broadcast
}

/**
 * The local network's interface: Wi-Fi first, else Ethernet (docks and
 * emulators). Never a cellular one: discovery has nothing to find there,
 * so with neither it is null and the caller reports an error.
 */
internal fun lanLink(context: Context): LanLink? {
  val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return null
  for (transport in intArrayOf(NetworkCapabilities.TRANSPORT_WIFI, NetworkCapabilities.TRANSPORT_ETHERNET)) {
    for (network in manager.allNetworks) {
      val capabilities = manager.getNetworkCapabilities(network) ?: continue
      if (!capabilities.hasTransport(transport) || capabilities.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) continue
      val name = manager.getLinkProperties(network)?.interfaceName ?: continue
      val iface = NetworkInterface.getByName(name) ?: continue
      if (iface.isUp && iface.supportsMulticast()) return LanLink(network, iface)
    }
  }
  return null
}
